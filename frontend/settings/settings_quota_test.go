package settings

import "testing"

func TestQuotaFetchIsOffByDefaultAndResets(t *testing.T) {
	var s Settings

	if s.FetchQuota() || s.QuotaEvery() != DefaultQuotaMinutes || !s.ShowLiveUsage() {
		t.Fatalf("defaults wrong: fetch %v, every %d, live %v", s.FetchQuota(), s.QuotaEvery(), s.ShowLiveUsage())
	}

	fetch := spec(t, "quotaFetch")

	err := fetch.Apply(&s, "true")
	if err != nil || !s.FetchQuota() {
		t.Fatalf("turning the fetch on: %v", err)
	}

	fetch.Reset(&s)

	if s.QuotaFetch != nil {
		t.Error("reset must clear the key, not write false")
	}
}

func TestQuotaRefreshHasAFloor(t *testing.T) {
	var s Settings

	refresh := spec(t, "quotaMinutes")

	err := refresh.Apply(&s, "0")
	if err == nil {
		t.Error("0 minutes accepted")
	}

	err = refresh.Apply(&s, "15")
	if err != nil || s.QuotaEvery() != 15 {
		t.Errorf("15 minutes: %v, every %d", err, s.QuotaEvery())
	}

	s.QuotaMinutes = -4

	if s.QuotaEvery() < MinQuotaMinutes {
		t.Errorf("a bad file value gives %d minutes", s.QuotaEvery())
	}
}

func TestQuotaSectionsHideAndShow(t *testing.T) {
	var s Settings

	if len(s.HiddenQuotaSections()) != 0 {
		t.Fatal("a section is hidden by default")
	}

	err := spec(t, "quotaHistory").Apply(&s, "false")
	if err != nil {
		t.Fatal(err)
	}

	hidden := s.HiddenQuotaSections()
	if !hidden["history"] || hidden["models"] {
		t.Errorf("hidden = %v", hidden)
	}

	spec(t, "quotaHistory").Reset(&s)

	if len(s.HiddenQuotaSections()) != 0 {
		t.Error("reset did not show the section again")
	}
}

func TestProviderQuotaToggles(t *testing.T) {
	for _, id := range []string{
		"quotaAnthropic", "quotaOpenRouter", "quotaKimi", "quotaZai", "quotaSynthetic", "quotaGrok", "quotaOllama",
		"quotaOpenCodeGo", "quotaCommandCode",
	} {
		t.Run(id, func(t *testing.T) {
			var s Settings

			setting := spec(t, id)
			if setting.Value(s) != "false" {
				t.Fatal("default is enabled")
			}

			err := setting.Apply(&s, "true")
			if err != nil || setting.Value(s) != "true" {
				t.Fatalf("enable: %v", err)
			}

			setting.Reset(&s)

			if setting.Value(s) != "false" {
				t.Fatal("reset did not restore the default")
			}
		})
	}
}
