package pigprune

import (
	"encoding/json"
	"os"
	"testing"
)

func TestSchemaFile_IsShipped(t *testing.T) {
	data, err := os.ReadFile("prune.schema.json")
	if err != nil {
		t.Fatal(err)
	}

	var schema map[string]any

	err = json.Unmarshal(data, &schema)
	if err != nil {
		t.Fatalf("schema = %v", err)
	}

	if schema["$schema"] == "" || schema["type"] != "object" {
		t.Fatalf("schema header = %v", schema)
	}

	props, _ := schema["properties"].(map[string]any)
	if len(props) != 7 {
		t.Fatalf("schema top-level properties = %d, want 7", len(props))
	}
}
