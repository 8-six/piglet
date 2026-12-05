# pig-crush

PiG Piglet in the layout of Charm's Crush. `PLAN.md` holds the rewrite plan and its decisions.

## Layout

- `frontend/`: only what an extension cannot do (layout, painting, mouse, editor keys), in packages by screen area.
- `extensions/<name>/`: everything else, one Go module each, 1-3 files.
- `tests/`: end-to-end `node --test` files that drive the built binary in tmux.

## Check

`just check` runs gofmt, mdformat, go vet, `go test -race` in every module, and `pig piglet validate`. Run it before
calling any work done. `just test-e2e` builds the binary and runs the e2e tests.

## Rules

- **Linux only.** No `_darwin`, `_windows` or `_other` files, no build tags for other systems.
- **Crush is a reference, not a source.** Read it for behaviour, sizes and glyphs; copy no code (FSL-1.1-MIT).
- **Mismatches.** Every difference from Crush you fix goes as one line in `docs/inconsistencies.md`.
- **Colours.** Only theme tokens through `frontend/style`; no literal colours elsewhere.
- **Comments.** Only for what the code cannot say: a unit, an invariant, who holds a lock, why. Exported identifiers get
  a one-line doc comment. Never restate the code.
- **Tests.** Test behaviour, not the implementation. Pure logic gets Go tests next to it; screens get e2e tests.
- **Markdown.** `just fmt` (mdformat + gfm, wrap 120). No tables in plans.

## Go

Load the `go-style` skill before writing Go, if it is available.

### Breathing code

Separate each logical step with a blank line: before a `return`, `if`, `switch`, `for` or `defer` that follows other
statements, and after a block closes. Keep a value and the check of that value together. A block of one or two
statements stays as it is.

```go
data, err := os.ReadFile(path)
if err != nil {
	return nil, err
}

cfg, err := parse(data)
if err != nil {
	return nil, fmt.Errorf("parse %s: %w", path, err)
}

cfg.fix()

return cfg, nil
```

### Return early, keep the happy path left

```go
// Avoid
func width(s *Sidebar) int {
	if s != nil {
		if s.visible {
			return s.width
		}
	}
	return 0
}

// Prefer
func width(s *Sidebar) int {
	if s == nil || !s.visible {
		return 0
	}

	return s.width
}
```

### Wrap errors with what was being done; never panic on input

```go
// Avoid
if err := json.Unmarshal(b, &st); err != nil {
	panic(err)
}

// Prefer
if err := json.Unmarshal(b, &st); err != nil {
	return State{}, fmt.Errorf("decode live state %s: %w", path, err)
}
```

### Be lazy: compute on demand, cache per input

Render only what is visible, and cache by the input that changes the output (width, theme, content).

```go
type card struct {
	body   string
	width  int
	render string
}

func (c *card) view(width int) string {
	if c.render != "" && c.width == width {
		return c.render
	}

	c.width = width
	c.render = wrap(c.body, width)

	return c.render
}
```

### Small types, zero values that work

```go
// Prefer a zero value that is ready to use over a constructor that only fills defaults.
type list struct {
	items  []item
	offset int
	follow bool
}

func (l *list) add(it item) {
	l.items = append(l.items, it)

	if l.follow {
		l.offset = l.maxOffset()
	}
}
```

### Accept interfaces where you need them, return concrete types

```go
// Avoid declaring an interface next to its only implementation.
type Renderer interface{ Render(width int) string }

// Prefer declaring the small interface where it is consumed.
func paint(rows []interface{ View(width int) string }, width int) []string
```

### Guard shared state in one place

```go
type session struct {
	mu    sync.Mutex // guards frame and hover
	frame frame
	hover point
}

func (s *session) setHover(p point) bool {
	s.mu.Lock()
	defer s.mu.Unlock()

	if s.hover == p {
		return false
	}

	s.hover = p

	return true
}
```

### Table-driven tests on behaviour

```go
func TestTruncateBody(t *testing.T) {
	tests := []struct {
		name  string
		lines int
		want  string
	}{
		{name: "fits", lines: 11, want: ""},
		{name: "hidden", lines: 15, want: "… (5 lines hidden)"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := hint(body(tt.lines))
			if !strings.HasPrefix(got, tt.want) {
				t.Errorf("hint = %q, want prefix %q", got, tt.want)
			}
		})
	}
}
```

### Linter notes

- `exhaustive`: a `default` case does not satisfy it. List every enum value, or let `default` cover the rest with
  `//nolint:exhaustive // why`.
- `err113`: declare a static error and wrap it with `%w`; never `fmt.Errorf("text")` with no wrapped error.

### Standard library first

Use `strings`, `slices`, `maps`, `cmp`, `min`/`max` before writing a helper. No helper that duplicates another.

## YAML (piglet.yaml, workflows)

- A blank line between top-level keys, between jobs, and between list items that are maps (extensions, steps).
- Folded `>` for long prose, literal `|` for multi-line scripts. No long one-line strings.
- Flow style for short scalar lists (`targets: [linux/amd64]`); block style for lists of maps.
- Comments only for a why, such as the version a pin stands for. No header essays.
- Actions by version tag (`actions/checkout@v4`).

```yaml
name: pig-crush
description: >
  PiG in the layout of Charm's Crush: chat and sidebar,
  Crush tool cards, questions, to-do list and context screens.

build:
  targets: [linux/amd64]

extensions:
  - name: crush
    origins: [local:extensions/crush]
    tools: []

  - name: crush-ask
    origins: [local:extensions/crush-ask]
    tools: [question_ask]
```

## Justfile

- `set default-list` instead of a `default` recipe.
- Recipes a-z inside each group, at most 3 groups; recipes without a group stay on top.
- Global variables only for values several recipes share; a command used by one recipe stays in it.
- Descriptive names everywhere, also in shell loops (`for module in ...`, never `for m in ...`).
