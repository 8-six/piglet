package page

import (
	"strconv"
	"strings"

	"github.com/8-six/piglin/extensions/pig-openrouter/internal/routing"
)

const priceHelp = "USD per million tokens. What costs more is left out."

func priceOf(row int, price *routing.MaxPrice) *float64 {
	switch {
	case price == nil:
		return nil
	case row == rulePrompt:
		return price.Prompt
	default:
		return price.Completion
	}
}

func (p *Page) typing(row int) bool { return p.editing != nil && p.at[tabRouting] == row }

func (p *Page) priceWord(row int, price *routing.MaxPrice) string {
	if p.typing(row) {
		return "$" + *p.editing
	}

	limit := priceOf(row, price)
	if limit == nil {
		return "any"
	}

	return "$" + strconv.FormatFloat(*limit, 'f', -1, 64)
}

func setPrice(r *routing.Rule, row int, limit *float64) {
	price := routing.MaxPrice{}
	if r.MaxPrice != nil {
		price = *r.MaxPrice
	}

	if row == rulePrompt {
		price.Prompt = limit
	} else {
		price.Completion = limit
	}

	r.MaxPrice = &price
	if price.Prompt == nil && price.Completion == nil &&
		len(price.Image)+len(price.Audio)+len(price.Request) == 0 {
		r.MaxPrice = nil
	}
}

func (p *Page) startPrice(limit *float64) {
	text := ""
	if limit != nil {
		text = strconv.FormatFloat(*limit, 'f', -1, 64)
	}

	p.editing = &text
}

func (p *Page) editPrice(key Key, typed string) {
	switch key { //nolint:exhaustive // the others do nothing in the field
	case Escape:
		p.editing = nil
	case Backspace:
		if n := len(*p.editing); n > 0 {
			*p.editing = (*p.editing)[:n-1]
		}
	case Text:
		p.typePrice(typed)
	case Enter:
		row, text := p.at[tabRouting], *p.editing
		if text == "" {
			p.editing = nil
			p.clear(row)

			return
		}

		limit, err := strconv.ParseFloat(text, 64)
		if err != nil {
			p.problem = badPrice

			return
		}

		p.editing = nil
		p.change(func(r *routing.Rule) { setPrice(r, row, &limit) })
	default:
	}
}

const badPrice = "Type a price such as 0.5."

func (p *Page) typePrice(typed string) {
	const most = 10 // cells, more than any price needs

	next := *p.editing + strings.TrimSpace(typed)
	_, err := strconv.ParseFloat(next+"0", 64)

	if err != nil || strings.Trim(next, "0123456789.") != "" || len(next) > most {
		p.problem = badPrice

		return
	}

	*p.editing = next
}
