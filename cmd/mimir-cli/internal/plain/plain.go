// Package plain is the interactive session when input is a terminal but output is redirected:
// keyboard lines in, plain rows out, with the same rules as the Bubble Tea session (research R4).
package plain

import (
	"bufio"
	"fmt"
	"io"
	"os"
	"strings"

	"github.com/ph/cetautomatix/cmd/mimir-cli/internal/scan"
	"github.com/ph/cetautomatix/cmd/mimir-cli/internal/session"
)

// Run reads codes from in until EOF, q or quit, or a signal; submits each to e; prints each
// result to out in scan order; then prints the summary and returns 0. A first signal stops
// input and waits for lookups in progress, a second cancels them (FR-005).
func Run(in io.Reader, out io.Writer, e *session.Engine, port int, sig <-chan os.Signal) int {
	read := make(chan string)
	go func() {
		defer close(read)
		sc := bufio.NewScanner(in)
		for sc.Scan() {
			read <- sc.Text()
		}
	}()
	lines := read // set to nil once input stops; the reader is left blocked until exit

	printed := 0
	flush := func() {
		released := e.Released()
		for _, en := range released[printed:] {
			_, _ = fmt.Fprintln(out, scan.Row(en.Result, port, 0))
		}
		printed = len(released)
	}

	draining := false
	stop := func() {
		draining = true
		e.Quit()
		lines = nil // a nil channel is never ready: stop reading
	}
	for {
		if draining && e.Pending() == 0 {
			flush()
			c := e.Counts()
			_, _ = fmt.Fprintln(out, scan.Summary(c.Scanned, c.Found, c.Failed))
			return 0
		}
		select {
		case line, ok := <-lines:
			if !ok {
				stop()
				continue
			}
			code := scan.Normalize(line)
			switch {
			case code == "":
			case strings.EqualFold(code, "q"), strings.EqualFold(code, "quit"):
				stop()
			default:
				e.Submit(code)
			}
		case <-sig:
			if draining {
				e.Cancel()
			} else {
				stop()
			}
		case <-e.Updates():
			flush()
		}
	}
}
