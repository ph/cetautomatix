# Quickstart: validating book covers

Run these in the dev shell from the repository root, with mimir running (`go run ./services/mimir`
in the main checkout, where the key is loaded). Build the tool once:
`go build -o /tmp/mimir-cli ./cmd/mimir-cli`.

## 1. Gates

`nix develop .#ci -c scripts/check` → every gate passes.

## 2. Picture-capable terminal (US1)

Use a terminal with sixel (foot, xterm `-ti vt340`, Konsole), or Kitty, Ghostty or WezTerm.

| Row | Action | Expect |
|---|---|---|
| a | `mimir-cli`, scan 9780141036144 | row, then "loading cover…" on the right, then the cover |
| b | scan 9780441013593 | "loading cover…", then the new cover |
| c | scan 123 | `✗` row; the cover from b stays |
| d | scan a book with no cover link | "no cover" |
| e | scan 20 catalog books at ~1/s (SC-001, SC-003) | every row in order; at least 19 covers within 2 s of their row |
| f | narrow the window below 80 columns | cover area gone, rows at full width; widen it and the area returns |
| g | `q` | cover removed; final frame and summary as in spec 003 |

## 3. Where covers don't show (US2, SC-006)

| Row | Action | Expect |
|---|---|---|
| h | a terminal without picture support (e.g. GNU screen) | spec 003 display; no request to the cover host |
| i | `NO_COLOR=1 mimir-cli` in a picture terminal | no covers |
| j | `mimir-cli -covers off` | no covers |
| k | `mimir-cli > out.txt`, args, pipe | unchanged from spec 003, 0 ESC bytes in output files |
| l | `mimir-cli -covers bogus` | usage on stderr, exit 2 |

## 4. Failure cases (SC-004)

| Row | Action | Expect |
|---|---|---|
| m | block the cover host (e.g. no network route), scan books | results as fast as without covers; "no cover" after ≤ 5 s |
| n | under a pseudo-terminal (no picture support): `mimir-cli -covers on` | no covers, no picture sequences, no request to the cover host |

## Results (2026-12-13)

Automated parts, recorded in `tasks.md` (Results):

- §1 gates: all 8 pass on every layer.
- §3 rows h, i, j, k and §4 row n: checked under a pseudo-terminal with a request-counting cover
  host. No picture output and no cover requests in each case.
- §2 rows a and g, partly: under a pseudo-terminal that answers like a sixel, Kitty or WezTerm
  terminal, a real cover is drawn with that protocol 1.2–1.9 s after its row, and the session
  ends with the spec 003 summary.
- Row l: `-covers bogus` exits 2 with usage (`TestMisuse`).

Still open: §2 rows a–g in a real terminal (owner, T012), including SC-001's 20 catalog scans,
and §4 row m with the network blocked.
