package cli

import (
	"context"
	"fmt"
	"io"
	"os"
	"strconv"
	"time"

	"github.com/spf13/cobra"
	"golang.org/x/term"
)

var spinnerFrames = []string{"⠋", "⠙", "⠹", "⠸", "⠼", "⠴", "⠦", "⠧", "⠇", "⠏"}

const spinnerInterval = 100 * time.Millisecond

// isTerminal reports whether w is a terminal: a writer that knows (a wrapper, a test's buffer) says so with
// an IsTerminal method, a file asks the kernel.
func isTerminal(w io.Writer) bool {
	if t, ok := w.(interface{ IsTerminal() bool }); ok {
		return t.IsTerminal()
	}
	f, ok := w.(interface{ Fd() uintptr })
	return ok && term.IsTerminal(int(f.Fd()))
}

// useColor reports whether ANSI color should be emitted to w.
func useColor(w io.Writer) bool {
	return os.Getenv("NO_COLOR") == "" && isTerminal(w)
}

// animDisabledKey carries the resolved --no-anim decision on the command
// context. It is set once per invocation in the root PersistentPreRunE, so it is
// per-command state — never a package global — and concurrent in-process
// Execute calls cannot race on it.
type animDisabledKey struct{}

// withAnimDisabled returns ctx carrying the --no-anim decision for one command.
func withAnimDisabled(ctx context.Context, disabled bool) context.Context {
	return context.WithValue(ctx, animDisabledKey{}, disabled)
}

// animDisabledFromCmd reads the --no-anim decision off cmd's context. It is
// false when unset (a bare command or a path that skipped PersistentPreRunE).
func animDisabledFromCmd(cmd *cobra.Command) bool {
	ctx := cmd.Context()
	if ctx == nil {
		return false
	}
	disabled, _ := ctx.Value(animDisabledKey{}).(bool)
	return disabled
}

// envFlag reads an opt-out environment variable. Values follow strconv.ParseBool
// ("1", "t", "true" and their false counterparts "0", "f", "false", in any of
// ParseBool's casings); unset or empty is false. A value ParseBool cannot read
// still counts as true: someone set the opt-out, so honour it.
func envFlag(name string) bool {
	v := os.Getenv(name)
	if v == "" {
		return false
	}
	b, err := strconv.ParseBool(v)
	return err != nil || b
}

// animationsEnabled reports whether motion is allowed at all (--no-anim flag and
// PACTO_NO_ANIM env both off). It does NOT consider color or TTY — callers add
// those. This governs the spinner (motion regardless of color); animate adds
// color on top for color-only reveals.
func animationsEnabled(cmd *cobra.Command) bool {
	return !animDisabledFromCmd(cmd) && !envFlag("PACTO_NO_ANIM")
}

// animate reports whether a colored animation should play on w: motion enabled
// AND color enabled (TTY + NO_COLOR unset).
func animate(cmd *cobra.Command, w io.Writer) bool {
	return animationsEnabled(cmd) && useColor(w)
}

const (
	glyphCheck = "✓" // U+2713
	glyphCross = "✗" // U+2717

	// ansiAccent is the brand accent (terracotta #b8612f, read on light and dark terminals) as a truecolor SGR; ansiReset clears it.
	ansiAccent = "\033[38;2;184;97;47m"
	ansiReset  = "\033[0m"
)

// checkGlyph returns a green ✓ when color, else a plain ✓. Pure.
func checkGlyph(color bool) string {
	if color {
		return "\033[32m" + glyphCheck + "\033[0m"
	}
	return glyphCheck
}

// crossGlyph returns a red ✗ when color, else a plain ✗. Pure.
func crossGlyph(color bool) string {
	if color {
		return "\033[31m" + glyphCross + "\033[0m"
	}
	return glyphCross
}

// okGlyph returns "✓ " (green when color enabled for w) or "" off-TTY/no-color.
func okGlyph(w io.Writer) string {
	if !useColor(w) {
		return ""
	}
	return checkGlyph(true) + " "
}

// checkLine renders the spinner-success line, e.g. "✓ Pulled in 1.2s". Pure.
func checkLine(label string, d time.Duration, color bool) string {
	return fmt.Sprintf("%s %s in %s", checkGlyph(color), label, d.Round(100*time.Millisecond))
}

type spinner struct {
	w     io.Writer
	color bool
	stop  chan struct{}
	done  chan struct{}
}

// startSpinner animates on stderr until Stop is called. It is a no-op when
// format is not "text" or stderr is not a terminal, so JSON output, pipes and
// CI logs stay clean.
func startSpinner(cmd *cobra.Command, format, label string) *spinner {
	return startSpinnerLabel(cmd, format, func() string { return label })
}

// startSpinnerLabel is the one spinner constructor: it re-renders label() on
// every tick, so a fixed caption and a live count (startSpinnerCounted) are the
// same animation with a different expression.
func startSpinnerLabel(cmd *cobra.Command, format string, label func() string) *spinner {
	w := cmd.ErrOrStderr()
	if format != "text" || !isTerminal(w) || !animationsEnabled(cmd) {
		return &spinner{}
	}
	s := &spinner{
		w:     w,
		color: useColor(w),
		stop:  make(chan struct{}),
		done:  make(chan struct{}),
	}
	writeFrame(w, frameGlyph(0, s.color), label()) // first frame synchronously
	go s.run(label)
	return s
}

func (s *spinner) run(label func() string) {
	defer close(s.done)
	t := time.NewTicker(spinnerInterval)
	defer t.Stop()
	i := 0
	for {
		select {
		case <-s.stop:
			return
		case <-t.C:
			i = (i + 1) % len(spinnerFrames)
			writeFrame(s.w, frameGlyph(i, s.color), label())
		}
	}
}

// Stop halts the spinner and clears its line. No-op on a no-op spinner.
// Must be called exactly once per startSpinner: a second call on a live
// spinner closes an already-closed channel and panics.
func (s *spinner) Stop() {
	if s.stop == nil {
		return
	}
	close(s.stop)
	<-s.done
	_, _ = fmt.Fprint(s.w, "\r\033[K")
}

// StopOK halts the spinner, clears its line, then prints checkLine on success.
// No-op clear on a no-op spinner; the caller still gets the line printed.
func (s *spinner) StopOK(label string, start time.Time) {
	s.Stop() // existing clear of "\r\033[K"
	w := s.w
	if w == nil {
		return
	}
	_, _ = fmt.Fprintln(w, checkLine(label, time.Since(start), s.color))
}

func frameGlyph(i int, color bool) string {
	g := spinnerFrames[i]
	if color {
		return ansiAccent + g + ansiReset
	}
	return g
}

func writeFrame(w io.Writer, glyph, label string) {
	_, _ = fmt.Fprintf(w, "\r%s %s", glyph, label)
}
