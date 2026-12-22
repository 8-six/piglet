---
name: Go Style
description: >-
  Go style rules for files, layout, naming, comments, blank lines, tests and formatter limits. Use whenever you write, edit or review Go code, including `.go` files, `go.mod` and `.golangci.yml`.
---

# Go Style

## Status and terminology

The words **MUST**, **MUST NOT**, **SHOULD**, **SHOULD NOT**, and **MAY** show the strength of a rule:

- **MUST / MUST NOT**: the rule is required. An exception needs a written reason in the skill itself.
- **SHOULD / SHOULD NOT**: the rule is the default. A deviation needs a concrete reason in review.
- **MAY**: the rule is optional. Use your judgment.

The project's `.golangci.yml` is the authority for lint limits. This skill covers the rules that tools do not check.

## Files

- Every file MUST cover one topic. A file that gains a second topic MUST be split.
- File names MUST use `snake_case` families: `<topic>.go`, `<topic>_<aspect>.go` and `<topic>_bench_test.go`. The topic MUST be a domain noun, such as `session.go` or `quota_refill.go`. Names such as `util.go`, `common.go` and `helpers.go` name no topic.
- Every `x.go` MUST have an `x_test.go` beside it that covers its behavior.
- The endings `_<os>` and `_<arch>` MUST appear only on platform files. Go reads them as build constraints, so `render_windows.go` compiles only on Windows. `go tool dist list` prints every reserved word.
- A file SHOULD stay within 400 lines. Split a longer file by topic, not by declaration kind.
- Declarations that clients use together MUST stay in the same file. Helpers that serve one caller MUST stay next to that caller, not in a file shared by unrelated code.

## File layout

A file MUST read top-down from its main thing to its details. The default order is:

1. Package clause.
1. Imports, sorted inside each group.
1. Constants and package-level variables that the file uses throughout.
1. The main type with its doc comment, its constructor and its methods.
1. Other types and their functions.
1. Unexported helpers below their first caller.

- Constants, variables and helper types that only part of the file uses MUST sit immediately above their first use.
- Related declarations MUST sit together: a type's constructor and its methods, `Parse` and `MustParse`, and other variants of one operation.
- A struct SHOULD declare exported fields before unexported fields, with related fields next to each other.
- Methods MUST follow a logical order, such as call order or lifecycle order, with higher-level operations first. Alphabetical order and visibility order MUST NOT decide the layout.
- A type's methods that implement an interface MUST appear in the same order as the methods of the interface.
- A helper type used by one function MUST sit next to that function. A type used across the package MAY sit near the top of its file.

## Naming

- Exported identifiers MUST use `MixedCaps` and unexported identifiers MUST use `camelCase`. This includes constants.
- Initialisms MUST keep one case in every identifier: `ID`, `JSON` and `userID`.
- Related constants SHOULD share a prefix in one `const ( ... )` group.
- A package name MUST be one lowercase word.
- A receiver MUST use one or two letters, the same letters in every method of the type.
- Test functions MUST use the name `TestType_Behavior`, such as `TestBuilder_RebuildsAnOlderReplacement`.
- Table tests SHOULD be used when cases share the same code.

## Comments

- A comment MUST carry what the code cannot show: a constraint, a workaround, the reason for a choice, or a bug link, such as `// TODO(#123): ...`. Good names carry the rest.
- Every exported identifier MUST have a doc comment in full sentences. The comment MUST state what the signature does not: units, concurrency safety, ownership, side effects and returned errors. The comment SHOULD also say why the behavior is what it is.
- Doc comment paragraphs MUST be separated by a blank `//` line, and references to identifiers MUST use `[Name]` links.
- Comment lines MUST wrap at 120 columns with a tab width of 4. Fill each line and break between words.
- A trailing comment that makes its line pass 120 columns MUST move above the line it comments.
- Code samples, URLs and directives such as `//go:build` and `//nolint` MUST stay as written.
- Blank lines MUST group content in Go files and config files.

## Blank lines

`gofumpt` removes blank lines after `{`, before `}`, in runs of two, and before an `if err != nil` that follows an assignment. Reviewers check the remaining blank lines in function bodies, function literals and blocks:

