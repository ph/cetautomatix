# Data Model: mimir-cli

Nothing is stored; these are the in-memory types.

## Result (`scan.Result`)

| Field | Type | Rule |
|---|---|---|
| `Code` | string | the input after trimming, as sent (or not sent, if over 32 bytes) |
| `Book` | `*client.Book` | set on success; the generated type from `services/mimir/client` |
| `Failure` | `*Failure` | set on failure; exactly one of `Book` / `Failure` is set |

`Failure{Reason, Status}`: `Reason` is one of `invalid`, `not_book`, `not_found`,
`unavailable`, `service_error`, `unreachable`, `timeout`, `cancelled`, `unexpected`
(research R3). `Status` is the HTTP status when there was one (shown for `unexpected`).
`Failure.Message(port)` gives the plain-language text of R3.

## Entry (`session.Entry`)

| Field | Type | Rule |
|---|---|---|
| `Index` | int | 1-based, in submission order |
| `Code` | string | as submitted |
| `Done` | bool | false while waiting |
| `Result` | `scan.Result` | valid when `Done` |

## Session counts (`session.Counts`)

`Scanned` = entries submitted (non-empty lines, over-length inputs included); `Found` = done with
a book; `Failed` = done with a failure (cancelled included). `Scanned − Found − Failed` = waiting.

## Session states (UI and plain session)

```text
accepting ──q/quit/Ctrl+D/Ctrl+C──▶ draining ──no entries waiting──▶ done (summary, exit 0)
                                       │
                                       └──second Ctrl+C──▶ cancel all waiting ─▶ done
```

Empty lines are ignored in every state; input is ignored once draining.
