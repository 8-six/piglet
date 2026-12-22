package pigquestion

import (
	"errors"
	"fmt"
	"slices"
	"strings"

	"github.com/8-six/truffle/extensions/pig-kit/value"
)

// choice is the answer as one phrase: the labels, then the typed text.
func (a answer) choice() string {
	parts := slices.Clone(a.Choices)
	if a.Other != "" {
		parts = append(parts, a.Other)
	}

	return strings.Join(parts, ", ")
}

// result is the text the model reads.
func result(answers []answer) string {
	var b strings.Builder

	_, _ = b.WriteString("The user answered:\n") // writes to a [strings.Builder] cannot fail

	for _, a := range answers {
		choice := a.choice()
		if choice == "" {
			choice = "(no answer)"
		}

		_, _ = fmt.Fprintf(&b, "- %q: %s\n", a.Question, choice) // writes to a [strings.Builder] cannot fail
	}

	return strings.TrimRight(b.String(), "\n")
}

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
	raw := value.As[[]any](args["questions"])
	if len(raw) == 0 || len(raw) > maxQuestions {
		return nil, fmt.Errorf("%w: questions must hold 1 to %d questions", errArguments, maxQuestions)
	}

	questions := make([]question, 0, len(raw))

	for i, item := range raw {
		q, err := parseQuestion(value.As[map[string]any](item))
		if err != nil {
			return nil, fmt.Errorf("questions[%d]: %w", i, err)
		}

		questions = append(questions, q)
	}

	return questions, nil
}

func parseQuestion(fields map[string]any) (question, error) {
	q := question{
		Question: value.As[string](fields["question"]), Header: value.As[string](fields["header"]),
		MultiSelect: value.As[bool](fields["multiSelect"]),
	}

	if strings.TrimSpace(q.Question) == "" {
		return question{}, fmt.Errorf("%w: question is empty", errArguments)
	}

	if q.Header == "" || len([]rune(q.Header)) > maxHeader {
		return question{}, fmt.Errorf("%w: header must be 1 to %d characters", errArguments, maxHeader)
	}

	options := value.As[[]any](fields["options"])
	if len(options) < minOptions || len(options) > maxOptions {
		return question{}, fmt.Errorf("%w: options must hold %d to %d options", errArguments, minOptions, maxOptions)
	}

	for j, o := range options {
		fields := value.As[map[string]any](o)
		opt := option{
			Label: value.As[string](fields["label"]), Description: value.As[string](fields["description"]),
			Preview: value.As[string](fields["preview"]),
		}

		if opt.Label == "" || len([]rune(opt.Label)) > maxLabel {
			return question{}, fmt.Errorf("%w: options[%d].label must be 1 to %d characters", errArguments, j, maxLabel)
		}

		q.Options = append(q.Options, opt)
	}

	return q, nil
}

// text is a string property of the tool's schema.
func text(desc string) map[string]any {
	return map[string]any{keyType: typeString, keyDesc: desc}
}

// bounded is a string property with a longest length.
func bounded(desc string, longest int) map[string]any {
	return map[string]any{keyType: typeString, "maxLength": longest, keyDesc: desc}
}
