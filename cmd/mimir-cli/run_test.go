package main

import (
	"bytes"
	"context"
	"io"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/ph/cetautomatix/cmd/mimir-cli/internal/mimirtest"
	"github.com/ph/cetautomatix/cmd/mimir-cli/internal/scan"
)

// runTool runs the command with stdin and returns its exit status, stdout and stderr.
func runTool(t *testing.T, stdin io.Reader, args ...string) (int, string, string) {
	t.Helper()
	var out, errw bytes.Buffer
	status := run(args, stdin, &out, &errw)
	return status, out.String(), errw.String()
}

func lines(s string) []string {
	s = strings.TrimSuffix(s, "\n")
	if s == "" {
		return nil
	}
	return strings.Split(s, "\n")
}

func TestUsage(t *testing.T) {
	for _, flag := range []string{"-h", "-help", "--help"} {
		status, out, _ := runTool(t, nil, flag)
		if status != exitOK {
			t.Errorf("%s: status %d, want 0", flag, status)
		}
		for _, want := range []string{"quit", "Ctrl+D", "-port", "mimir-cli 9780141036144", "| mimir-cli", "-covers MODE", "auto, on or off"} {
			if !strings.Contains(out, want) {
				t.Errorf("%s: usage lacks %q", flag, want)
			}
		}
	}
}

func TestMisuse(t *testing.T) {
	for _, args := range [][]string{{"-bogus"}, {"-port", "0"}, {"-port", "70000"}, {"-port", "x"}, {"-port", "-1"}, {"-covers", "bogus"}, {"-covers", ""}} {
		status, out, errw := runTool(t, nil, append(args, mimirtest.Book)...)
		if status != exitUsage {
			t.Errorf("%v: status %d, want %d", args, status, exitUsage)
		}
		if out != "" || !strings.Contains(errw, "Usage:") {
			t.Errorf("%v: want usage on stderr only, got stdout %q stderr %q", args, out, errw)
		}
	}
}

func TestCoversFlag(t *testing.T) {
	_, _, errw := runTool(t, nil, "-covers", "sometimes", mimirtest.Book)
	if !strings.Contains(errw, "-covers must be auto, on or off") {
		t.Errorf("stderr %q", errw)
	}
	// Outside the terminal session the flag changes nothing (spec 006 FR-009).
	srv := mimirtest.NewServer(t)
	port := strconv.Itoa(srv.Port)
	_, want, _ := runTool(t, nil, "-port", port, mimirtest.Book)
	for _, mode := range []string{"auto", "on", "off"} {
		status, out, _ := runTool(t, nil, "-port", port, "-covers", mode, mimirtest.Book)
		if status != exitOK || out != want {
			t.Errorf("-covers %s: status %d, stdout %q, want 0 and %q", mode, status, out, want)
		}
		if strings.Contains(out, "\x1b") {
			t.Errorf("-covers %s: escape sequence in output", mode)
		}
	}
}

func TestArgumentMode(t *testing.T) {
	srv := mimirtest.NewServer(t)
	port := strconv.Itoa(srv.Port)

	status, out, errw := runTool(t, nil, "-port", port, mimirtest.Book)
	if status != exitOK {
		t.Errorf("one book: status %d, want 0", status)
	}
	if l := lines(out); len(l) != 1 || !strings.HasPrefix(l[0], "✓ "+mimirtest.Book+"  Nineteen Eighty-Four — George Orwell") {
		t.Errorf("one book: stdout %q", out)
	}
	if strings.TrimSpace(errw) != "scanned 1 · found 1 · failed 0" {
		t.Errorf("one book: stderr %q", errw)
	}

	status, out, _ = runTool(t, nil, "-port", port, " "+mimirtest.Book+" ", "", mimirtest.InvalidCode, mimirtest.NotABook, mimirtest.Missing)
	if status != exitFailed {
		t.Errorf("mixed: status %d, want 1", status)
	}
	want := []string{"✓ " + mimirtest.Book, "✗ 123  not a valid barcode", "✗ 036000291452  not a book", "✗ 9790999999997  book not found"}
	got := lines(out)
	if len(got) != len(want) {
		t.Fatalf("mixed: stdout %q", out)
	}
	for i := range want {
		if !strings.HasPrefix(got[i], want[i]) {
			t.Errorf("mixed line %d = %q, want prefix %q", i, got[i], want[i])
		}
	}
	if !equal(srv.Requests(), []string{mimirtest.Book, mimirtest.Book, mimirtest.InvalidCode, mimirtest.NotABook, mimirtest.Missing}) {
		t.Error("codes were not sent once each, in order")
	}
}

