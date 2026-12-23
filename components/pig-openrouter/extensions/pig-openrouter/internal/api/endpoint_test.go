package api

import "testing"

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

func TestZDR_IsAboutAModelAndATag(t *testing.T) {
	t.Parallel()

	c := serve(t, map[string]string{"/endpoints/zdr": `{"data":[{"model_id":"a/b","tag":"x"}]}`})

	got, err := c.ZDR(t.Context())
	if err != nil {
		t.Fatal(err)
	}

	if !got.Has(&Endpoint{ModelID: "a/b", Tag: "x"}) || got.Has(&Endpoint{ModelID: "a/c", Tag: "x"}) {
		t.Errorf("ZDR() = %v", got)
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
