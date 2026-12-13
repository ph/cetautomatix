# Data Model: Book Covers in the mimir-cli Session

Nothing is stored on disk; these are in-memory types.

## Cover mode (`run.go`)

`auto` (default) | `on` | `off`, from `-covers`. Any other value is misuse (exit 2).

## Cover state (`tui.Model`)

| Field | Type | Rule |
|---|---|---|
| `mode` | cover mode | from the flag |
| `noColor` | bool | `NO_COLOR` set and not empty |
| `enabled` | bool | (`on`, or `auto` && !noColor) && ImageSupportMsg protocol ∈ {Kitty, iTerm2, Sixel} |
| `latest` | int | index of the highest-numbered entry that is done and found; 0 when none |
| `area` | `loading` \| `shown` \| `none` | what the cover area shows for `latest` |
| `img` | `image.Image` | the small copy for `latest` when `area == shown` |
| `url` | string | `latest`'s cover link; the image's `Key` |

The area is visible iff `enabled && latest > 0 && width >= 80 && height >= 18`.

## Transitions

```text
latest changes ──cover link empty or not https──▶ none
               ──link in cache──────────────────▶ shown
               ──otherwise──▶ loading ──coverMsg{index == latest, img}──▶ shown
                                      ──coverMsg{index == latest, err}──▶ none
coverMsg{index != latest} ──▶ dropped
failed lookup ──▶ no change
```

## Fetch (`cover.Fetcher`)

Input: link. Output: a small copy (≤ 256×384 px) or an error. Limits: https only, ≤ 3 redirects
(https), 5 s total, ≤ 2 MiB, JPEG/PNG/GIF, ≤ 4096×4096 before decoding.

## Cache (`cover.Cache`)

Link → small copy, least recently used, at most 100 entries; successes only.
