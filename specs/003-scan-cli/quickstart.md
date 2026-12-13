# Quickstart: validating mimir-cli

In the dev shell, from the repository root. mimir running for the live rows:
`go run ./services/mimir` (key in `.envrc.local`). Build once: `go build -o /tmp/mimir-cli ./cmd/mimir-cli`.

## 1. Gates

`nix develop .#ci -c scripts/check` → every gate passed.

## 2. Argument mode (US2)

| Row | Command | Expect |
|---|---|---|
| a | `mimir-cli 9780141036144` | `✓ … Nineteen Eighty… — George Orwell · #n · …`, exit 0 |
| b | `mimir-cli 9780141036144 123` | two lines in order, second `✗ 123 not a valid barcode`, exit 1 |
| c | `mimir-cli -port 0` / `-port x` / `-bogus` | usage on stderr, exit 2 |
| d | `mimir-cli -h` | usage naming both modes, quitting, `-port`; exit 0 |
| e | `mimir-cli 036000291452 9790999999997` | `not a book`, `book not found`, exit 1 |
| f | `mimir-cli $(printf '1%.0s' $(seq 40))` | `not a valid barcode`, no lookup in mimir's log |

## 3. Piped mode

| Row | Command | Expect |
|---|---|---|
| g | `printf '9780141036144\n\n  123  \nq\n9780141036144\n' \| mimir-cli` | 2 lines (empty ignored, stops at `q`), summary on stderr `scanned 2 · found 1 · failed 1`, exit 1 |
| h | `printf '9780141036144\n' \| mimir-cli > out.txt` | `out.txt` has exactly one line, no escape codes |

## 4. Interactive session (US1), in a real terminal

| Row | Action | Expect |
|---|---|---|
| i | start `mimir-cli`, scan/type 3 codes quickly, one invalid | rows appear in scan order, waiting rows with a spinner then filled in; header counts update |
| j | type `q` | "finishing…" if any waiting, then summary `scanned 3 · found 2 · failed 1`, exit 0 |
| k | start, Ctrl+C twice while a lookup is waiting (stop mimir's network or use row m) | exits at once, waiting entry counted failed (cancelled) |
| l | `NO_COLOR=1 mimir-cli` | same layout, no colour, symbols still there |
| m | `mimir-cli > out.txt`, type codes, `q` | plain lines in `out.txt`, no escape codes, exit 0 |
| n | 20 scans at ~1/s (SC-001) | 20 rows, in order, none missing |

## 5. mimir down (US3)

| Row | Action | Expect |
|---|---|---|
| o | stop mimir, `mimir-cli 9780141036144` | `mimir is not reachable on 127.0.0.1:8080` within 10 s, exit 1 |
| p | `mimir-cli -port 8099 …` with mimir on 8099 | works |

## Results (2026-12-13)

Live rows ran against mimir on `MIMIR_PORT=8099` with the real Google Books key, which never appeared in mimir's log. Session rows were driven through a pseudo-terminal (80×24, Python `pty`) instead of typed by hand; the owner's own scan at the terminal is still to do.

| Row | Result |
|---|---|
| 1 | All 8 gates passed on `cli/1-lookups` and on `cli/2-session`. |
| a | `✓ 9780141036144  Nineteen Eighty Four — George Orwell  ·  #1  ·  new`, exit 0. |
| b | Book (`#2 · in catalog`), then `✗ 123  not a valid barcode`, exit 1. |
| c | `-port 0`, `-port x`, `-bogus`: reason and usage on stderr, exit 2. |
| d | Usage on stdout names both modes, how to quit and `-port`; exit 0. |
| e | `not a book`, `book not found`, exit 1. |
| f | `not a valid barcode`, exit 1, and the code is absent from mimir's log. |
| g | 2 lines; stderr `scanned 2 · found 1 · failed 1`; exit 1. |
| h | 1 line, 0 ESC bytes. |
| i | Waiting rows show a spinner, then fill in; the header counts update. |
| j | `q` → `scanned 3 · found 2 · failed 1`, exit 0. |
| k | First Ctrl+C: "finishing 1 lookups… (Ctrl+C to cancel)". Second: `✗ … cancelled`, exit 0 in 0.01 s. |
| l | `NO_COLOR=1`: no colour codes; the symbols remain. |
| m | `> out.txt`: plain rows plus the summary, 0 ESC bytes, exit 0. |
| n | 20 scans at one per second (20.8 s): 20 rows, all in scan order. |
| o | mimir stopped: `mimir is not reachable on 127.0.0.1:8099` in 0.006 s, exit 1; the same on the default 8080. A listener that never answers: `did not answer within 10 s` after 10.02 s. |
| p | Every live row ran with `-port 8099`. |

Also checked:
- Ctrl+C while waiting for piped input, and Ctrl+C mid-lookup in argument mode, both exit 130 after the summary.
- A catalog hit takes 5–6 ms end to end (SC-002).
- Test coverage: `session` and `plain` 100%, `scan` 98.6%, `tui` 92.1%, `main` 74.3%. The lines `main` doesn't reach start a real terminal session, which rows i–n covered.
