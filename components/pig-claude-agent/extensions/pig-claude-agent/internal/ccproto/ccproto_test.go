package ccproto

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// fakeCLI writes a shell script that answers the initialize request and then runs body.
func fakeCLI(t *testing.T, body string) string {
	t.Helper()

	path := filepath.Join(t.TempDir(), "claude")
	script := `#!/bin/sh
reply() {
	id=$(printf '%s' "$1" | sed 's/.*"request_id":"\([^"]*\)".*/\1/')
	printf '{"type":"control_response","response":{"subtype":"%s","request_id":"%s",%s}}\n' "$2" "$id" "$3"
}
read -r init
reply "$init" success '"response":{}'
` + body

	//nolint:gosec // G306: the test runs it
	err := os.WriteFile(path, []byte(script), 0o700)
	if err != nil {
		t.Fatal(err)
	}

	return path
}

func TestStart_TalksToTheChild(t *testing.T) {
	exe := fakeCLI(t, `
echo 'not json'
echo '{"type":"keep_alive"}'
read -r user
echo '{"type":"result"}'
read -r usage
reply "$usage" success '"response":{"ok":1}'
read -r interrupt
reply "$interrupt" error '"error":"nope"'
echo 'warn: é' >&2
cat >/dev/null
`)

	var p *Process

	p, err := Start(t.Context(), Options{Executable: exe}, Handlers{})
	if err != nil {
		t.Fatal(err)
	}

	err = p.WriteUser(UserMessage{Content: "hi"})
	if err != nil {
		t.Fatal(err)
	}

	if frame := string(<-p.Frames()); frame != `{"type":"result"}` {
		t.Errorf("frame = %s", frame)
	}

	got, err := p.Usage(t.Context())
	if err != nil || string(got) != `{"ok":1}` {
		t.Errorf("usage = %s, %v", got, err)
	}

	_, err = p.Interrupt(t.Context())
	if err == nil || err.Error() != "nope" {
		t.Errorf("interrupt = %v", err)
	}

	err = p.Close(t.Context())
	if err != nil {
		t.Fatal(err)
	}

	<-p.Done()

	err = p.Wait()
	if err != nil || !strings.Contains(p.StderrTail(), "warn: é") {
		t.Errorf("wait = %v, stderr %q", err, p.StderrTail())
	}

	err = p.WriteUser(UserMessage{})
	if err == nil {
		t.Error("a write after Close was accepted")
	}
}

func TestStart_AnswersControlRequests(t *testing.T) {
	out := filepath.Join(t.TempDir(), "answers")
	exe := fakeCLI(t, `
echo '{"type":"control_request","request_id":"m","request":{"subtype":"mcp_message","server_name":"s","message":{}}}'
read -r a
echo "$a" >> `+out+`
echo '{"type":"control_request","request_id":"t","request":{"subtype":"can_use_tool"}}'
read -r a
echo "$a" >> `+out+`
`)
	handlers := Handlers{OnMcpMessage: func(context.Context, string, json.RawMessage) (json.RawMessage, bool, error) {
		return json.RawMessage(`{"r":1}`), true, nil
	}}

	p, err := Start(t.Context(), Options{Executable: exe}, handlers)
	if err != nil {
		t.Fatal(err)
	}

	<-p.Done()

	//nolint:gosec // G304: the test made the path
	data, err := os.ReadFile(out)
	if err != nil {
		t.Fatal(err)
	}

	for _, want := range []string{`"mcp_response":{"r":1}`, "canUseTool callback is not provided."} {
		if !strings.Contains(string(data), want) {
			t.Errorf("answers lack %s:\n%s", want, data)
		}
	}
}

func TestStart_ReportsAnEarlyExit(t *testing.T) {
	path := filepath.Join(t.TempDir(), "claude")

	//nolint:gosec // G306: the test runs it
	err := os.WriteFile(path, []byte("#!/bin/sh\necho boom >&2\nexit 3\n"), 0o700)
	if err != nil {
		t.Fatal(err)
	}

	_, err = Start(t.Context(), Options{Executable: path}, Handlers{})
	if err == nil || !strings.Contains(err.Error(), "exited with code 3. stderr: boom") {
		t.Errorf("err = %v", err)
	}
}
