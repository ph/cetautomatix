# Contract: `-covers` option and the cover area

Extends spec 003's [`contracts/cli.md`](../../003-scan-cli/contracts/cli.md), which is updated
to list the option.

## Option

| Flag | Default | Values |
|---|---|---|
| `-covers MODE` | `auto` | `auto`: show covers when the terminal supports Kitty, iTerm2 or sixel pictures and `NO_COLOR` is not set. `on`: as `auto`, but also when `NO_COLOR` is set; never forces a protocol the terminal doesn't report. `off`: never. Anything else: misuse, exit 2. |

The option only affects the interactive session drawn in the terminal. Argument mode, piped mode
and the plain session ignore it.

## Help text

Adds one line under Options:

```text
  -covers MODE  book covers in a session: auto, on or off (default auto)
```

## Cover area

| Condition | Area shows |
|---|---|
| no book found yet | nothing (area not drawn) |
| latest book's cover downloading | `loading cover…` |
| latest book's cover downloaded | the cover, fitted in 18×12 cells |
| no link, not https, or any failure | `no cover` |
| terminal under 80×18, or covers not on | nothing; rows use the full width |
