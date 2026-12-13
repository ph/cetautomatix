---
description: "Tasks for book covers in the mimir-cli session"
---

# Tasks: Book Covers in the mimir-cli Session

**Input**: Design documents from `specs/006-cli-covers/`

**Prerequisites**: plan.md, spec.md (approved 2026-12-13), research.md (R1–R8), data-model.md,
contracts/cli-covers.md, quickstart.md

**Tests**: included. The constitution's quality gates require `go test` coverage of new code, and
research R8 sets the test strategy.

**Organization**: by user story. US1 is seeing the latest book's cover (P1); US2 is that nothing
changes where covers can't or shouldn't show (P2).

## Format: `[ID] [P?] [Story] Description`

- **[P]**: can run in parallel (different files, no dependency on unfinished tasks)
- **[Story]**: US1 or US2, from spec.md
- Paths are from the repository root. Run commands in the dev shell.

## Stack layers (on top of `cli/3-records`, PRs #134–#137)

Each layer is one PR, opened ready for review, and passes every gate on its own.

| Layer | Branch | Tasks |
|---|---|---|
| 0 | `worktree-006-cli-covers` | spec, plan and tasks for 006; the spec 003 contract update |
| 1 | `covers/1-fetch` | T001–T005 |
| 2 | `covers/2-session` | T006–T016, T021 |
| 3 | `covers/3-records` | T017–T020 |

---

## Phase 1: Setup

- [X] T001 Create `cmd/mimir-cli/internal/cover/doc.go` with the package doc: "Package cover
  downloads book covers for mimir-cli's session under strict limits and keeps recent ones in
  memory (spec 006, research R4–R5)." Add no new module: the standard library and Bubble Tea
  (already in `go.mod`) are enough (plan, Principle IV).

---

## Phase 2: Foundational (the `cover` package)

**Purpose**: fetch, check, shrink and cache covers. Both stories rely on its limits (US1 to show
covers, US2 to never download when covers are off, which the model enforces by never calling it).

- [X] T002 Write `cmd/mimir-cli/internal/cover/cover.go` (research R4, data-model "Fetch").
  - **Errors**: `ErrNoCover` (empty link, or not `https`), `ErrTooLarge` (body over 2 MiB, or more
    than 4096×4096 pixels), `ErrFormat` (not JPEG, PNG or GIF, or undecodable), `ErrTimeout`.
    Wrap any other failure as `fmt.Errorf("fetch cover: %w", err)`.
  - **Limits**: `const MaxBytes = 2 << 20`, `const MaxPixels = 4096`, `const MaxRedirects = 3`,
    and `var Timeout = 5 * time.Second`, a variable so tests can shorten it.
  - **Type**: `type Fetcher struct{ Client *http.Client }`. `func NewFetcher() *Fetcher` builds an
    `http.Client` with no `Jar` and a `CheckRedirect` that returns an error when
    `len(via) >= MaxRedirects` or `req.URL.Scheme != "https"`.
  - **`func (f *Fetcher) Fetch(ctx context.Context, link string) (image.Image, error)`**:
    1. Parse the link; if it isn't `https` with a host, return `ErrNoCover` without any request.
    2. Derive `context.WithTimeout(ctx, Timeout)`.
    3. Send a GET with the header `User-Agent: mimir-cli` and no other identifying headers.
       Anything other than 200 counts as `ErrNoCover`.
    4. Read `io.LimitReader(body, MaxBytes+1)`; more than `MaxBytes` bytes gives `ErrTooLarge`.
    5. `image.DecodeConfig` on the bytes: the format must be `jpeg`, `png` or `gif` (import
       those decoders for their side effect only), else `ErrFormat`; width or height over
       `MaxPixels` gives `ErrTooLarge`.
    6. `image.Decode` (a GIF gives its first frame), then `Shrink` (T003).
    7. Map context deadline errors to `ErrTimeout`.
- [X] T003 Add `func Shrink(img image.Image, maxW, maxH int) image.Image` to
  `cmd/mimir-cli/internal/cover/cover.go`. If the image fits, return it unchanged. Otherwise
  return an `*image.RGBA` scaled down by an integer-free box filter that averages the source
  pixels covering each target pixel, keeping proportions. Fetch uses `Shrink(img, 256, 384)`.
