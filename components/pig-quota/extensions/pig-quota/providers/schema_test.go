package providers

import (
	"encoding/json"
	"testing"
)

func TestQuota_OmitsAbsentSections(t *testing.T) {
	t.Parallel()

	data, err := json.Marshal(Quota{Provider: "p", UpdatedAt: 1, Windows: []Window{{Label: "5h"}}})
	want := `{"provider":"p","updatedAt":1,"windows":[{"label":"5h","used":0}]}`

	if err != nil || string(data) != want {
		t.Errorf("payload = %s, %v", data, err)
	}
}
