package install

import (
	"fmt"
	"os"
)

// Overlooked names a Chroma configuration at Neovim's own path that no record
// describes, when what is being planned is the isolated installation beside
// it. It answers with a paragraph to print, or "" when there is nothing to say.
//
// Seen on a real machine: the record of a takeover was deleted by hand, and the
// next `chroma install` — which is the isolated one unless told otherwise —
// quietly made a second installation. Every `chroma` command from then on
// spoke about the new one, while a plain `nvim` went on starting the old tree,
// which nothing updated any more. Nothing was wrong enough to refuse: a Chroma
// checkout somebody keeps at that path is theirs to keep. It was wrong enough
// to say.
func Overlooked(paths Paths) string {
	if paths.AppName == "" {
		// A takeover: that path is the one being installed to.
		return ""
	}

	takeover, err := ResolvePaths(true)
	if err != nil || !isChromaTree(takeover.ConfigDir) {
		return ""
	}
	if _, err := os.Lstat(takeover.InstallState); err == nil {
		// Recorded: a second installation beside a managed one is refused
		// elsewhere, and is not this.
		return ""
	}

	return fmt.Sprintf(
		"Note: %s already holds a Chroma configuration, and nothing records an installation there.\n"+
			"This will be a second one beside it: `%s` starts the one being installed now, and a plain `nvim` keeps starting the other, which no `chroma` command will update.\n"+
			"If the one at %s is what you meant to replace, stop here, move or remove it, and run `chroma install --default`.",
		takeover.ConfigDir, "NVIM_APPNAME="+paths.AppName+" nvim", takeover.ConfigDir)
}