- [X] T004 Write `cmd/mimir-cli/internal/cover/cache.go` (research R5): `type Cache struct`, a
  mutex-guarded LRU keyed by link, with `func NewCache(max int) *Cache`, `Get(link)
  (image.Image, bool)` and `Put(link, img)`. Only callers with a success call `Put`. At `max`,
  `Put` evicts the least recently used entry. Use `container/list` plus a map. The session uses
  `NewCache(100)`.
- [X] T005 Write `cmd/mimir-cli/internal/cover/cover_test.go` (research R8). Use
  `httptest.NewTLSServer`, with the fetcher's `Client` set to `srv.Client()` and its
  `CheckRedirect` kept. Build images in code with `image/png`, `image/jpeg` and `image/gif`.
  - **Table tests**:
    - PNG, JPEG and GIF → an image of the expected bounds;
    - a two-frame GIF → the first frame's colour;
    - an image larger than 256×384 → shrunk, proportions kept within 1 pixel.
  - **Failures**:
    - an `http://` link → `ErrNoCover`, and the server saw no request;
    - an empty link → `ErrNoCover`;
    - a redirect to an `http` URL → error, and the http target is never requested;
    - 4 chained redirects → error; 3 → success;
    - 404 → `ErrNoCover`;
    - a `MaxBytes+1` body → `ErrTooLarge`;
    - a hand-made PNG whose IHDR says 5000×5000 → `ErrTooLarge` without decoding pixels;
    - a `text/plain` body → `ErrFormat`;
    - a handler that sleeps past `Timeout` (shortened to 100 ms) → `ErrTimeout`;
    - check that no request carries a `Cookie` header and that User-Agent is `mimir-cli`.
  - **Cache**: hit and miss; after 101 `Put`s the first is evicted; `Get` refreshes recency.
  - **Shrink**: an exact average on a 2×2 → 1×1 case.
  - Run with `-race`.

**Checkpoint**: covers can be fetched safely; nothing uses them yet.

---

## Phase 3: User Story 1 — See the cover of the book just scanned (Priority: P1) 🎯

**Goal**: in a picture-capable terminal the latest found book's cover shows to the right of the
results, "loading cover…" while it downloads, "no cover" when there is none, and never another
book's cover (spec US1, FR-001, FR-002, FR-005, FR-006, FR-007, FR-010).

**Independent Test**: in a terminal with sixel, Kitty or WezTerm, scan two books: each shows
"loading cover…" and then its own cover (quickstart rows a–g).

- [X] T006 [US1] Extend `cmd/mimir-cli/internal/tui/model.go` with options and cover state
  (data-model "Cover state").
  - `type CoverMode int`, with `CoversAuto`, `CoversOn`, `CoversOff`.
  - `type Options struct { Covers CoverMode; NoColor bool; Fetch func(ctx context.Context, link
    string) (image.Image, error); Cache *cover.Cache }`.
  - Change `New(engine, port)` to `New(engine, port, opts Options)` and update its callers
    (`run.go`, tests).
  - Add the fields `covers CoverMode`, `noColor bool`, `enabled bool`, `latest int`,
    `area coverArea` (`areaLoading`, `areaShown`, `areaNone`), `img image.Image`, `url string`,
    plus a `ctx`/`cancel` pair for fetches, created in `New` and cancelled when the model quits.
- [X] T007 [US1] Detection in `cmd/mimir-cli/internal/tui/model.go` (research R2).
  - `Init` adds `tea.RequestImageSupport` when `covers == CoversOn ||
    (covers == CoversAuto && !noColor)`.
  - On `tea.ImageSupportMsg`, set `enabled = msg.Protocol` is one of `tea.ImageProtocolKitty`,
    `tea.ImageProtocolITerm2`, `tea.ImageProtocolSixel` (never half-blocks), and only when the
    mode allowed the request.
  - When `enabled` becomes true and `latest > 0`, start the latest cover (T008).
  - Never call `tea.WithImageProtocol` (research R3).
