package providers

import (
	"encoding/json"
	"reflect"
	"testing"
)

func TestQuotaJSONRoundTrip(t *testing.T) {
	original := Quota{
		Provider: "example", Windows: []Window{{Label: "Daily", Used: 42}}, Credits: &Credits{Has: true, Balance: "5"},
	}

	data, err := json.Marshal(original)
	if err != nil {
		t.Fatal(err)
	}

	var decoded Quota

	err = json.Unmarshal(data, &decoded)
	if err != nil {
		t.Fatal(err)
	}

	if !reflect.DeepEqual(decoded, original) {
		t.Errorf("quota = %+v, want %+v", decoded, original)
	}
}
