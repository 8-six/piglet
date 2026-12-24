package chat

import (
	"strconv"
	"strings"
	"testing"

	fe "github.com/Pi-in-Go/PiG/extensions/sdk/frontend"
)

func TestTurnErrorLines(t *testing.T) {
	const again = "\n    Send a message to try again, or /model to switch"

	tests := []struct{ name, text, want string }{
		{"cancelled", "Operation aborted", "  Cancelled"},
		{"cancelled retry", "Aborted after 2 retry attempts", "  Cancelled"},
		{"json", `Error: 400: {"message":"went \"wrong\"","type":"x"}`, `✗ Error` + "\n" + `    went "wrong" (400)` + again},
		{"login", `Error: 401: no key`, "✗ Error\n    401: no key\n    /provider login connects the provider again"},
		{"plain", "Response was truncated.", "✗ Error\n    Response was truncated." + again},
		{"none", "", ""},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			c := &Chat{idle: true}
			if got := plainText(c.turnErrorLines([]string{tt.text}, 0, 80)); got != tt.want {
				t.Errorf("lines =\n%s\nwant\n%s", got, tt.want)
			}
		})
	}
}

func TestChat_RetriesShowOnce(t *testing.T) {
	c := &Chat{}

	overloaded := fe.AssistantTurn{TerminalError: []string{"Error: 529: overloaded"}}
	nodes := []fe.Node{
		fe.MarkdownText{Role: fe.RoleUser, Text: plainWord},
		overloaded, overloaded, overloaded,
		fe.Toast{
			Source: HostSource, Level: fe.ToastError, Text: "Error: Retry failed after 3 attempts: 529: overloaded",
		},
	}

	for i, node := range nodes {
		c.Apply(fe.Op{Kind: fe.Insert, ID: strconv.Itoa(i), Index: i, Node: node})

		if i == 0 {
			c.FinishStartup()
		}
	}

	text := plainText(c.Render(80, 40))
	if strings.Count(text, "overloaded") != 1 || !strings.Contains(text, "Error  attempt 3") {
		t.Errorf("three attempts:\n%s", text)
	}
}

func TestTurnErrorLines_ARetryHasNoNextStep(t *testing.T) {
	c := &Chat{}
	if got := plainText(c.turnErrorLines([]string{"Error: 429: slow down"}, 2, 80)); strings.Contains(got, "/model") {
		t.Errorf("lines =\n%s", got)
	}
}
