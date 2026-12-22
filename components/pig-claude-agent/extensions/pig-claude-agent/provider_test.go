package pigclaudeagent

import (
	"context"
	"errors"
	"testing"

	"github.com/Pi-in-Go/PiG/extensions/sdk"
)

func TestProviderModels_ComeFromTheCatalog(t *testing.T) {
	models := providerModels(nil)
	if len(models) == 0 || models[0]["id"] == "" {
		t.Errorf("models = %v", models)
	}
}

func TestApp_StreamSimpleTurnsPanicsIntoErrors(t *testing.T) {
	stream, err := testApp(t).streamSimple(sdk.Context{}, nil, nil, nil)

	var caught panicError

	if stream != nil || !errors.As(err, &caught) {
		t.Errorf("stream = %v, err = %v", stream, err)
	}
}

func TestDoneContext_CancelsWhenDoneCloses(t *testing.T) {
	done := make(chan struct{})
	ctx := doneContext{Context: context.Background(), done: done}

	if ctx.Err() != nil {
		t.Error("cancelled early")
	}

	close(done)
	<-ctx.Done()

	if !errors.Is(ctx.Err(), context.Canceled) {
		t.Errorf("err = %v", ctx.Err())
	}
}
