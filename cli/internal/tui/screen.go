// This file is the terminal version, and it runs only when there is a terminal.
// An enhancement on top of the printed questions beside it, not a replacement:
// both fill in the same Choices, and if this file were deleted the installer
// would still work everywhere.
//
// It deliberately does not use huh's accessible mode — see the note in line.go:
// its prompts cannot signal an error, so a closed pipe reads as an answer nobody
// gave.
package tui

import (
	"errors"
	"io"
	"os"
	"strings"

	"charm.land/bubbles/v2/key"
	"charm.land/huh/v2"
	"github.com/charmbracelet/x/ansi"
	"github.com/charmbracelet/x/term"

	"github.com/ultherego/chroma-nvim/cli/internal/component"
	"github.com/ultherego/chroma-nvim/cli/internal/theme"
)

// onScreen is the adapter that asks with selectors somebody moves through.
func onScreen(what questions, set component.Set, in io.Reader, out io.Writer) (Choices, error) {
	chosen := Choices{UseDefault: what.takenOver}

	// Seeded, and separate from the returned value until the form has run: a
	// form that is cancelled must not leave a half-answer behind.
	takeover := what.takenOver
	selected := append([]string{}, what.current...)
	picked := what.themeCurrent

	var fields []huh.Field
	if what.location {
		fields = append(fields, locationField(&takeover))
	}
	if what.components {
		optional := optionalIn(set)
		if len(optional) == 0 {
			chosen.Components = []string{}
		} else {
			fields = append(fields, componentsField(set, optional, &selected, columns(out)))
		}
	}
	if len(what.themes) > 0 {
		fields = append(fields, themeField(what.themes, &picked, columns(out)))
	}

	if len(fields) == 0 {
		return chosen, nil
	}

	if what.location {
		welcome(out)
	}

	form := huh.NewForm(huh.NewGroup(fields...)).
		WithInput(in).
		WithOutput(out).
		WithKeyMap(wayOut()).
		WithTheme(huh.ThemeFunc(huh.ThemeCatppuccin))

	if err := form.Run(); err != nil {
		return Choices{}, translate(err)
	}

	chosen.UseDefault = takeover
	if what.components {
		// Empty rather than nil, always: "none of them" is an answer, and nil
		// means the question was never put.
		if selected == nil {
			selected = []string{}
		}
		chosen.Components = selected
	}
	if len(what.themes) > 0 {
		chosen.Theme = picked
	}
	return chosen, nil
}

// wayOut adds escape to the keys that leave without installing anything. The
// library binds only ctrl+c, and with no help text, so the form offered no
// visible way out — measured: escape on the placement selector did nothing and
// the run sat there until it was killed.
//
// The cost, stated because it is real: the form checks this before the field
// does, so escape no longer clears an active `/` filter. Backspace still does.
func wayOut() *huh.KeyMap {
	keys := huh.NewDefaultKeyMap()
	keys.Quit = key.NewBinding(key.WithKeys("ctrl+c", "esc"), key.WithHelp("esc", "cancel"))
	return keys
}

// locationField offers the two placements the installer actually supports.
//
// The second description is not decoration. Taking over Neovim's own directory
// is taking over four of them, and somebody agreeing to that should be told
// which — it used to say "what is there now is backed up first", which was true
// of the configuration and silent about the plugins, the undo history and the
// shada.
func locationField(takeover *bool) huh.Field {
	return huh.NewSelect[bool]().
		Title("Where should Chroma Neovim be installed?").
		Options(
			huh.NewOption("Beside your own — ~/.config/chroma-nvim, run with NVIM_APPNAME=chroma-nvim", false),
			huh.NewOption("Take over Neovim — ~/.config/nvim, with config, data, state and cache given back on uninstall", true),
		).
		Value(takeover)
}

// columns is how wide the screen being drawn on is, or 80 when it will not say.
func columns(out io.Writer) int {
	if file, ok := out.(*os.File); ok {
		if width, _, err := term.GetSize(file.Fd()); err == nil && width > 0 {
			return width
		}
	}
	return 80
}

