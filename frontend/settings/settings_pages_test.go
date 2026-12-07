package settings

import "testing"

func TestSortedDropsIncompletePagesAndKeepsTies(t *testing.T) {
	pages := []Page{
		{ID: "c", Title: "C", File: "c", Order: 2},
		{ID: "notitle", File: "x"},
		{ID: "a", Title: "A", File: "a", Order: 1},
		{ID: "nofile", Title: "N"},
		{ID: "b", Title: "B", File: "b", Order: 1},
	}

	got := make([]string, 0, len(pages))

	for _, p := range Sorted(pages) {
		got = append(got, p.ID)
	}

	want := []string{"a", "b", "c"}
	if len(got) != len(want) {
		t.Fatalf("pages = %v, want %v", got, want)
	}

	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("pages = %v, want %v", got, want)
		}
	}
}

func TestPageFieldsFlattensGroupsInOrder(t *testing.T) {
	p := Page{Groups: []Group{
		{Title: "one", Fields: []Field{{Key: "a"}, {Key: "b"}}},
		{Title: "two", Fields: []Field{{Key: "c"}}},
	}}

	fields := p.Fields()
	if len(fields) != 3 || fields[0].Key != "a" || fields[2].Key != "c" {
		t.Errorf("fields = %v, want a b c", fields)
	}
}
