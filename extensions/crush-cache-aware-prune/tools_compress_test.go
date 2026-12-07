package crushcacheawareprune

import (
	"errors"
	"testing"

	"github.com/MichaelKinsy/PiG/extensions/sdk"

	"github.com/8-six/pig-crush/extensions/crush-cache-aware-prune/internal/engine"
)

func TestCompressToolRejectsMissingArguments(t *testing.T) {
	tool := compressTool(engine.NewState())
	if tool.Name != "crush_compress" {
		t.Fatalf("name = %q", tool.Name)
	}

	_, err := tool.Execute(sdk.Context{}, map[string]any{})
	if !errors.Is(err, engine.ErrCompressArgs) {
		t.Fatalf("got %v", err)
	}
}
