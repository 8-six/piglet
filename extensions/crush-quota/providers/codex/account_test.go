package codex

import (
	"encoding/base64"
	"testing"
)

func TestAccountID(t *testing.T) {
	claims := `{"https://api.openai.com/auth":{"chatgpt_account_id":"acct"}}`
	payload := base64.RawURLEncoding.EncodeToString([]byte(claims))

	if got := AccountID("h." + payload + ".s"); got != "acct" {
		t.Errorf("AccountID = %q", got)
	}

	for _, bad := range []string{"", "abc", "a.!!.c", "a." + base64.RawURLEncoding.EncodeToString([]byte("{}")) + ".c"} {
		if got := AccountID(bad); got != "" {
			t.Errorf("AccountID(%q) = %q, want empty", bad, got)
		}
	}
}
