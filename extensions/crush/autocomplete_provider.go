package crush

import (
	"slices"
	"strings"

	"github.com/MichaelKinsy/PiG/extensions/sdk"
)

// addSkillCompletion puts the skills first in the `@` list, above PiG's file entries.
func addSkillCompletion(ctx sdk.Context) error {
	return ctx.AddAutocompleteProvider(wrapProvider)
}

type (
	suggestFunc func(sdk.Context, []string, int, int, bool) (*sdk.AutocompleteSuggestions, error)
	applyFunc   func(sdk.Context, []string, int, int, sdk.AutocompleteItem, string) (sdk.AutocompleteCompletion, error)
)

func wrapProvider(_ sdk.Context, current *sdk.AutocompleteProvider) (*sdk.AutocompleteProvider, error) {
	wrapped := *current

	if !slices.Contains(wrapped.TriggerCharacters, "@") {
		wrapped.TriggerCharacters = append(slices.Clone(wrapped.TriggerCharacters), "@")
	}

	wrapped.GetSuggestions = suggestWithSkills(current.GetSuggestions)
	wrapped.ApplyCompletion = applyWithSkills(current.ApplyCompletion)

	return &wrapped, nil
}

func suggestWithSkills(base suggestFunc) suggestFunc {
	return func(ctx sdk.Context, lines []string, line, col int, force bool) (*sdk.AutocompleteSuggestions, error) {
		var files *sdk.AutocompleteSuggestions

		if base != nil {
			var err error

			files, err = base(ctx, lines, line, col, force)
			if err != nil {
				return nil, err
			}
		}

		if line < 0 || line >= len(lines) {
			return files, nil
		}

		token, _, ok := atToken(lines[line], col)
		if !ok {
			return files, nil
		}

		items := skillItems(skillsOf(ctx), strings.TrimPrefix(token, "@"))

		switch {
		case len(items) == 0:
			return files, nil
		case files == nil:
			return &sdk.AutocompleteSuggestions{Items: items, Prefix: token}, nil
		default:
			return &sdk.AutocompleteSuggestions{Items: slices.Concat(items, files.Items), Prefix: files.Prefix}, nil
		}
	}
}

func applyWithSkills(base applyFunc) applyFunc {
	return func(ctx sdk.Context, lines []string, line, col int, item sdk.AutocompleteItem, prefix string,
	) (sdk.AutocompleteCompletion, error) {
		if isSkillItem(item) {
			return applySkill(lines, line, col, item), nil
		}

		return base(ctx, lines, line, col, item, prefix)
	}
}

func skillsOf(ctx sdk.Context) []skillInfo {
	opts, err := ctx.GetSystemPromptOptions()
	if err != nil {
		return nil
	}

	skills := make([]skillInfo, 0, len(opts.Skills))
	for _, skill := range opts.Skills {
		skills = append(skills, skillInfo{Name: skill.Name, Description: skill.Description})
	}

	return skills
}
