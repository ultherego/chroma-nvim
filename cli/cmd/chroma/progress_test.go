package main

import (
	"bytes"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/charmbracelet/x/ansi"

	"github.com/ultherego/chroma-nvim/cli/internal/install"
)

// drawing is a sink with a live line that writes where a test can read it, on
// a screen of a known width and a clock the test moves.
func drawing(t *testing.T, width int) (lineSink, *os.File, *bytes.Buffer, *time.Time) {
	t.Helper()

	out, err := os.CreateTemp(t.TempDir(), "out")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { out.Close() })

	clock := time.Date(2026, 1, 1, 12, 0, 0, 0, time.UTC)
	drawn := &bytes.Buffer{}
	live := &liveLine{out: drawn, now: func() time.Time { return clock }, width: func() int { return width }}
	return lineSink{out: out, live: live}, out, drawn, &clock
}

// The bootstrap takes minutes and used to print its name and then nothing, so
// a run that was working and a run that had hung looked the same. On a terminal
// the child's latest line is shown under the step, with how long it has been.
func TestAStepThatTakesMinutesShowsItIsAlive(t *testing.T) {
	sink, _, drawn, clock := drawing(t, 60)

	sink.Emit(install.Event{Step: "bootstrap", Status: install.StatusStart})
	*clock = clock.Add(75 * time.Second)
	sink.Emit(install.Event{Status: install.StatusProgress,
		Message: "\x1b[35m[mason]\x1b[0m   installing  \x1b[36mlua-language-server\x1b[0m and a good deal more than fits on a line this narrow"})

	shown := drawn.String()
	if !strings.HasPrefix(shown, toLineStart+eraseLine) || !strings.HasSuffix(shown, toLineStart) {
		t.Fatalf("the line is not drawn over itself and left at its start: %q", shown)
	}

	text := strings.TrimSuffix(strings.TrimPrefix(shown, toLineStart+eraseLine), toLineStart)
	if strings.Contains(text, "\x1b") || strings.Contains(text, "\n") {
		t.Errorf("the child's own escapes or a newline reached the line: %q", text)
	}
	if !strings.Contains(text, "1m15s") || !strings.Contains(text, "[mason] installing lua-language-server") {
		t.Errorf("the line does not say how long and what: %q", text)
	}
	// Short of the edge, or it wraps and can no longer be erased as one line.
	if got := ansi.StringWidth(text); got >= 60 {
		t.Errorf("the line is %d columns on a screen of 60: %q", got, text)
	}
}

// What is drawn in passing is gone before anything that stays is printed, and
// nothing is erased that was not drawn.
func TestTheLiveLineIsErasedBeforeAnythingThatStays(t *testing.T) {
	sink, out, drawn, clock := drawing(t, 80)

	sink.Emit(install.Event{Step: "bootstrap", Status: install.StatusStart})
	if drawn.Len() != 0 {
		t.Errorf("something was erased before anything was drawn: %q", drawn.String())
	}

	sink.Emit(install.Event{Status: install.StatusProgress, Message: "first"})
	// Faster than a screen is worth repainting.
	*clock = clock.Add(10 * time.Millisecond)
	sink.Emit(install.Event{Status: install.StatusProgress, Message: "second"})
	if strings.Contains(drawn.String(), "second") {
		t.Errorf("every line was drawn, however fast they came: %q", drawn.String())
	}
	*clock = clock.Add(time.Second)
	sink.Emit(install.Event{Status: install.StatusProgress, Message: "third"})
	if !strings.Contains(drawn.String(), "third") {
		t.Errorf("a line a second later was not drawn: %q", drawn.String())
	}

	drawn.Reset()
	sink.Emit(install.Event{Step: "bootstrap", Status: install.StatusDone, Message: "ok"})
	if drawn.String() != toLineStart+eraseLine {
		t.Errorf("the live line was left under what followed: %q", drawn.String())
	}

	drawn.Reset()
	sink.Emit(install.Event{Step: "record", Status: install.StatusStart})
	if drawn.Len() != 0 {
		t.Errorf("a line already erased was erased again: %q", drawn.String())
	}

	printed, err := os.ReadFile(out.Name())
	if err != nil {
		t.Fatal(err)
	}
	if string(printed) != "  bootstrap...\n  bootstrap: ok\n  record...\n" {
		t.Errorf("the lines that stay changed: %q", printed)
	}
}

// Where nothing can be redrawn — a pipe, a file, a run that asked to be plain —
// what is printed is exactly what it always was, with no escape in it.
func TestNothingIsDrawnWhereThereIsNoScreen(t *testing.T) {
	out, err := os.CreateTemp(t.TempDir(), "out")
	if err != nil {
		t.Fatal(err)
	}
	defer out.Close()

	sink := watching(out)
	if sink.live != nil {
		t.Fatal("a file was taken for a terminal")
	}

	sink.Emit(install.Event{Step: "bootstrap", Status: install.StatusStart})
	sink.Emit(install.Event{Status: install.StatusProgress, Message: "\x1b[35mnoise\x1b[0m"})
	sink.Emit(install.Event{Step: "bootstrap", Status: install.StatusDone})

	printed, err := os.ReadFile(out.Name())
	if err != nil {
		t.Fatal(err)
	}
	if string(printed) != "  bootstrap...\n" {
		t.Errorf("printed %q, want the one line", printed)
	}
}
