package api

import (
	"strings"
	"testing"
)

func TestEndpoints_KeepsOneForEachTag(t *testing.T) {
	t.Parallel()

	c := serve(t, map[string]string{"/models/a/b:free/endpoints": `{"data":{"endpoints":[
		{"tag":"x/fast","provider_name":"X","supported_parameters":["tools"]},{"tag":"x/fast"},{"tag":"y"}]}}`})

	got, err := c.Endpoints(t.Context(), "a/b:free:nitro")
	if err != nil || len(got) != 2 {
		t.Fatalf("Endpoints() = %+v, %v", got, err)
	}

	if e := got[0]; !e.Tools() || e.Slug() != "x" || e.Variant() != "fast" {
		t.Errorf("the first is %+v", e)
	}
}

func TestEndpoints_MarksTheTiersToAskFor(t *testing.T) {
	t.Parallel()

	const (
		one     = `{"tag":"x"},{"tag":"x/flex","service_tier":"flex"}`
		several = one + `,{"tag":"y","service_tier":null},{"tag":"y/ultrafast","service_tier":"ultrafast"}`
	)

	for name, tc := range map[string]struct {
		endpoints, model string
		want             string
	}{
		"one provider":     {one, `{"data":{"is_open_weight":true}}`, "x/flex"},
		"open weights":     {several, `{"data":{"is_open_weight":true}}`, "y/ultrafast"},
		"closed weights":   {several, `{"data":{"is_open_weight":false}}`, "x/flex y/ultrafast"},
		"weights not told": {several, `{"data":{}}`, "y/ultrafast"},
	} {
		c := serve(t, map[string]string{
			"/models/a/b/endpoints": `{"data":{"endpoints":[` + tc.endpoints + `]}}`, "/model/a/b": tc.model,
		})

		got, err := c.Endpoints(t.Context(), "a/b")
		if err != nil {
			t.Fatal(err)
		}

		var marked []string

		for _, e := range got {
			if e.OptIn {
				marked = append(marked, e.Tag)
			}
		}

		if strings.Join(marked, " ") != tc.want {
			t.Errorf("%s: %v have to be asked for, want %s", name, marked, tc.want)
		}
	}
}

func TestZDR_IsAboutAModelAndATag(t *testing.T) {
	t.Parallel()

	c := serve(t, map[string]string{"/endpoints/zdr": `{"data":[{"model_id":"a/b","tag":"x"},
		{"model_id":"a/b","tag":"y","safety_retention":true}]}`})

	got, err := c.ZDR(t.Context())
	if err != nil {
		t.Fatal(err)
	}

	for _, tc := range []struct {
		model, tag   string
		zero, safety bool
	}{{"a/b", "x", true, false}, {"a/b", "y", false, true}, {"a/c", "x", false, false}} {
		if zero, safety := got.Of(&Endpoint{ModelID: tc.model, Tag: tc.tag}); zero != tc.zero || safety != tc.safety {
			t.Errorf("Of(%s %s) = %v, %v", tc.model, tc.tag, zero, safety)
		}
	}
}

func TestPerMillion(t *testing.T) {
	t.Parallel()

	if v, ok := PerMillion("0.0000005"); !ok || v != 0.5 {
		t.Errorf("PerMillion = %v, %v", v, ok)
	}

	for _, none := range []string{"", "-1", "auto"} {
		if _, ok := PerMillion(none); ok {
			t.Errorf("PerMillion(%q) is a price", none)
		}
	}
}