- [X] T008 [US1] Ordering and fetching in `cmd/mimir-cli/internal/tui/model.go` (research R6,
  data-model "Transitions").
  - After each `updateMsg`, compute the new `latest` (the highest index whose entry is done and
    `Result.Found()`). If it changed and `enabled`, call `m.startCover()`:
    - link empty or not `https` → `areaNone`;
    - `Cache.Get(link)` hit → `areaShown` with that image;
    - otherwise `areaLoading` plus a command that runs `Fetch(m.ctx, link)` and returns
      `coverMsg{index, link, img, err}`.
  - On `coverMsg`: if `msg.index != m.latest`, drop it.
    - On success, `Cache.Put`, set `img`, `areaShown`.
    - On error, `areaNone`.
  - A failed lookup never changes `latest`.
  - Quitting (every `tea.Quit` path) calls `m.cancel()` so downloads in flight stop.
- [X] T009 [US1] Layout in `cmd/mimir-cli/internal/tui/model.go` (research R7,
  contracts/cli-covers.md "Cover area").
  - `func (m Model) areaVisible() bool { return m.enabled && m.latest > 0 && m.width >= 80 &&
    m.height >= 18 }`.
  - When visible:
    - rows are cut to `m.width-19`;
    - the content has at least 13 lines (pad with empty lines before the input line);
    - each of lines 1–12 is padded to `m.width-19`, then a space, then the area column (18
      cells);
    - line 6's area column holds "loading cover…" or "no cover", centred, when `area` isn't
      `areaShown`.
  - `View()` sets `v.Images = []tea.Image{{Image: m.img, Key: m.url, X: m.width - 18, Y: 1,
    Width: 18, Height: 12}}` only when visible and `area == areaShown`; otherwise no images.
- [X] T010 [US1] Extend `cmd/mimir-cli/internal/tui/model_test.go`. Use a fake `Fetch` that
  returns per-link images or errors and can block until released. Options: `CoversAuto`,
  `NoColor: false`, `NewCache(100)`. Window 100×30.
  - `Init` asks for image support: add an unexported `m.wantsImages() bool` used by `Init`, and
    test it directly.
  - `ImageSupportMsg{Protocol: Kitty}` → enabled; a found book → `render()` shows
    "loading cover…" and a fetch command is returned. Deliver `coverMsg` → `View().Images` has
    one image with `Key` = link, `X` = 82, `Y` = 1, 18×12.
  - **Ordering**: books A then B found while A's fetch is blocked. B becomes `latest`; release A's
    `coverMsg` → ignored, and the area still shows "loading cover…" for B; deliver B → shown.
  - A failed lookup after B leaves B's image.
  - A book with `cover_url` "" → "no cover", no fetch command.
  - A fetch error → "no cover".
  - A second scan of A after A was shown → cache hit, no fetch command, shown at once.
  - Rows are no wider than 81 runes (100-19) while the area is visible.
  - Quitting cancels the fetch context (the blocked fake sees `ctx.Done()`).
- [X] T011 [US1] Wire covers into the UI session in `cmd/mimir-cli/run.go` `runSession`: build
  `cover.NewFetcher()` and `cover.NewCache(100)`, and pass `tui.Options{Covers: mode, NoColor:
  noColor, Fetch: f.Fetch, Cache: c}` (mode and noColor come from T013). The plain session is
  untouched.
- [X] T012 [US1] Owner check in a real picture-capable terminal (quickstart §2, rows a–g):
  covers appear, then change, keep after a failed lookup, show "no cover", and are hidden when the
  terminal is narrow and removed on quit. SC-001 is 20 catalog scans with at least 19 covers
  within 2 s. Record the results in tasks.md.

**Checkpoint**: US1 is done in a real terminal.

---

## Phase 4: User Story 2 — Nothing changes where covers can't or shouldn't show (Priority: P2)

**Goal**: no covers, no downloads and no picture sequences when the terminal reports no real
protocol, when `NO_COLOR` is set in auto mode, with `-covers off`, or outside the terminal session
(spec US2, FR-001, FR-008, FR-009).

