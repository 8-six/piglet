package crushask

import (
	"errors"
	"fmt"
	"strings"
)

// Limits the tool's schema states and parse enforces.
const (
	maxQuestions = 4
	minOptions   = 2
	maxOptions   = 4
	maxHeader    = 16
	maxLabel     = 60
)

// option is one choice.
type option struct {
	Label       string `json:"label"`
	Description string `json:"description,omitempty"`
	// Preview is shown while the option is focused.
	Preview string `json:"preview,omitempty"`
}

// question is one question; a "Type something" row follows its options.
type question struct {
	Question    string   `json:"question"`
	Header      string   `json:"header"`
	Options     []option `json:"options"`
	MultiSelect bool     `json:"multiSelect,omitempty"`
}

// answer is what the user chose for one question.
type answer struct {
	Header   string `json:"header"`
	Question string `json:"question"`
	// Choices are the labels picked, in option order.
	Choices []string `json:"choices"`
	// Other is the typed answer, if any.
	Other string `json:"other,omitempty"`
}

// errArguments marks a bad ask call; the message after it names the problem for the model.
var errArguments = errors.New("invalid arguments")

// parse reads the tool's arguments and names the first problem, so the model can correct the call.
func parse(args map[string]any) ([]question, error) {
	raw := as[[]any](args["questions"])
	if len(raw) == 0 || len(raw) > maxQuestions {
		return nil, fmt.Errorf("%w: questions must hold 1 to %d questions", errArguments, maxQuestions)
	}

	questions := make([]question, 0, len(raw))

	for i, item := range raw {
		q, err := parseQuestion(as[map[string]any](item))
		if err != nil {
			return nil, fmt.Errorf("questions[%d]: %w", i, err)
		}

		questions = append(questions, q)
	}

	return questions, nil
}

func parseQuestion(fields map[string]any) (question, error) {
	q := question{
		Question:    as[string](fields["question"]),
		Header:      as[string](fields["header"]),
		MultiSelect: as[bool](fields["multiSelect"]),
	}

	if strings.TrimSpace(q.Question) == "" {
		return question{}, fmt.Errorf("%w: question is empty", errArguments)
	}

	if q.Header == "" || len([]rune(q.Header)) > maxHeader {
		return question{}, fmt.Errorf("%w: header must be 1 to %d characters", errArguments, maxHeader)
	}

	options := as[[]any](fields["options"])
	if len(options) < minOptions || len(options) > maxOptions {
		return question{}, fmt.Errorf("%w: options must hold %d to %d options", errArguments, minOptions, maxOptions)
	}

	for j, o := range options {
		fields := as[map[string]any](o)
		opt := option{
			Label:       as[string](fields["label"]),
			Description: as[string](fields["description"]),
			Preview:     as[string](fields["preview"]),
		}

		if opt.Label == "" || len([]rune(opt.Label)) > maxLabel {
			return question{}, fmt.Errorf("%w: options[%d].label must be 1 to %d characters", errArguments, j, maxLabel)
		}

		q.Options = append(q.Options, opt)
	}

	return q, nil
}

// as is v as a T, the zero value when it is not one.
func as[T any](v any) T {
	t, ok := v.(T)
	if !ok {
		var zero T

		return zero
	}

	return t
}
