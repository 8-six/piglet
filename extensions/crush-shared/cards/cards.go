// Package cards draws the bodies of the Crush tool cards an extension owns: the frontend draws a card's header and
// frame, and an extension gives each of its tools a [Body] through [Renderer].
package cards

import (
	"strings"

	"github.com/MichaelKinsy/PiG/extensions/sdk"

	"github.com/8-six/pig-crush/extensions/crush-shared/rowtext"
)

// Result is what a tool returned, flattened for drawing.
type Result struct {
	Text    string
	Images  int
	Details any
	IsError bool
}

// Body draws the rows under a tool card's header. The frontend frames them and cuts them to ten rows until the card is
// expanded, so a body is always complete.
type Body func(p rowtext.Paint, args map[string]any, r Result) []string

// Renderer gives the tools in bodies a result renderer and leaves every other tool to next. A failed call shows its
// text in the error colour; a partial result shows nothing until the call ends.
func Renderer(bodies map[string]Body) sdk.ToolRendererResolver {
	return func(name string, next func() *sdk.ToolRenderers) *sdk.ToolRenderers {
		body, ok := bodies[name]
		if !ok {
			return next()
		}

		return &sdk.ToolRenderers{
			Shell: sdk.ToolRenderShellSelf,
			Result: func(
				ctx sdk.Context, result sdk.ToolRenderResult, opts sdk.ToolRenderResultOptions,
				render sdk.ToolRenderContext, _ int,
			) ([]string, error) {
				if opts.IsPartial {
					return nil, nil
				}

				r := flatten(result, render.IsError)
				if r.IsError {
					return ErrorRows(Painter(ctx), r.Text), nil
				}

				return body(Painter(ctx), render.Args, r), nil
			},
		}
	}
}

// Painter colours with the active theme; without a UI, or after the session was replaced, text stays plain.
func Painter(ctx sdk.Context) (p rowtext.Paint) {
	defer func() {
		if recover() != nil {
			p = nil
		}
	}()

	if !ctx.HasUI() {
		return nil
	}

	theme := ctx.UITheme()

	return func(token, text string) (out string) {
		defer func() {
			if recover() != nil { // an unknown token panics
				out = text
			}
		}()

		if text == "" {
			return text
		}

		return theme.Fg(token, text)
	}
}

// ErrorRows draws a failed tool's text in the error colour, line by line.
func ErrorRows(p rowtext.Paint, text string) []string {
	var rows []string

	for line := range strings.SplitSeq(strings.TrimRight(text, "\n"), "\n") {
		rows = append(rows, p.Do(rowtext.TokenError, line))
	}

	return rows
}

// Output is the result text, or a dim "No output"; a result of images alone shows nothing.
func Output(p rowtext.Paint, _ map[string]any, r Result) []string {
	if strings.TrimSpace(r.Text) == "" {
		if r.Images > 0 {
			return nil
		}

		return []string{p.Do(rowtext.TokenDim, "No output")}
	}

	return SplitRows(r.Text)
}

// SplitRows breaks text into lines, dropping carriage returns and the trailing newlines.
func SplitRows(text string) []string {
	text = strings.NewReplacer("\r\n", "\n", "\r", "").Replace(text)

	return strings.Split(strings.TrimRight(text, "\n"), "\n")
}

// flatten joins the text blocks of a result and counts its images.
func flatten(result sdk.ToolRenderResult, isError bool) Result {
	out := Result{Details: result.Details, IsError: isError}

	var texts []string

	for _, block := range result.Content {
		switch block["type"] {
		case "text":
			if text, ok := block["text"].(string); ok {
				texts = append(texts, text)
			}
		case "image":
			out.Images++
		default:
		}
	}

	out.Text = strings.Join(texts, "\n")

	return out
}
