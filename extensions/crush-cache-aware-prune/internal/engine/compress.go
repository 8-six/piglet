package engine

import (
	"errors"
	"fmt"
	"strings"

	"github.com/8-six/pig-crush/extensions/crush-shared/value"
)

// ErrCompressArgs reports missing compression IDs or summary.
var ErrCompressArgs = errors.New("tool_call_ids and summary are required")

// Compress records the replacement of the named tool outputs by the model's summary; the next request applies it. It
// returns the entry to save and the number of calls. A protected tool's output is left as it is when the request is
// built.
func (s *State) Compress(params map[string]any) (Entry, int, error) {
	summary := strings.TrimSpace(value.As[string](params["summary"]))

	var ids []string

	for _, v := range list(params["tool_call_ids"]) {
		if id := value.As[string](v); id != "" {
			ids = append(ids, id)
		}
	}

	if len(ids) == 0 || summary == "" {
		return Entry{}, 0, ErrCompressArgs
	}

	calls := map[string]string{ids[0]: "[Compressed by the model. Summary of this and later outputs:]\n" + summary}
	kinds := map[string]string{ids[0]: kindCompress}

	for _, id := range ids[1:] {
		calls[id] = fmt.Sprintf("[Compressed by the model; see the summary in the output of %s.]", ids[0])
		kinds[id] = kindCompress
	}

	return s.ledger.apply(calls, kinds), len(ids), nil
}
