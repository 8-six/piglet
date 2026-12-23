package style

import (
	"strings"
	"testing"

	fe "github.com/Pi-in-Go/PiG/extensions/sdk/frontend"
	"github.com/charmbracelet/x/ansi"
)

func TestMarkdownRender_Lists(t *testing.T) {
	t.Parallel()

	const marker = "-" // Pi's list marker

	tests := []struct {
		name string
		src  string
		want []string
	}{
		{name: "bullets", src: "- one\n- two", want: []string{marker + " one", marker + " two"}},
		{name: "numbers", src: "1. one\n2. two", want: []string{"1. one", "2. two"}},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			var md Markdown

			got, err := md.Render(nil, 40, tt.src)
			if err != nil {
				t.Fatalf("Render(%q) error = %v", tt.src, err)
			}

			plain := ansi.Strip(got)
			for _, want := range tt.want {
				if !strings.Contains(plain, want) {
					t.Errorf("Render(%q) = %q, want it to contain %q", tt.src, plain, want)
				}
			}
		})
	}
}

func TestMarkdownCode_GuessesAnUnnamedLanguage(t *testing.T) {
	var m Markdown

	theme := &fe.Theme{Dark: true, Colors: map[string]string{"text": "#f0f0f0", "syntaxString": "#00ff00"}}
	source := "SELECT id FROM `users`"

	for _, lang := range []string{"", "no-such-language"} {
		if m.Code(theme, lang, source) != m.Code(theme, "mysql", source) {
			t.Errorf("%q is not read as MySQL", lang)
		}

		if got := ansi.Strip(m.Code(theme, lang, "plain words")); got != "plain words" {
			t.Errorf("%q = %q", lang, got)
		}
	}
}