func TestPipedMode(t *testing.T) {
	srv := mimirtest.NewServer(t)
	in := strings.NewReader(mimirtest.Book + "\n\n  123  \nQuit\n" + mimirtest.Book + "\n")
	status, out, errw := runTool(t, in, "-port", strconv.Itoa(srv.Port))
	if status != exitFailed {
		t.Errorf("status %d, want 1", status)
	}
	if l := lines(out); len(l) != 2 || !strings.HasPrefix(l[0], "✓ ") || l[1] != "✗ 123  not a valid barcode" {
		t.Errorf("stdout %q", out)
	}
	if strings.TrimSpace(errw) != "scanned 2 · found 1 · failed 1" {
		t.Errorf("stderr %q", errw)
	}
	if strings.ContainsRune(out, '\x1b') {
		t.Error("stdout holds terminal control codes")
	}

	status, out, errw = runTool(t, strings.NewReader(mimirtest.Book+"\n"), "-port", strconv.Itoa(srv.Port))
	if status != exitOK || len(lines(out)) != 1 || strings.TrimSpace(errw) != "scanned 1 · found 1 · failed 0" {
		t.Errorf("one piped book: status %d stdout %q stderr %q", status, out, errw)
	}
	status, out, _ = runTool(t, strings.NewReader("\n  \n"), "-port", strconv.Itoa(srv.Port))
	if status != exitOK || out != "" {
		t.Errorf("empty input: status %d stdout %q", status, out)
	}
}

func TestMimirCannotAnswer(t *testing.T) {
	srv := mimirtest.NewServer(t)
	closed := mimirtest.ClosedPort(t)
	start := time.Now()
	status, out, _ := runTool(t, nil, "-port", strconv.Itoa(closed), mimirtest.Book)
	want := "✗ " + mimirtest.Book + "  mimir is not reachable on 127.0.0.1:" + strconv.Itoa(closed)
	if status != exitFailed || strings.TrimSpace(out) != want {
		t.Errorf("closed port: status %d stdout %q, want %q", status, out, want)
	}
	if d := time.Since(start); d > 2*time.Second {
		t.Errorf("closed port took %v", d)
	}

	_, out, _ = runTool(t, nil, "-port", strconv.Itoa(srv.Port), mimirtest.Unavailable, mimirtest.Broken)
	l := lines(out)
	if len(l) != 2 || !strings.HasSuffix(l[0], "try again later") || !strings.HasSuffix(l[1], "check mimir's log or its Google Books key") {
		t.Errorf("503/500: stdout %q", out)
	}
}

func TestInterrupted(t *testing.T) {
	srv := mimirtest.NewServer(t)
	c, err := scan.NewClient(srv.Port)
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	var out, errw bytes.Buffer
	l := &lookups{c: c, port: srv.Port, out: &out, errw: &errw}
	if status := l.run(ctx, argCodes([]string{mimirtest.Book})); status != exitInterrupted {
		t.Errorf("status %d, want %d", status, exitInterrupted)
	}
	if !strings.Contains(errw.String(), "scanned 0") {
		t.Errorf("stderr %q", errw.String())
	}

	// Interrupted while waiting for piped input that never comes.
	pr, pw := io.Pipe()
	t.Cleanup(func() { _ = pw.Close() })
	ctx, cancel = context.WithCancel(context.Background())
	done := make(chan int)
	go func() { done <- l.run(ctx, lineCodes(ctx, pr)) }()
	cancel()
	select {
	case status := <-done:
		if status != exitInterrupted {
			t.Errorf("piped: status %d, want %d", status, exitInterrupted)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("piped mode did not stop on interrupt")
	}
}

func TestChooseMode(t *testing.T) {
	tests := []struct {
		name               string
		nArgs              int
		stdinTTY, stdoutTT bool
		want               mode
	}{
		{"arguments win", 2, true, true, modeArgs},
		{"arguments with a pipe", 1, false, false, modeArgs},
		{"piped input", 0, false, true, modePiped},
		{"piped input, redirected output", 0, false, false, modePiped},
		{"terminal", 0, true, true, modeSession},
		{"terminal, redirected output", 0, true, false, modePlainSession},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := chooseMode(tt.nArgs, tt.stdinTTY, tt.stdoutTT); got != tt.want {
				t.Errorf("chooseMode = %d, want %d", got, tt.want)
			}
		})
	}
}

func equal(a, b []string) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}
