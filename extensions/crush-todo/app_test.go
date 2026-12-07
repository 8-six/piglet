package crushtodo

import "testing"

func TestAppStoresList(t *testing.T) {
	var a app
	a.set(list{Items: []item{{Content: "Write", Status: pending}}})

	if got := a.get(); len(got.Items) != 1 || got.Items[0].Content != "Write" {
		t.Fatalf("list = %#v", got)
	}
}
