package frontend

import (
	"context"
	"encoding/base64"
	"io"
	"os"
	"os/exec"
	"strings"
	"time"

	"github.com/8-six/truffle/frontend/editor"
)

const copyTimeout = 3 * time.Second

// copyText puts text on the clipboard twice over: OSC 52 through the terminal, and wl-copy or xclip when one is on
// PATH. The helper runs without a shell, off the input loop.
func copyText(out io.Writer, text string) {
	if out != nil {
		// Writes to a [strings.Builder] cannot fail.
		_, _ = io.WriteString(out, "\x1b]52;c;"+base64.StdEncoding.EncodeToString([]byte(text))+"\x07")
	}

	name, args := clipboardHelper()
	if name == "" {
		return
	}

	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), copyTimeout)
		defer cancel()

		cmd := exec.CommandContext(ctx, name, args...) //nolint:gosec // name is a clipboard tool found on PATH
		cmd.Stdin = strings.NewReader(text)
		_ = cmd.Run() // copying is best effort
	}()
}

// clipboardHelper picks the native clipboard tool for the session type; name is "" when there is none.
func clipboardHelper() (name string, args []string) {
	if os.Getenv("WAYLAND_DISPLAY") != "" {
		path, err := exec.LookPath("wl-copy")
		if err == nil {
			return path, nil
		}
	}

	if os.Getenv("DISPLAY") != "" {
		path, err := exec.LookPath("xclip")
		if err == nil {
			return path, []string{"-selection", "clipboard"}
		}
	}

	return "", nil
}

func (s *session) copySelection(field editor.Field) {
	copyText(s.env.Out, field.Selected())
}
