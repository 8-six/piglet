package piglincore

import (
	"path/filepath"
	"strconv"
	"strings"
	"testing"
)

// A write of a live file of about 35 KB whose to-do list changed.
func BenchmarkState_Publish(b *testing.B) {
	path := filepath.Join(b.TempDir(), "live.json")
	live := liveFile{SystemPrompt: strings.Repeat("a rule of the system prompt\n", 1000)}

	for i := range 40 {
		live.Tools = append(live.Tools, toolEntry{Name: "tool" + strconv.Itoa(i), Source: "builtin", Tokens: i})
		live.Commands = append(live.Commands, "command"+strconv.Itoa(i))
	}

	s := &state{}

	for i := 0; b.Loop(); i++ {
		live.Todos = []todoItem{{Content: strconv.Itoa(i)}}

		err := s.publish(path, live)
		if err != nil {
			b.Fatal(err)
		}
	}
}
