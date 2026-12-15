______________________________________________________________________

## name: "go" description: "Go 1.27 idioms, errors, concurrency, tests and pitfalls that tools miss. Use when writing, editing or reviewing Go."

# Go

Go 1.27 defaults for this repository. `AGENTS.md` owns file layout, file names, blank lines, line length and doc
comments; where it differs from this skill, `AGENTS.md` wins. `gofumpt` wins over any formatting rule here.

## Tooling

Done means every item passes:

1. `golangci-lint fmt --diff` and `golangci-lint run` are clean.
1. `go test -race -shuffle=on ./...` passes. The race detector only finds races the tests execute.
1. `go fix -diff ./...` prints nothing.
1. `go tool govulncheck ./...` passes.

Pin tools with the `tool` directive in `go.mod` (`go get -tool`), never a `tools.go` file.

## Modern forms

`go fix` applies most of these. Write them directly.

- `any`; `for i := range n`; the `min`, `max` and `clear` built-ins; `slices` and `maps` for contains, sort, index and
  keys.
- `strings.Cut`, `strings.CutPrefix`, `strings.CutLast`.
- `new(expr)` for a pointer to a value: `Timeout: new(30 * time.Second)`.
- `errors.AsType[*PathError](err)`.
- `wg.Go(func() { ... })`.
- `omitzero` on struct and `time.Time` fields.
- `uuid.New()` and `httptest.NewTestServer(t, handler)`.
- `t.Context()`, `t.Cleanup`, `t.TempDir()`, `t.Chdir`, `for b.Loop()` and `testing/synctest`.

## Naming

- Packages are one lowercase word named for what they provide. `util`, `common`, `base`, `types`, `pkg/` and `models/`
  name nothing.
- The package name is part of the call site: `billing.Invoice`, never `billing.BillingInvoice`.
- Getters drop `Get`: `Owner()`, `SetOwner(o)`.
- Sentinels are `ErrNotFound`, error types are `NotFoundError`.
- An enum is a named `iota` type whose zero value means unknown: `StatusUnknown Status = iota`.
- Tests are `TestFunction_Behavior` or `TestType_Method`.
- A name shadows nothing: not a package (`url := url.Parse(...)`), not a built-in, not an outer `err` still being
  checked.

## Statements

- Return early; the happy path stays at the left margin, with no `else` after `return`.
- Extract a multi-line condition into named locals.
- Use a tagless `switch` for three or more `else if` branches.
- Use named results only to document two results of one type, or for a `defer` that sets the error.
- More than four parameters, or several easy-to-swap parameters of one type, become an options struct. Functional
  options belong to public constructors with many optional settings.

## Errors

- Wrap with context and `%w`: `fmt.Errorf("load invoice %d: %w", id, err)`. Lowercase, no trailing punctuation, no
  "failed to".
- Wrap with `%v` at a boundary that hides its storage.
- Compare with `errors.Is` and `errors.AsType`.
- Return the error or log it, once.
- Export a sentinel or an error type only when a caller branches on it; from then on it is API.
- `panic` marks programmer errors and impossible states. Input errors return `error`.

## Concurrency

- Every goroutine has an owner that waits for it: `sync.WaitGroup.Go` or `errgroup.Group`, with `SetLimit` bounding the
  fan-out.
- `ctx context.Context` is the first parameter, is never stored in a struct, and every blocking loop honours it.
- The sender closes a channel. A channel is unbuffered or holds one item unless a measurement says otherwise.
- A mutex sits next to the fields it guards, unexported and never embedded. `atomic.Int64` replaces atomic functions on
  plain integers.

## Idioms

- The zero value is useful, as `var buf bytes.Buffer` is.
- Accept interfaces, return concrete types; the consumer's package declares the interface with only the methods it
  calls.
- One receiver kind per type: pointer for all methods once one needs it.
- A `nil` slice means none; an empty slice appears only where JSON must show `[]`.
- Clone slices and maps (`slices.Clone`, `maps.Clone`) at an API boundary when either side may mutate them.
- Times are `time.Duration` and `time.Time`.
- Dependencies are passed explicitly: no `init()`, no mutable package state.
- Logging is `log/slog` with a constant message and key-value pairs, and the logger is a dependency.
- Table-driven tests use `t.Run` with a `name` field; failures read `Parse(%q) = %v, want %v`; structs compare with
  `cmp.Diff`. Every parser of untrusted input has a `FuzzX`.
- A library keeps its exported surface small, versions breaking changes as `/v2`, marks a replaced function
  `Deprecated:` with `//go:fix inline` when it forwards, and leaves `os.Exit`, `log.Fatal` and `flag.Parse` to `main`.

## Pitfalls tools miss

- **Typed nil error:** a nil `*MyError` returned as `error` is non-nil. Return a literal `nil` on success.
- **Shared backing array:** `b := a[:2]; b = append(b, x)` overwrites `a[2]`. Use `slices.Clone` or `a[:2:2]` before
  appending to a slice you do not own.
- **Range copy:** `for _, item := range items { item.Done = true }` changes a copy. Write `items[i].Done = true`.
- **Defer in a loop:** it holds every resource until the function returns. Move the body into a function.
- **HTTP without a deadline:** `http.DefaultClient` and `&http.Client{}` wait forever. Set `Timeout` or give each
  request a context with a deadline.
- **Unread body:** read a response body to the end (`io.Copy(io.Discard, resp.Body)`) before closing, so the connection
  is reused.
- **Orphaned sender:** a goroutine sending on an unbuffered channel leaks once the receiver times out. Buffer it with
  one slot.
- **`time.Time` with `==`:** it compares location and monotonic reading. Use `t.Equal(u)`.
- **`os.Exit` and `log.Fatal`:** they skip deferred calls. Return errors to `main` and exit once.
- **Map order:** iteration is random. Use `slices.Sorted(maps.Keys(m))` when output must be stable.
- **Silent JSON fields:** unexported fields and wrong tags are skipped without error. Test the encoded output.
