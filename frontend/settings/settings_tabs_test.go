package settings

import "testing"

func TestTabFor(t *testing.T) {
	tests := map[string]string{
		"show-images": TabImages,
		"theme":       TabDisplay,
		"unlisted":    TabGeneral,
	}

	for id, want := range tests {
		if got := TabFor(id); got != want {
			t.Errorf("TabFor(%q) = %q, want %q", id, got, want)
		}
	}
}