**Independent Test**: under a pseudo-terminal (no picture support) with `-covers on`, with
`NO_COLOR=1`, and with redirected output: output as in spec 003, and the cover host receives no
request (quickstart rows h–n).

- [X] T013 [US2] Add the flag to `cmd/mimir-cli/run.go` (contracts/cli-covers.md).
  - `-covers` (string, default `auto`). `auto`, `on` and `off` map to `tui.CoversAuto`, `On` and
    `Off`. Anything else prints `mimir-cli: -covers must be auto, on or off` plus usage to stderr
    and returns `exitUsage` (2).
  - `noColor := os.Getenv("NO_COLOR") != ""`.
  - Add the help line `  -covers MODE  book covers in a session: auto, on or off (default auto)`
    under Options, and put `[-covers MODE]` in the usage line.
- [X] T014 [US2] Extend `cmd/mimir-cli/internal/tui/model_test.go` (use `wantsImages()` from T010):
  - `CoversOff` → `Init` doesn't request image support, `ImageSupportMsg{Kitty}` doesn't enable
    covers, and a found book returns no fetch command and no image;
  - `CoversAuto` with `NoColor` → the same;
  - `CoversOn` with `NoColor` → requests support, and is enabled by `ImageSupportMsg{Sixel}`;
  - `ImageSupportMsg{HalfBlocks}` in any mode → not enabled;
  - at 79×30 and at 100×17, an enabled model with a shown cover has no images and full-width rows;
    at 80×18 the area appears.
- [X] T015 [US2] Extend `cmd/mimir-cli/run_test.go`: `-covers bogus` → exit 2 with the message;
  `-h` contains `-covers MODE` and `auto, on or off`; arguments, piped mode and the plain session
  produce the same output as before (the existing tests pass unchanged), and stdout holds no ESC
  bytes.
- [X] T016 [US2] Pseudo-terminal check (quickstart rows h, i, k, n). Start a fake mimir from
  `cmd/mimir-cli/internal/mimirtest` whose book's `cover_url` points at a local TCP listener that
  counts connections (any connection counts as a cover request, TLS or not). Drive the built binary
  through Python `pty` at 100×30 in three runs: `-covers on` (the pty reports no picture support),
  `NO_COLOR=1` with the default mode, and output redirected to a file. Each run scans the book and
  quits with `q`. Pass when the listener saw 0 connections and the output holds none of `ESC P`
  followed by `q`, `ESC _G` or `ESC ]1337`. Record the results in tasks.md.

**Checkpoint**: US2 is done; spec 003 behaviour is intact.

---

## Phase 5: Polish and records

- [X] T017 Run `nix develop .#ci -c scripts/check` on each layer before pushing; CI passes on every
  PR.
- [X] T018 [P] Run `govulncheck ./...`: the code is affected by 0 vulnerabilities, and `go.mod` is
  unchanged by this feature (`git diff cli/3-records -- go.mod go.sum` is empty).
- [X] T019 Conformance (constitution III): a table in the layer-3 PR covering US1 scenarios 1–5,
  US2 1–4, the edge cases, FR-001–FR-010 and SC-001–SC-006, each with evidence (test name,
  quickstart row, owner check).
- [X] T020 Record the results in `specs/006-cli-covers/tasks.md` and `quickstart.md` on
  `covers/3-records`.
- [X] T021 [P] Update `CLAUDE.md`'s mimir-cli bullet: "covers of the latest book in a session on
  terminals with Kitty, iTerm2 or sixel pictures (`-covers auto|on|off`)".

---

## Dependencies & Execution Order

- **Setup → Foundational**: T001 → T002 → T003; T004 is parallel with T002/T003; T005 after
  T002–T004.
- **US1** needs Foundational: T006 → T007 → T008 → T009 → T010; T011 needs T013's flag values
  (or defaults to `CoversAuto` until T013 lands in the same layer); T012 last.
- **US2**: T013 (run.go) and T014 (tests) can follow T006; T015 after T013; T016 after T011 and
  T013.
- **Polish**: T017 on every layer; T018 and T021 are parallel; T019 and T020 last.

## Parallel Examples

