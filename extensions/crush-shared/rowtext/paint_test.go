package rowtext

import "testing"

func TestPaintDo(t *testing.T) {
	mark := Paint(func(token, text string) string { return "<" + token + ">" + text })

	if got := mark.Do(TokenAccent, "x"); got != "<accent>x" {
		t.Errorf("Do = %q, want <accent>x", got)
	}

	var plain Paint
	if got := plain.Do(TokenAccent, "x"); got != "x" {
		t.Errorf("nil Paint = %q, want the text untouched", got)
	}
}

func TestTokensAreDistinct(t *testing.T) {
	seen := map[string]bool{}

	for _, token := range []string{
		TokenMuted, TokenDim, TokenText, TokenAccent, TokenSuccess, TokenBorder, TokenError, TokenWarning,
	} {
		if token == "" || seen[token] {
			t.Errorf("token %q is empty or repeated", token)
		}

		seen[token] = true
	}
}
