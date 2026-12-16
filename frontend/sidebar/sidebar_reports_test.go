package sidebar

import (
	"strings"
	"testing"
	"time"

	fe "github.com/Pi-in-Go/PiG/extensions/sdk/frontend"

	"github.com/8-six/pig-crush/frontend/agents"
	"github.com/8-six/pig-crush/frontend/checkpoints"
)

func checkpointInput(now time.Time) Input {
	at := func(ago time.Duration) int64 { return now.Add(-ago).UnixMilli() }

	return Input{
		Footer: fe.Footer{Cwd: "~/work"}, Now: now,
		Live: Live{Checkpoints: &checkpoints.Data{
			Enabled: true, Size: 3000, Checkpoints: []checkpoints.Checkpoint{
				{ID: 4, Label: "newest", Time: at(2 * time.Minute), Files: make([]checkpoints.File, 2)},
				{ID: 3, Label: "second", Time: at(time.Hour), Files: make([]checkpoints.File, 1)},
				{ID: 2, Label: "third", Time: at(2 * time.Hour)},
				{ID: 1, Label: "oldest", Time: at(3 * time.Hour)},
			},
		}},
	}
}

func TestCheckpointSectionShowsTheCountAndTheLatest(t *testing.T) {
	text := strings.Join(plain(content(palette(), checkpointInput(time.Now()), 40)), "\n")

	wants := []string{"Checkpoints ─", "4 checkpoints · 2.9 KiB", "#4 newest", "2 files · 2m", "#3 second", "#2 third"}

	for _, want := range wants {
		if !strings.Contains(text, want) {
			t.Errorf("missing %q in:\n%s", want, text)
		}
	}

	if strings.Contains(text, "#1 oldest") {
		t.Errorf("only the latest are listed:\n%s", text)
	}
}

func TestCheckpointSectionIsAbsentWithoutCheckpoints(t *testing.T) {
	in := checkpointInput(time.Now())
	in.Live.Checkpoints.Checkpoints = nil

	if text := strings.Join(plain(content(palette(), in, 40)), "\n"); strings.Contains(text, "Checkpoints") {
		t.Errorf("an empty list shows no section:\n%s", text)
	}
}

func TestCheckpointRowsAreClickableHitsAndFold(t *testing.T) {
	in := checkpointInput(time.Now())

	var bar Sidebar

	bar.Render(palette(), in, 40, 60)

	count := 0

	for _, hit := range bar.Hits() {
		if hit.Checkpoints {
			count++
		}
	}

	if count != 4 {
		t.Errorf("%d checkpoint hits, want the summary and three rows", count)
	}

	bar.Toggle(titleCheckpoints)
	bar.Render(palette(), in, 40, 60)

	for _, hit := range bar.Hits() {
		if hit.Checkpoints {
			t.Error("a folded section still has row hits")
		}
	}
}

func agentsInput(now time.Time) Input {
	startMs := now.Add(-75 * time.Second).UnixMilli()

	return Input{
		Footer: fe.Footer{Cwd: "~/work"}, Now: now,
		Live: Live{Agents: &agents.Data{Mode: "plan", Runs: []agents.Run{
			{ID: "explore-2", Description: "find the parser", Status: agents.Running, Started: startMs, Tokens: 12300},
			{ID: "general-1", Description: "fix tests", Status: agents.Done, Started: startMs, Ended: startMs + 5000},
		}}},
	}
}

func TestAgentsSectionShowsTheModeAndTheRuns(t *testing.T) {
	text := strings.Join(plain(content(palette(), agentsInput(time.Now()), 44)), "\n")

	wants := []string{
		"Agents ─", "mode plan · 1 running", "explore-2 find the parser", "12.3k · 1m15s", "general-1 fix tests",
	}

	for _, want := range wants {
		if !strings.Contains(text, want) {
			t.Errorf("missing %q in:\n%s", want, text)
		}
	}
}

func TestAgentsSectionShowsTheDefaultModeWithNoRuns(t *testing.T) {
	in := agentsInput(time.Now())
	in.Live.Agents = &agents.Data{Mode: agents.DefaultMode}

	text := strings.Join(plain(content(palette(), in, 44)), "\n")
	for _, want := range []string{"Agents ─", "mode default"} {
		if !strings.Contains(text, want) {
			t.Errorf("missing %q in:\n%s", want, text)
		}
	}

	if strings.Contains(text, "mode default ·") {
		t.Errorf("default mode with no runs shows a run count:\n%s", text)
	}
}

func TestAgentsRowsAreClickableHits(t *testing.T) {
	var bar Sidebar

	bar.Render(palette(), agentsInput(time.Now()), 44, 60)

	count := 0

	for _, hit := range bar.Hits() {
		if hit.Agents {
			count++
		}
	}

	if count != 3 {
		t.Errorf("%d agents hits, want the summary and two runs", count)
	}
}
