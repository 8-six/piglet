package subagent

import (
	"errors"
	"fmt"
	"strings"

	"github.com/8-six/pig-crush/extensions/crush-shared/value"
	"github.com/MichaelKinsy/PiG/extensions/sdk"
)

// resolveModel finds a model object for spec ("provider/id" or a bare id). An empty spec is the parent session's
// current model, so a subagent inherits it rather than the settings' default.
func resolveModel(ctx sdk.Context, spec string) (model any, name string, err error) {
	if spec == "" {
		spec = ctx.ModelQualified()
		if spec == "" {
			return nil, "", nil
		}
	}

	return selectModel(ctx.ModelRegistry(), spec)
}

type modelRegistry interface {
	Find(provider, id string) (map[string]any, error)
	GetAvailable() ([]map[string]any, error)
}

var errModel = errors.New("model")

func selectModel(registry modelRegistry, spec string) (model any, name string, err error) {
	if provider, id, ok := strings.Cut(spec, "/"); ok {
		found, err := registry.Find(provider, id)
		if err != nil {
			return nil, "", err
		}

		if found != nil {
			return found, spec, nil
		}
	}

	available, err := registry.GetAvailable()
	if err != nil {
		return nil, "", err
	}

	want := strings.ToLower(spec)

	for _, m := range available {
		id := value.As[string](m["id"])

		provider := value.As[string](m["provider"])
		if strings.ToLower(id) == want || strings.ToLower(provider+"/"+id) == want {
			return m, provider + "/" + id, nil
		}
	}

	return nil, "", fmt.Errorf("%w %q is not available", errModel, spec)
}
