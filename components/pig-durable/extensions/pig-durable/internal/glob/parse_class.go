package glob

import (
	"unicode"
)

// posixClasses are the [[:name:]] classes.
func posixClasses() map[string]func(rune) bool {
	return map[string]func(rune) bool{
		"alnum": func(r rune) bool { return unicode.IsLetter(r) || unicode.IsDigit(r) },
		"alpha": unicode.IsLetter, "digit": unicode.IsDigit, "lower": unicode.IsLower, "upper": unicode.IsUpper,
		"space": unicode.IsSpace, "punct": unicode.IsPunct,
		"word":   func(r rune) bool { return r == '_' || unicode.IsLetter(r) || unicode.IsDigit(r) },
		"xdigit": func(r rune) bool { return unicode.IsDigit(r) || (r >= 'a' && r <= 'f') || (r >= 'A' && r <= 'F') },
	}
}

// class parses a [...] class at pos; false when it is unclosed, and it is literal text.
//
//nolint:ireturn // the parser builds a tree of node implementations
func (p *parser) class() (node, bool) {
	i := p.pos + 1
	c := class{}

	if i < len(p.src) && (p.src[i] == '!' || p.src[i] == '^') {
		c.negated = true
		i++
	}

	first := true

	for i < len(p.src) {
		r := p.src[i]
		if r == ']' && !first {
			p.pos = i + 1

			return c, true
		}

		first = false

		if width := p.posixClass(&c, i); width > 0 {
			i += width

			continue
		}

		i = p.classRange(&c, i)
	}

	return nil, false
}

func (p *parser) classRange(c *class, i int) int {
	r := p.src[i]
	if r == '\\' && i+1 < len(p.src) {
		i++
		r = p.src[i]
	}

	if i+2 < len(p.src) && p.src[i+1] == '-' && p.src[i+2] != ']' {
		c.ranges = append(c.ranges, runeRange{r, p.src[i+2]})

		return i + classRangeWidth
	}

	c.ranges = append(c.ranges, runeRange{r, r})

	return i + 1
}

func (p *parser) posixClass(c *class, i int) int {
	if p.src[i] != '[' || i+1 >= len(p.src) || p.src[i+1] != ':' {
		return 0
	}

	name, width, ok := posixName(p.src[i:])
	if !ok {
		return 0
	}

	fn := posixClasses()[name]
	for r := range rune(latinLimit) {
		if fn(r) {
			c.ranges = append(c.ranges, runeRange{r, r})
		}
	}

	return width
}

// posixName reads `[:name:]` at the start of src and returns its name and rune width.
func posixName(src []rune) (string, int, bool) {
	for end := 2; end+1 < len(src); end++ {
		if src[end] == ':' && src[end+1] == ']' {
			name := string(src[2:end])
			_, ok := posixClasses()[name]

			return name, end + posixOpenWidth, ok
		}
	}

	return "", 0, false
}
