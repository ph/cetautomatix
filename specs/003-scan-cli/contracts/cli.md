# Contract: `mimir-cli` command line

## Usage

```text
mimir-cli [-port N] [-covers MODE] [code ...]
mimir-cli -h
```

| Flag | Default | Rule |
|---|---|---|
| `-port N` | `8080` | mimir's port on 127.0.0.1; integer 1–65535, otherwise misuse |
| `-covers MODE` | `auto` | book covers in the interactive session: `auto`, `on` or `off` (spec 006, [cli-covers.md](../../006-cli-covers/contracts/cli-covers.md)); any other value is misuse |
| `-h`, `-help` | — | prints usage (both modes, how to quit, `-port`) to stdout, exit 0 |

Host is always 127.0.0.1 (spec FR-010).

## Modes

| Arguments | stdin | stdout | Mode |
|---|---|---|---|
| one or more codes | any | any | argument: each code once, in order, then exit |
| none | terminal | terminal | interactive session, Bubble Tea UI |
| none | terminal | not a terminal | interactive session, plain lines |
| none | not a terminal | any | piped: one code per line until EOF or a `q`/`quit` line |

## Output

One line per code on stdout, in input order (row formats in research R7; plain = no colour,
no spinner). Summary line `scanned N · found F · failed X`: stderr in argument and piped modes,
stdout after a session ends.

## Exit status

| Code | When |
|---|---|
| 0 | every argument/piped code resolved to a book; or a session ended by the user (any results) |
| 1 | at least one argument/piped code did not resolve to a book |
| 2 | misuse: unknown flag, bad `-port` |
| 130 | Ctrl+C in argument or piped mode |

## Session keys

| Input | Effect |
|---|---|
| a line + Enter | submit (trimmed; empty ignored; > 32 bytes reported invalid, not sent) |
| `q` / `quit` (any case) + Enter, Ctrl+D | stop input, finish waiting lookups, print summary, exit 0 |
| Ctrl+C | same as quit; a second Ctrl+C cancels waiting lookups and exits at once |
