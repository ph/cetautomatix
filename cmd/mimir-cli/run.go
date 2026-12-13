package main

import (
	"bufio"
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"os/signal"
	"strings"

	tea "charm.land/bubbletea/v2"

	"github.com/ph/cetautomatix/cmd/mimir-cli/internal/cover"
	"github.com/ph/cetautomatix/cmd/mimir-cli/internal/plain"
	"github.com/ph/cetautomatix/cmd/mimir-cli/internal/scan"
	"github.com/ph/cetautomatix/cmd/mimir-cli/internal/session"
	"github.com/ph/cetautomatix/cmd/mimir-cli/internal/tui"
	"github.com/ph/cetautomatix/services/mimir/client"
)

// Exit statuses (contracts/cli.md). 130 is the shell's convention for an interrupt.
const (
	exitOK          = 0
	exitFailed      = 1
	exitUsage       = 2
	exitInterrupted = 130
)

const usage = `Usage:
  mimir-cli [-port N] [-covers MODE] [code ...]

Sends barcodes or ISBNs to mimir on 127.0.0.1 and shows each book.

  mimir-cli 9780141036144 ...   look up the codes given, one line each, then exit
  mimir-cli                     start a session: scan or type codes, one per line
  ... | mimir-cli               look up piped codes, one per line

To quit a session, type q or quit, or press Ctrl+D or Ctrl+C. Quitting waits for
lookups still in progress; press Ctrl+C again to cancel them.

Options:
  -port N       mimir's port on 127.0.0.1 (default 8080)
  -covers MODE  book covers in a session: auto, on or off (default auto)
  -h            show this help

Exit status: 0 every code found (or a session ended), 1 a code was not found,
2 misuse, 130 interrupted.
`

// coverModes are the -covers values (spec 006 contracts/cli-covers.md).
var coverModes = map[string]tui.CoverMode{"auto": tui.CoversAuto, "on": tui.CoversOn, "off": tui.CoversOff}

// mode is how codes reach the tool (research R4).
type mode int

const (
	modeArgs mode = iota
	modePiped
	modeSession      // keyboard in, terminal out: the Bubble Tea UI
	modePlainSession // keyboard in, output redirected: plain lines
)

// chooseMode applies research R4: arguments win; otherwise only whether stdin is a terminal
// decides between a session and piped mode, and stdout only decides the session's styling.
func chooseMode(nArgs int, stdinTTY, stdoutTTY bool) mode {
	switch {
	case nArgs > 0:
		return modeArgs
	case !stdinTTY:
		return modePiped
	case stdoutTTY:
		return modeSession
	default:
		return modePlainSession
	}
}

func run(args []string, stdin io.Reader, stdout, stderr io.Writer) int {
	fs := flag.NewFlagSet("mimir-cli", flag.ContinueOnError)
	fs.SetOutput(io.Discard)
	port := fs.Int("port", 8080, "")
	coversFlag := fs.String("covers", "auto", "")
	if err := fs.Parse(args); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			_, _ = fmt.Fprint(stdout, usage)
			return exitOK
		}
		_, _ = fmt.Fprintf(stderr, "mimir-cli: %v\n\n%s", err, usage)
		return exitUsage
	}
	if *port < 1 || *port > 65535 {
		_, _ = fmt.Fprintf(stderr, "mimir-cli: -port must be between 1 and 65535\n\n%s", usage)
		return exitUsage
	}
	covers, ok := coverModes[*coversFlag]
	if !ok {
		_, _ = fmt.Fprintf(stderr, "mimir-cli: -covers must be auto, on or off\n\n%s", usage)
		return exitUsage
	}
	c, err := scan.NewClient(*port)
	if err != nil {
		_, _ = fmt.Fprintf(stderr, "mimir-cli: %v\n", err)
		return exitFailed
	}

	switch m := chooseMode(fs.NArg(), isTerminal(stdin), isTerminal(stdout)); m {
	case modeArgs, modePiped:
		ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
		defer stop()
		l := &lookups{c: c, port: *port, out: stdout, errw: stderr}
		if m == modeArgs {
			return l.run(ctx, argCodes(fs.Args()))
		}
		return l.run(ctx, lineCodes(ctx, stdin))
	default:
		opts := tui.Options{Covers: covers, NoColor: os.Getenv("NO_COLOR") != ""}
		return runSession(m, c, *port, opts, stdin, stdout, stderr)
	}
}

