package pigprune

import (
	"errors"
	"strings"
	"testing"

	"github.com/8-six/truffle/extensions/pig-prune/internal/engine"
	"github.com/8-six/truffle/extensions/pig-prune/internal/recall"
)

func TestRecallTool_TakesAQueryOrAnID(t *testing.T) {
	def := recallTool(engine.NewState())
	if def.Name != recall.Tool || def.Description == "" || def.PromptSnippet == "" {
		t.Fatalf("definition = %+v", def)
	}

	for _, params := range []map[string]any{{}, {"query": "a", "id": "b"}} {
		_, err := runRecall(recall.History{}, params)
		if !errors.Is(err, errRecallArgs) {
			t.Errorf("%v: %v", params, err)
		}
	}

	got, err := runRecall(recall.History{}, map[string]any{"query": "a"})
	if err != nil || !strings.HasPrefix(got, "Nothing has been compacted") {
		t.Fatalf("empty = %q, %v", got, err)
	}
}
