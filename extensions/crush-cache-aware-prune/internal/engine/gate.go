package engine

import (
	"fmt"
	"time"
)

// moment is what is known about the cache right before a request.
type moment struct {
	Since       time.Duration // since the last response started; 0 when there was none
	Invalidated bool          // the cached prefix is lost anyway: compaction or a model change
	Forced      bool          // /prune now
}

// verdict is the gate's decision and why.
type verdict struct {
	Apply  bool
	Reason string
	Warm   bool // applied while the cache was warm, paying for a rebuild
}

// gateOptions are the gate's settings.
type gateOptions struct {
	Horizon    int
	Margin     float64
	WarmPrunes bool
}

// coldSlack is added to the TTL before the cache counts as cold: the TTL runs from the start of the last request and
// Since is measured from the timestamp of the last message, so this errs towards warm.
const coldSlack = 30 * time.Second

// decide applies a change when it costs no cache rebuild (cold, already invalidated, or forced) or, while warm, when
// the reads it saves over the horizon exceed the rebuild by the margin:
//
//	Horizon x removed x Read  >=  Margin x tail x (Write - Read)
//
// Prices are multiples of the input price, so the rule holds for money and for plan usage alike.
func decide(p profile, m moment, removed, tail int, o gateOptions) verdict {
	switch {
	case removed <= 0:
		return verdict{Reason: "nothing to prune"}
	case m.Forced:
		return verdict{Apply: true, Reason: "forced by /prune now"}
	case m.Invalidated:
		return verdict{Apply: true, Reason: "the cache was invalidated anyway"}
	case m.Since > 0 && m.Since > p.TTL+coldSlack:
		return verdict{
			Apply: true, Reason: fmt.Sprintf("the cache is cold (idle %s, TTL %s)", m.Since.Round(time.Second), p.TTL),
		}
	case !o.WarmPrunes:
		return verdict{Reason: "cache warm; waiting for a free moment"}
	case !p.Known:
		return verdict{Reason: "cache warm and its pricing unknown; waiting for a free moment"}
	}

	saving := float64(o.Horizon) * float64(removed) * p.Read
	cost := o.Margin * float64(tail) * (p.Write - p.Read)

	if saving >= cost {
		return verdict{
			Apply: true, Warm: true,
			Reason: fmt.Sprintf("saving %.0f >= rebuild %.0f token-equivalents", saving, cost),
		}
	}

	return verdict{Reason: fmt.Sprintf("cache warm; saving %.0f < rebuild %.0f token-equivalents", saving, cost)}
}
