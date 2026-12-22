package codex

import (
	"encoding/base64"
	"encoding/json"
	"strings"
)

// claims are the parts of the token's payload that name the account.
type claims struct {
	Auth account `json:"https://api.openai.com/auth"` //nolint:tagliatelle // the token's claim
}

type account struct {
	ID string `json:"chatgpt_account_id"` //nolint:tagliatelle // the token's claim
}

// AccountID is the ChatGPT account the token's claims name, "" when it has none; the endpoint wants it as a header.
func AccountID(token string) string {
	parts := strings.Split(token, ".")
	if len(parts) < 2 { //nolint:mnd // header.payload.signature
		return ""
	}

	payload, err := base64.RawURLEncoding.DecodeString(strings.TrimRight(parts[1], "="))
	if err != nil {
		return ""
	}

	var claims claims

	if json.Unmarshal(payload, &claims) != nil {
		return ""
	}

	return claims.Auth.ID
}
