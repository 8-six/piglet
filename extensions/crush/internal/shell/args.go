package shell

import (
	"slices"
	"strconv"
	"strings"
)

// sedView reads sed -n 'A,Bp' file (and 'Ap') as a view of lines A to B.
//
//nolint:cyclop // sed -n A,Bp has many ways to be something else
func sedView(args []string) (string, bool) {
	var (
		quiet  bool
		script string
		files  []string
	)

	for _, a := range args {
		switch {
		case a == "-n":
			quiet = true
		case strings.HasPrefix(a, "-"):
			return "", false
		case script == "":
			script = a
		default:
			files = append(files, a)
		}
	}

	if !quiet || len(files) != 1 || !strings.HasSuffix(script, "p") {
		return "", false
	}

	r := strings.TrimSuffix(script, "p")

	from, to, found := strings.Cut(r, ",")
	if !isNum(from) || found && !isNum(to) && to != "$" {
		return "", false
	}

	if !found {
		return files[0] + ":" + from, true
	}

	if to == "$" {
		return files[0] + ":" + from + "-end", true
	}

	return files[0] + ":" + from + "-" + to, true
}

// grepStep describes a grep or rg command: its pattern and where it searches.
func grepStep(args []string) Step {
	var (
		pat          string
		where, globs []string
	)

	for i := 1; i < len(args); i++ {
		a := args[i]

		switch {
		case strings.HasPrefix(a, "--include="):
			globs = append(globs, strings.TrimPrefix(a, "--include="))
		case (a == "-g" || a == "--glob" || a == "-e") && i+1 < len(args):
			if a == "-e" {
				pat = args[i+1]
			} else {
				globs = append(globs, args[i+1])
			}

			i++
		case strings.HasPrefix(a, "-"):
		case pat == "":
			pat = a
		default:
			where = append(where, a)
		}
	}

	d := quote(pat)

	if in := slices.Concat(globs, where); len(in) > 0 {
		d += " in " + strings.Join(in, ", ")
	}

	return Step{Kind: KindGrep, Detail: d}
}

// operands are args without the command name and its flags (and the count of -n or -c).
func operands(args []string) []string {
	var out []string

	for i := 0; i < len(args); i++ {
		switch a := args[i]; {
		case a == "-n" || a == "-c":
			i++ // head and tail take a count
		case !strings.HasPrefix(a, "-"):
			out = append(out, a)
		default:
		}
	}

	return out
}

// firstOperand is the first operand, or "".
func firstOperand(args []string) string {
	if o := operands(args); len(o) > 0 {
		return o[0]
	}

	return ""
}

// lineCount counts content's lines: "12 lines".
func lineCount(content string) string {
	n := strings.Count(content, "\n") + 1

	if content == "" {
		n = 0
	}

	if n == 1 {
		return "1 line"
	}

	return strconv.Itoa(n) + " lines"
}

// quote wraps s in double quotes for a step detail.
func quote(s string) string { return `"` + s + `"` }

// isNum reports whether s is a plain integer.
func isNum(s string) bool {
	_, err := strconv.Atoi(s)

	return err == nil && s != ""
}
