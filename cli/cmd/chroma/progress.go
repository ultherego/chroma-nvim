package main

import (
	"fmt"
	"io"
	"os"
	"strings"
	"sync"
	"time"

	"github.com/charmbracelet/x/ansi"
	"github.com/charmbracelet/x/term"

	"github.com/ultherego/chroma-nvim/cli/internal/install"
)

// watching is the sink a command reports through: the lines it always printed,
// and on a terminal one more line underneath that shows the step is alive.
func watching(out *os.File) lineSink {
	sink := lineSink{out: out}
	if !term.IsTerminal(out.Fd()) || plainAsked() {
		return sink
	}
	sink.live = &liveLine{
		out: out,
		now: time.Now,
		width: func() int {
			if width, _, err := term.GetSize(out.Fd()); err == nil && width > 0 {
				return width
			}
			return 80
		},
	}
	return sink
}

// plainAsked is the same switch that turns the selectors into printed
// questions. Somebody who asked for no drawing gets none here either.
func plainAsked() bool {
	switch os.Getenv("CHROMA_PLAIN") {
	case "", "0":
		return false
	}
	return true
}

// lineSink prints progress as it happens.
type lineSink struct {
	out *os.File

	// live is nil wherever a line cannot be redrawn: a pipe, a file, a run
	// that asked to be plain. What is printed there is exactly what it was.
	live *liveLine
}

func (s lineSink) Emit(event install.Event) {
	if event.Status == install.StatusProgress {
		// The child's own output. All of it goes to the log; on a terminal the
		// latest line is shown in passing, because the step that produces it
		// takes minutes and used to print its name and then nothing.
		if s.live != nil {
			s.live.show(event.Message)
		}
		return
	}

	// Anything else is a line of its own, so whatever was drawn in passing
	// goes first.
	if s.live != nil {
		s.live.clear()
	}

	switch event.Status {
	case install.StatusStart:
		fmt.Fprintf(s.out, "  %s...\n", event.Step)
		if s.live != nil {
			s.live.begin()
		}
	case install.StatusDone:
		if event.Message != "" {
			fmt.Fprintf(s.out, "  %s: %s\n", event.Step, event.Message)
		}
	case install.StatusWarning:
		fmt.Fprintf(s.out, "  %s: %s\n", event.Step, event.Message)
	}
}

// liveLine is one line that is drawn over itself while a step runs.
//
// It is never left behind. It is written without a newline and the cursor is
// returned to the start of it, so the next thing printed — by this sink or by
// the command after the installer has returned — begins on that line rather
// than after it; and every event that is not progress erases it first.
type liveLine struct {
	out   io.Writer
	now   func() time.Time
	width func() int

	mu      sync.Mutex
	started time.Time
	drawn   time.Time
	dirty   bool
}

// redrawEvery bounds how often the line is drawn. A plugin manager prints
// hundreds of lines a second, and a terminal asked to repaint for each of them
// shows a blur and slows the run it is reporting on.
const redrawEvery = 100 * time.Millisecond

const (
	toLineStart = "\r"
	eraseLine   = "\x1b[2K"
)

// begin marks the start of a step, which is what the time shown counts from.
func (l *liveLine) begin() {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.started = l.now()
	l.drawn = time.Time{}
}

// show draws one line of the child's output in place of the last.
func (l *liveLine) show(message string) {
	l.mu.Lock()
	defer l.mu.Unlock()

	at := l.now()
	if !l.drawn.IsZero() && at.Sub(l.drawn) < redrawEvery {
		return
	}

	// The child colours its output and may move the cursor; none of that is
	// replayed into a line this is responsible for erasing.
	text := strings.Join(strings.Fields(ansi.Strip(message)), " ")
	if text == "" {
		return
	}

	line := fmt.Sprintf("    %s  %s", elapsed(at.Sub(l.started)), text)
	// One column short of the edge: a line that reaches it wraps on some
	// terminals, and a wrapped line cannot be erased by erasing one.
	line = ansi.Truncate(line, max(l.width()-1, 20), "…")

	fmt.Fprint(l.out, toLineStart+eraseLine+line+toLineStart)
	l.drawn = at
	l.dirty = true
}

// clear erases the line, if there is one.
func (l *liveLine) clear() {
	l.mu.Lock()
	defer l.mu.Unlock()
	if !l.dirty {
		return
	}
	fmt.Fprint(l.out, toLineStart+eraseLine)
	l.dirty = false
}

// elapsed is a duration as somebody waiting reads it.
func elapsed(d time.Duration) string {
	seconds := int(d.Seconds())
	if seconds < 60 {
		return fmt.Sprintf("%2ds", seconds)
	}
	return fmt.Sprintf("%dm%02ds", seconds/60, seconds%60)
}