```text
Foundational: T002–T003 (cover.go) ‖ T004 (cache.go)
US1/US2:      T006–T010 (tui)      ‖ T013 (run.go flag)
Polish:       T018                  ‖ T021
```

## Implementation Strategy

- **Layer 1**: the `cover` package alone, small and fully tested.
- **Layer 2**: US1 and US2 together, since the flag, the detection and the "never download when
  off" rule live in the same model and are tested together. It passes the gates on its own and
  keeps spec 003 behaviour intact.
- **Layer 3**: real-terminal results from the owner's check, and the conformance table.
- **MVP**: layers 1 and 2 with `-covers auto`; the owner check (T012) confirms SC-001.

---

## Results (2026-12-13)

- **T001–T005** (`covers/1-fetch`): the `cover` package, 93.8% coverage. The layer passes all 8
  gates on its own (checked in a temporary worktree). Deviation: `Cache.Len()` was added for the
  tests. `Shrink` copies into RGBA once and averages raw pixels (first version called `At` per
  pixel and took 1 s for 1000×1500 under `-race`).
- **T006–T011, T013–T015, T021** (`covers/2-session`): `tui` coverage 94.4%, `main` 74.1%. All 8
  gates pass; `go.mod` and `go.sum` are unchanged from `cli/3-records` (no new module).
  Deviations:
  - The screen is laid out for covers (rows cut to `width-19`, 13 lines kept) as soon as
    detection turns covers on, not only once a book is found, so the prompt doesn't jump
    (spec edge case "Layout").
  - The model owns its download context (`New` creates it, every quit path cancels it) instead
    of taking one in `Options`.
  - The final frame is drawn without the cover area (`done` flag), matching spec 003's final
    frame.
- **T016** pseudo-terminal check, built binary at 100×30 against a fake mimir. The script answers
  Bubble Tea's terminal queries like the terminal under test.

  | Case | Picture sequences | Cover requests | Result |
  |---|---|---|---|
  | terminal never answers, no terminal name | 0 | 0 | as spec 003 |
  | `NO_COLOR=1`, sixel terminal | 0 | 0 | as spec 003 |
  | `-covers off`, sixel terminal | 0 | 0 | as spec 003 |
  | output redirected to a file | 0 (0 ESC bytes) | 0 | plain session |
  | sixel terminal, real Open Library cover | 1 sixel image | 1 | cover drawn |
  | Kitty (`TERM=xterm-kitty`, answers the Kitty query), real cover | Kitty image | 1 | cover drawn |
  | never answers, `TERM_PROGRAM=WezTerm` | 1 iTerm2 image | 1 | recognised by name |
  | sixel terminal, cover host with an untrusted certificate | 0 | 1 | "no cover" |

  Every run exited 0 and printed `scanned 1 · found 1 · failed 0`. Note: Bubble Tea also
  recognises iTerm2, WezTerm and mintty by `TERM_PROGRAM`/`LC_TERMINAL` without an answer; that
  is the terminal naming itself, so covers show there (the first harness run inherited this
  session's `TERM_PROGRAM=WezTerm` and did exactly that).
- **A cover host that accepts and never answers** (same harness, sixel terminal): the book's row
  appeared 19 ms after the scan; quitting 1 s later exited at once (0.00 s, download abandoned);
  waiting 6.5 s showed "no cover" (the 5 s limit), and quitting then took 0.01 s. Exit 0 and the
  spec 003 summary each time (FR-006, SC-004).
- **Timing** (same harness, real uncached Open Library cover that redirects to archive.org): the
  cover was drawn 1.2–1.9 s after its row over 5 runs. SC-001 itself (20 catalog books, Google
  covers) is the owner's check, T012.
- **T017**: all 8 gates pass on each layer locally, and CI passed on #161–#164.
- **T018**: govulncheck: 0 vulnerabilities reached (the two known `golang.org/x/text` advisories
  are in a module trunk already requires, not reached). `git diff cli/3-records -- go.mod go.sum`
  is empty.
- **T012** (owner check in a real picture-capable terminal): the owner reported on 2026-12-13
  that covers work in their terminal. The report was a single "it works": rows a–g and the
  20-scan count for SC-001 were not reported one by one.
