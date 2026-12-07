package chat

import (
	"strings"
	"testing"

	fe "github.com/MichaelKinsy/PiG/extensions/sdk/frontend"
)

func TestImageChipsReplaceThePathInUserMessages(t *testing.T) {
	path := "/tmp/pi-clipboard-123e4567-e89b-12d3-a456-426614174000.png"

	tests := []struct {
		name string
		look Look
		want string
	}{
		{name: "on", look: Look{ImageBlocks: true}, want: "see ▣ image #1 now"},
		{name: "off keeps the path", look: Look{}, want: "see " + path + " now"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var c Chat

			c.SetLook(tt.look)
			c.Apply(fe.Op{Kind: fe.Insert, ID: "u", Node: user("see " + path + " now")})

			if text := strings.Join(strings.Fields(plain(c.Render(120, 10))), " "); !strings.Contains(text, tt.want) &&
				!strings.Contains(strings.ReplaceAll(text, " ", " "), tt.want) {
				t.Errorf("render = %q, want it to contain %q", text, tt.want)
			}
		})
	}
}