// runSession runs an interactive session until the user quits; it always ends with the
// summary on stdout and exit status 0 (FR-005, FR-012).
func runSession(m mode, c client.ClientWithResponsesInterface, port int, opts tui.Options, stdin io.Reader, stdout, stderr io.Writer) int {
	e := session.New(context.Background(), func(ctx context.Context, code string) scan.Result {
		return scan.Lookup(ctx, c, code)
	})
	defer func() { e.Cancel(); e.Wait() }()

	if m == modePlainSession {
		sigs := make(chan os.Signal, 2)
		signal.Notify(sigs, os.Interrupt)
		defer signal.Stop(sigs)
		return plain.Run(stdin, stdout, e, port, sigs)
	}

	// In the terminal's raw mode Ctrl+C arrives as a key; Bubble Tea turns an external
	// SIGINT into an interrupt message. Both reach the model, so no signal.Notify here.
	// Covers (spec 006): never a forced picture protocol, only what the terminal reports.
	opts.Fetch, opts.Cache = cover.NewFetcher().Fetch, cover.NewCache(100)
	if _, err := tea.NewProgram(tui.New(e, port, opts), tea.WithInput(stdin), tea.WithOutput(stdout)).Run(); err != nil {
		_, _ = fmt.Fprintf(stderr, "mimir-cli: %v\n", err)
		return exitFailed
	}
	n := e.Counts()
	_, _ = fmt.Fprintln(stdout, scan.Summary(n.Scanned, n.Found, n.Failed))
	return exitOK
}

// isTerminal reports whether f is an *os.File attached to a terminal.
func isTerminal(f any) bool {
	file, ok := f.(*os.File)
	if !ok {
		return false
	}
	info, err := file.Stat()
	return err == nil && info.Mode()&os.ModeCharDevice != 0
}

// lookups runs argument and piped mode: codes one after another, one plain row each on out,
// the summary on errw (FR-002, FR-011).
type lookups struct {
	c    client.ClientWithResponsesInterface
	port int
	out  io.Writer
	errw io.Writer
}

// code is one input from next; err is set when input could not be read.
type code struct {
	text string
	err  error
}

func (l *lookups) run(ctx context.Context, next func() (code, bool)) int {
	var scanned, found int
	finish := func(status int) int {
		_, _ = fmt.Fprintln(l.errw, scan.Summary(scanned, found, scanned-found))
		return status
	}
	for {
		in, ok := next()
		if ctx.Err() != nil {
			return finish(exitInterrupted)
		}
		if !ok {
			break
		}
		if in.err != nil {
			_, _ = fmt.Fprintf(l.errw, "mimir-cli: reading input: %v\n", in.err)
			return finish(exitFailed)
		}
		r := scan.Lookup(ctx, l.c, in.text)
		scanned++
		if r.Found() {
			found++
		}
		_, _ = fmt.Fprintln(l.out, scan.Row(r, l.port, 0))
		if ctx.Err() != nil {
			return finish(exitInterrupted)
		}
	}
	if found < scanned {
		return finish(exitFailed)
	}
	return finish(exitOK)
}

// argCodes yields the non-empty arguments, trimmed, in order.
func argCodes(args []string) func() (code, bool) {
	return func() (code, bool) {
		for len(args) > 0 {
			c := scan.Normalize(args[0])
			args = args[1:]
			if c != "" {
				return code{text: c}, true
			}
		}
		return code{}, false
	}
}

// lineCodes yields the non-empty lines of r, trimmed, until EOF or a q/quit line. Lines are
// read in a goroutine so that an interrupt is noticed while waiting for input.
func lineCodes(ctx context.Context, r io.Reader) func() (code, bool) {
	lines := make(chan code)
	go func() {
		defer close(lines)
		sc := bufio.NewScanner(r)
		for sc.Scan() {
			select {
			case lines <- code{text: sc.Text()}:
			case <-ctx.Done():
				return
			}
		}
		if err := sc.Err(); err != nil {
			select {
			case lines <- code{err: err}:
			case <-ctx.Done():
			}
		}
	}()
	return func() (code, bool) {
		for {
			select {
			case <-ctx.Done():
				return code{}, false
			case in, ok := <-lines:
				if !ok {
					return code{}, false
				}
				if in.err != nil {
					return in, true
				}
				in.text = scan.Normalize(in.text)
				if in.text == "" {
					continue
				}
				if isQuit(in.text) {
					return code{}, false
				}
				return in, true
			}
		}
	}
}

// isQuit reports whether a trimmed line asks to stop: q or quit, in any letter case.
func isQuit(line string) bool {
	return strings.EqualFold(line, "q") || strings.EqualFold(line, "quit")
}
