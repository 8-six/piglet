package sidebar

import fe "github.com/MichaelKinsy/PiG/extensions/sdk/frontend"

// Streaming is the assistant message being written, as the extension reports it while it streams: what the provider has
// counted so far, or a prediction when it has counted nothing yet. The extension removes it once the message ends and
// PiG's own figures include the message.
type Streaming struct {
	// Out is the output tokens so far, and Speed the tokens per second since the message started.
	Out   int     `json:"out"`
	Speed float64 `json:"speed,omitempty"`
	// Guess marks Out and Speed as predicted from the characters streamed, not counted by the provider.
	Guess bool `json:"guess,omitempty"`
	// CacheRead and NewInput are the provider's input figures for the message, once it has given them.
	CacheRead int `json:"read,omitempty"`
	NewInput  int `json:"new,omitempty"`
}

// Guessed reports whether the figures shown are a prediction, so they carry a "~".
func (g *Streaming) Guessed() bool { return g != nil && g.Guess }

// Apply adds the message in flight to the footer's context use and to the session's stats. It returns its inputs
// unchanged when nothing streams; the stats it returns are a copy.
func (g *Streaming) Apply(f fe.Footer, s *Stats) (fe.Footer, *Stats) {
	if g == nil || g.Out <= 0 && g.CacheRead == 0 && g.NewInput == 0 {
		return f, s
	}

	u := f.ContextUsage
	if !u.Unknown && u.ContextWindow > 0 {
		u.Tokens += g.Out
		u.Percent = float64(u.Tokens) * percentOf / float64(u.ContextWindow)
		f.ContextUsage = u
	}

	next := Stats{}
	if s != nil {
		next = *s
	}

	next.Speeds = append(append([]float64(nil), next.Speeds...), g.Speed)
	next.Out += g.Out
	next.CacheRead += g.CacheRead
	next.NewInput += g.NewInput

	if g.Speed <= 0 {
		next.Speeds = next.Speeds[:len(next.Speeds)-1]
	}

	return f, &next
}

// marks is what precedes a figure by whether it is a prediction.
//
//nolint:gochecknoglobals // the two marks
var marks = map[bool]string{true: "~"}

// estimate marks a figure that is a prediction.
func estimate(text string, guessed bool) string { return marks[guessed] + text }
