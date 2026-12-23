// Package cards draws Crush tool card bodies. The frontend draws the header and frame.
package cards

import (
	"strings"

	"github.com/Pi-in-Go/PiG/extensions/sdk"

	"github.com/8-six/piglin/extensions/pig-kit/rowtext"
	"github.com/8-six/piglin/extensions/pig-kit/termtext"
)

// Result is what a tool returned, flattened for drawing. Text holds no terminal control sequences.
type Result struct {
	Text    string
	Images  int
	Details any
	IsError bool
}

// Body draws the rows under a tool card's header.
type Body func(p rowtext.Paint, args map[string]any, r Result) []string

// Renderer gives the tools in bodies a result renderer and leaves every other tool to next.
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

// SplitRows breaks text into lines without terminal control sequences and trailing newlines.
func SplitRows(text string) []string {
	return strings.Split(strings.TrimRight(termtext.Plain(text), "\n"), "\n")
}

// flatten joins the text blocks of a result and counts its images.
func flatten(result sdk.ToolRenderResult, isError bool) Result {
	out := Result{Text: termtext.Plain(Text(result)), Details: result.Details, IsError: isError}

	for _, block := range result.Content {
		if block["type"] == "image" {
			out.Images++
		}
	}

	return out
}

// Text is the text blocks of a result as they came, joined by newlines.
func Text(result sdk.ToolRenderResult) string {
	var texts []string

	for _, block := range result.Content {
		if block["type"] == "text" {
			if text, ok := block["text"].(string); ok {
				texts = append(texts, text)
			}
		}
	}

	return strings.Join(texts, "\n")
}
