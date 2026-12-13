# Research: Book Covers in the mimir-cli Session

## R1. Drawing pictures: Bubble Tea v2's image support

- **Decision**: use Bubble Tea v2.3.0's own image support. Images are put in `tea.View.Images` as
  `tea.Image{Image, Key, X, Y, Width, Height}`, with the default `FitContain`, which keeps
  proportions. `Key` is the cover link, so a cover is sent to the terminal once and redrawn only
  when the latest book changes.
- **Rationale**:
  - The library already supports Kitty, iTerm2 and sixel, and works in inline mode (it reads the
    view's text height, so the view must have enough lines).
  - It removes images when the program quits (`clearImages`), which matches the spec's
    "the cover is removed when the session ends".
  - It's already a dependency (spec 003), so no new module is needed (Principle IV).
- **Alternatives**:
  - A separate sixel encoder (`go-sixel`, `rasterm`): a new dependency, and it would fight the
    cell-based renderer.
  - Calling `img2sixel`: an external program the dev shell doesn't provide.

## R2. Finding out what the terminal supports (FR-001, SC-005)

- **Decision**:
  - In **auto** mode, when `NO_COLOR` is unset or empty, `Init` adds `tea.RequestImageSupport`.
    Covers turn on when the `tea.ImageSupportMsg` that comes back has a protocol of Kitty, iTerm2
    or sixel. They stay off for half-blocks, or when no message arrives.
  - In **off** mode, and in auto mode with `NO_COLOR` set, image support is never requested and no
    image is ever put in the view.
- **Rationale**:
  - The request runs in the background (`imageQueryTimeout` is 1 s in the library), so the prompt
    appears and scans are accepted at once (SC-005).
  - Bubble Tea's own choice already prefers Kitty, then iTerm2, then sixel. It handles tmux
    (images only when tmux reports support) and GNU screen (always half-blocks, so covers stay
    off). The spec's multiplexer edge cases follow from that.
  - Without a real protocol the library would draw half-blocks, so the rule above keeps covers out
    of the view in that case (spec Out of Scope).

## R3. `-covers on` forces sixel (FR-008)

- **Decision**: `-covers on` starts the program with `tea.WithImageProtocol(tea.ImageProtocolSixel)`
  and shows covers whatever detection or `NO_COLOR` says.
- **Rationale**: a protocol can only be fixed when the program starts, before any detection answer
  arrives, so "the detected protocol, or sixel when none" can't be done. Terminals using Kitty's
  or iTerm2's protocol are recognised by name, so the override matters mostly for sixel terminals
  that don't answer the query. The spec's edge case and FR-008 were amended to say "sixel".
- **Alternatives**: duplicating the library's detection before the program starts. Rejected: it
  is more code, and it would drift from the library's own choice.

## R4. Downloading a cover safely (FR-003, FR-004)

- **Decision**: a new package `cmd/mimir-cli/internal/cover` with
  `Fetcher.Fetch(ctx, url) (image.Image, error)`:
  - **Client**: an `http.Client` with no cookie jar, the User-Agent `mimir-cli`, and a
    `CheckRedirect` that allows at most 3 redirects, each to `https` only. A link that isn't
    `https` is refused before any request.
  - **Time limit**: 5 s for the whole fetch through `context.WithTimeout`, covering redirects and
    the body.
  - **Size limit**: the body is read through `io.LimitReader(body, 2 MiB + 1)`. More than 2 MiB
    means no cover.
  - **Decoding**: `image.DecodeConfig` runs first, on the buffered bytes. The format must be jpeg,
    png or gif (only those decoders are registered), and the size at most 4096×4096. Only then
    does `image.Decode` run, which takes a GIF's first frame.
  - **Small copy**: the decoded image is scaled down to at most 256×384 pixels with a simple box
    filter written in the package, about 30 lines and no dependency. The cover area is at most
    about 18×12 cells, roughly 180×240 pixels, so a larger copy would waste memory.
  - Failures return sentinel errors (`ErrNoCover`, `ErrTooLarge`, `ErrFormat`, `ErrTimeout`). The
    UI shows "no cover" for all of them.
- **Alternatives**: `golang.org/x/image/draw` for scaling. Rejected as a new dependency for one
  small function.

## R5. The cache (FR-007)

- **Decision**: `cover.Cache` is a mutex-guarded least-recently-used map from link to small copy,
  holding at most 100 entries. Only successful fetches go in. Two scans of the same link at once
  may each fetch it; that's accepted, because only the latest book's cover is ever fetched.
- **Rationale**: 100 covers of at most 256×384 RGBA is under 40 MB at worst, and in practice much
  less.

## R6. Never the wrong cover (FR-002, SC-002)

- **Decision**: the model keeps `latest`, the index of the highest-numbered entry that is done and
  found.
  - When `latest` changes: on a cache hit the cover shows at once. Otherwise the area shows
    "loading cover…" and a fetch command starts, tagged `coverMsg{index, url, img, err}`.
  - A `coverMsg` whose index isn't `latest` is dropped.
  - A failed lookup never changes `latest`, so the current cover stays.
  - Fetches run under the session's context and are cancelled when the session ends.
- **Rationale**: results can finish out of order (spec 003 R5). Tagging by index makes "the cover
  belongs to the latest book" a check on one integer, easy to test with a cover delayed on
  purpose.

## R7. Layout (spec edge cases)

- **Decision**: the cover area is shown when covers are on and the terminal is at least 80×18.
  - The area is 18 columns wide by 12 rows, at column `width-18`, starting on row 1 (under the
    header), with a one-column gap.
  - Result rows are cut to `width-19`.
  - The text content is padded to at least 13 lines (header plus 12), so the view is tall enough
    for the image and the prompt doesn't jump.
  - "loading cover…" and "no cover" are written into the area's middle row as text, which an image
    covers once it arrives.
  - Below 80×18 the area isn't drawn, no image is put in the view, and rows use the full width.
- **Note**: spec 003's "most recent rows that fit" (`height-3` rows) is unchanged. The padding only
  adds blank lines when there are fewer rows than the area is tall.

## R8. Testing

- **`cover`**: an `httptest.NewTLSServer`, with the fetcher's client trusting its certificate.
  Cases:
  - PNG, JPEG and GIF, where a GIF gives its first frame;
  - an `http` link, refused with no request made;
  - a redirect to `http`, and 4 redirects;
  - a body over 2 MiB;
  - a hand-made PNG header claiming 5000×5000;
  - a text body;
  - a server that sleeps past a shortened timeout;
  - the cache: a hit, eviction after 100, and failures not cached.
- **`tui`**: drive `Update` with `tea.ImageSupportMsg`:
  - Kitty → covers on; half-blocks → off;
  - with `NO_COLOR`, `Init` doesn't request support;
  - `View().Images` holds one image keyed by the latest book's link, at the expected X and Y;
  - a delayed `coverMsg` for an older index is ignored;
  - at 79×24 no image is shown;
  - in off mode no fetch command is ever returned;
  - row width with the area shown.
- **`main`**: `-covers bogus` exits 2; `-h` mentions `-covers`.
- **Manual**: a real sixel, Kitty or WezTerm terminal (quickstart). Under a pseudo-terminal there
  is no image support, so covers stay off; with `-covers on` the output holds a sixel sequence
  (`ESC P … q`).
