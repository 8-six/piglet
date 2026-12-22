package style

import "testing"

func TestToken_AliasesPointAtRealRoles(t *testing.T) {
	for _, token := range []Token{Primary, Secondary, FgBase, FgSubtle, FgMoreSubtle, BgLeastVisible} {
		if roles[token] == "" {
			t.Errorf("token %q has no theme role", token)
		}
	}
}