- A blank line MUST come before `if`, `switch`, `select`, `for`, `go`, `defer` and `return`, unless the statement is the first statement of its block.
- A blank line MUST come after the `}` of a multi-line block when another statement follows.
- A blank line MUST come between a group of declarations (`:=`, `var`, `const`) and the logic after it.
- Top-level declarations MUST be separated by one blank line.
- The `if err != nil` check MUST stay attached to the call it checks. The `defer` that releases a resource MUST stay attached to that check.
- `else`, `else if` and `case` continue their statement, so they MUST follow the `}` directly.

## Formatting and limits

- Code MUST be formatted with `gofumpt`, `gofmt` and `goimports`. Imports MUST be grouped by `gci` into standard library, third-party and local module sections.
- Source lines MUST stay within 120 columns, with a tab width of 4.
- Functions SHOULD stay within 60 lines and 40 statements, with cyclomatic complexity at most 12 (`cyclop`), cognitive complexity at most 15 (`gocognit`) and nesting at most 4 (`nestif`). The project's `.golangci.yml` overrides these limits.
- `go.mod` and `go.sum` MUST change only through `go` commands.

## Example

This file follows the rules above: imports sorted, declarations ordered top-down, related methods next to each other, helpers last, and blank lines grouping the logic.

```go
package session

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"slices"
	"strings"
)

// ErrClosed reports an operation on a closed store.
var ErrClosed = errors.New("store is closed")

// Store keeps the open sessions of one account. It implements [io.Closer].
type Store struct {
	// Path is the file that persists the sessions.
	Path string

	// ReadOnly rejects every change to the sessions.
	ReadOnly bool

	closed bool
	ids    []string
}

// Open reads the store at path. It returns an error when the file cannot be read.
func Open(path string) (*Store, error) {
	ids, err := readIDs(path)
	if err != nil {
		return nil, err
	}

	return &Store{Path: path, ids: ids}, nil
}

// Find returns the ids of the sessions that match query, or every id when query is empty.
func (s *Store) Find(ctx context.Context, query string) ([]string, error) {
	if s.closed {
		return nil, ErrClosed
	}

	if err := ctx.Err(); err != nil {
		return nil, fmt.Errorf("find sessions: %w", err)
	}

	if query == "" {
		return slices.Clone(s.ids), nil
	}

	matched := make([]string, 0, len(s.ids))
	for _, id := range s.ids {
		if strings.Contains(id, query) {
			matched = append(matched, id)
		}
	}

	return matched, nil
}

// Add records one session id. It returns [ErrClosed] when the store is closed.
func (s *Store) Add(id string) error {
	return s.AddAll(id)
}

// AddAll records each session id in ids. A read-only store rejects the call.
func (s *Store) AddAll(ids ...string) error {
	if s.closed {
		return ErrClosed
	}

	if s.ReadOnly {
		return fmt.Errorf("add sessions: %w", os.ErrPermission)
	}

	for _, id := range ids {
		if id == "" {
			return errors.New("session id is empty")
		}
	}

	s.ids = append(s.ids, ids...)

	return nil
}

// Close releases the store. A second call returns [ErrClosed].
func (s *Store) Close() error {
	if s.closed {
		return ErrClosed
	}

	s.closed = true

	return nil
}

// readIDs reads the session ids from path, one id per line.
func readIDs(path string) ([]string, error) {
	file, err := os.Open(path)
	if err != nil {
		return nil, fmt.Errorf("open sessions: %w", err)
	}
	defer file.Close()

	data, err := io.ReadAll(file)
	if err != nil {
		return nil, fmt.Errorf("read sessions: %w", err)
	}

	var ids []string
	for _, line := range strings.Split(string(data), "\n") {
		if id := strings.TrimSpace(line); id != "" {
			ids = append(ids, id)
		}
	}

	return ids, nil
}
```

## Checklist

- Each file still has one topic, a domain-noun name and at most 400 lines, and every `x.go` has an `x_test.go` beside it.
- Each file reads top-down: package, imports, declarations of the main type, then helpers below their first caller.
- Related declarations sit together, and each helper sits next to its caller.
- Methods follow a logical order, not alphabetical or visibility order, and interface methods follow the interface order.
- Each exported identifier has a full-sentence doc comment with `[Name]` links.
- Each comment line stays within 120 columns.
- Each `if`, `for`, `switch`, `go`, `defer` and `return` has a blank line before it unless it opens the block.
- Each multi-line block has a blank line after its `}` when another statement follows.
- Each `if err != nil` and each resource `defer` stays attached to its call.
- `golangci-lint fmt --diff` and `golangci-lint run` print no issues, and `go test -race -shuffle=on ./...` passes.
