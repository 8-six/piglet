package pigprune

import (
	"testing"
)

func TestCardBody_JoinsSummaryAndResult(t *testing.T) {
	rows := cardBody(nil, "summary", "result")
	if len(rows) != 2 || rows[0] != "summary" || rows[1] != "result" {
		t.Fatalf("cardBody = %v", rows)
	}

	if got := cardBody(nil, "", ""); len(got) != 1 || got[0] != "No output" {
		t.Fatalf("empty card = %v", got)
	}

	if got := errorRows("x\n"); len(got) != 1 || got[0] != "x" {
		t.Fatalf("errorRows = %v", got)
	}
}