// gutter is what the form draws to the left of an option: its border, the
// cursor and the checkbox, with a column to spare.
const gutter = 10

// fitted cuts every label to one line of a screen that wide.
//
// An option that wraps takes two rows of a list sized in options, so the list
// scrolls with nothing to show that it does; and the library wraps to its own
// idea of the width, which left second lines of two letters. One row for one
// option is the only arrangement in which what is on the screen is what there
// is to choose from. The description is what gives way: the name comes first
// and is never the part that is cut.
func fitted[T comparable](options []huh.Option[T], width int) []huh.Option[T] {
	room := max(width-gutter, 20)
	for index := range options {
		options[index].Key = ansi.Truncate(options[index].Key, room, "…")
	}
	return options
}

// componentsField is the selector both `install` and `components` show.
//
// Core is not in the list. It is not a choice, and offering a checkbox that
// cannot be cleared is a worse lie than not offering one.
//
// The height is given, and it is not decoration. Left to size itself, the
// library makes the list as tall as its options and then takes the title and
// the description out of that — so the last two components were below the
// edge, with no mark that the list went on. Measured on a real machine: eight
// components, six on the screen, and somebody who ticked every one they could
// see installed an editor without Terraform or Vault.
func componentsField(set component.Set, optional []string, selected *[]string, width int) huh.Field {
	options := fitted(componentOptions(set, optional, seeded(*selected)), width)
	return huh.NewMultiSelect[string]().
		Title("Which parts do you want?").
		Description("Core is always installed and is not listed.").
		Options(options...).
		Height(len(options) + headingRows).
		Value(selected)
}

// headingRows are the title and the description above the list, which the
// library counts as part of a field's height.
const headingRows = 2

// themeField offers the colourschemes this release can actually draw.
//
// A single choice rather than a toggle list: an editor loads one colourscheme,
// and the selector starts on the release's own default, so pressing enter is
// the same answer as saying nothing over a pipe.
func themeField(themes []theme.Theme, picked *string, width int) huh.Field {
	// Options before Value, and the order is load-bearing: the library seeds the
	// highlighted entry by scanning the options it already has for the one whose
	// value matches, and with none yet there is nothing to match against.
	return huh.NewSelect[string]().
		Title("Which colourscheme?").
		Options(fitted(themeOptions(themes), width)...).
		Value(picked)
}

// themeOptions is what that selector puts in front of somebody. Split out for
// the reason componentOptions is: so a test can read the list without reaching
// into the library's unexported fields.
func themeOptions(themes []theme.Theme) []huh.Option[string] {
	options := make([]huh.Option[string], 0, len(themes))
	for _, one := range themes {
		label := themeLabel(one)
		if one.Description != "" {
			label += " — " + one.Description
		}
		options = append(options, huh.NewOption(label, one.ID))
	}
	return options
}

// componentOptions is what the selector puts in front of somebody.
//
// Split out so a test can read it. The alternative was reaching into huh's
// unexported fields to find out what a built field offers, which would have
// been a test that breaks the next time the library is updated for reasons that
// have nothing to do with Chroma.
func componentOptions(set component.Set, optional []string, already map[string]bool) []huh.Option[string] {
	options := make([]huh.Option[string], 0, len(optional))
	for _, id := range optional {
		label := name(set, id)
		if description := set[id].Description; description != "" {
			label += " — " + description
		}
		options = append(options, huh.NewOption(label, id).Selected(already[id]))
	}
	return options
}

// translate turns the library's errors into this package's two.
//
// A closed pipe has to stay distinguishable from a person pressing escape: the
// first means there was nobody to ask and is misuse, the second is a decision
// and is not.
func translate(err error) error {
	switch {
	case errors.Is(err, huh.ErrUserAborted):
		return ErrAborted
	case errors.Is(err, io.EOF), errors.Is(err, io.ErrUnexpectedEOF):
		return ErrNoInput
	case strings.Contains(err.Error(), "EOF"):
		return ErrNoInput
	default:
		return err
	}
}
