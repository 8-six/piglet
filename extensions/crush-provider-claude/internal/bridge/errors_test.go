package bridge

import (
	"errors"
	"fmt"
	"testing"
)

func TestBridgeErrorsStayDistinctWhenWrapped(t *testing.T) {
	all := []error{
		errNoSessionHeader, errInternal, errQueryEnded, errOperationAborted, errConversationEdit, errSummaryMessages,
		errSummaryPrompt, errPromptContent, errSDKServerNotFound, errTurnNotReset, errPromptStream, errSessionCut,
		errBoundaryAbsent, errNullBoundary, errCutLaterContent, errEmptyKey, errOneOffPrompt,
	}

	for i, want := range all {
		wrapped := fmt.Errorf("query %d: %w", i, want)

		for j, other := range all {
			if got := errors.Is(wrapped, other); got != (i == j) {
				t.Errorf("errors.Is(%q, %q) = %v", wrapped, other, got)
			}
		}
	}
}

func TestAbortTextIsWhatPiShows(t *testing.T) {
	// pi matches this text to show an aborted turn, so it keeps the reference's capital letter.
	if got := errOperationAborted.Error(); got != "Operation aborted" {
		t.Errorf("abort text = %q, want %q", got, "Operation aborted")
	}
}

func TestSDKServerNotFoundNamesTheServer(t *testing.T) {
	err := fmt.Errorf("%w: %s", errSDKServerNotFound, "other-server")
	if got, want := err.Error(), "SDK MCP server not found: other-server"; got != want {
		t.Errorf("error = %q, want the reference's %q", got, want)
	}
}
