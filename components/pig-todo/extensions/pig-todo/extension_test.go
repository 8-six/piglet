package pigtodo

import "testing"

func TestApp_SetReplacesTheList(t *testing.T) {
	t.Parallel()

	a := &app{}
	a.set(list{Items: []item{{Content: "a", Status: pending}}})

	if got := a.get(); len(got.Items) != 1 || got.Items[0].Content != "a" {
		t.Errorf("list = %+v", got)
	}

	if Extension() == nil {
		t.Fatal("no extension")
	}
}
