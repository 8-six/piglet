package codex

import (
	"encoding/base64"
	"testing"
)

func TestAccountID_ReadsTheClaim(t *testing.T) {
	t.Parallel()

	payload := `{"https://api.openai.com/auth":{"chatgpt_account_id":"acc"}}`
	token := "h." + base64.RawURLEncoding.EncodeToString([]byte(payload)) + ".s"

	if got := AccountID(token); got != "acc" {
		t.Errorf("account = %q", got)
	}

	if got := AccountID("not-a-token"); got != "" {
		t.Errorf("account = %q", got)
	}
}
