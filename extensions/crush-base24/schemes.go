package crushbase24

import (
	"cmp"
	"embed"
	"fmt"
	"path"
	"slices"
	"strings"

	"gopkg.in/yaml.v3"
)

//go:embed schemes/*.yaml
var schemes embed.FS

// Themes parses every embedded scheme, sorted by name. A scheme that does not parse is skipped and reported.
func Themes() ([]Theme, []error) {
	files, err := schemes.ReadDir("schemes")
	if err != nil {
		return nil, []error{fmt.Errorf("read embedded schemes: %w", err)}
	}

	var (
		themes []Theme
		errs   []error
	)

	for _, file := range files {
		stem := strings.TrimSuffix(file.Name(), path.Ext(file.Name()))

		data, err := schemes.ReadFile("schemes/" + file.Name())
		if err != nil {
			errs = append(errs, fmt.Errorf("read scheme %s: %w", stem, err))

			continue
		}

		var raw scheme

		err = yaml.Unmarshal(data, &raw)
		if err != nil {
			errs = append(errs, fmt.Errorf("parse scheme %s: %w", stem, err))

			continue
		}

		theme, err := build(stem, raw)
		if err != nil {
			errs = append(errs, fmt.Errorf("scheme %s: %w", stem, err))

			continue
		}

		themes = append(themes, theme)
	}

	slices.SortFunc(themes, func(a, b Theme) int {
		return cmp.Or(strings.Compare(strings.ToLower(a.Name), strings.ToLower(b.Name)), strings.Compare(a.ID, b.ID))
	})

	return themes, errs
}
