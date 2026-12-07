package chat

import (
	"fmt"
	"reflect"
	"slices"
	"strconv"
	"strings"

	"github.com/charmbracelet/x/ansi"

	"github.com/8-six/pig-crush/frontend/style"
)

type argumentNode struct {
	key      string
	value    string
	children []argumentNode
	more     int
}

// argumentRows draws arguments independently of the tool's output card.
func argumentRows(tool string, args map[string]any, width int, fg painter) []string {
	nodes := argumentChildren(reflect.ValueOf(args), tool, 0)

	var (
		rows []string
		draw func([]argumentNode, string)
	)

	draw = func(nodes []argumentNode, indent string) {
		for i, node := range nodes {
			last := i == len(nodes)-1

			branch, next := style.TreeBranch, style.TreeRail
			if last {
				branch, next = style.TreeEnd, "   "
			}

			prefix := indent + branch

			row := fg(style.FgMoreSubtle, prefix+node.key)
			if node.value != "" {
				row += fg(style.FgMoreSubtle, ": ") + fg(style.FgBase, node.value)
			}

			rows = append(rows, ansi.Truncate(row, max(0, width), style.Ellipsis))

			if node.more > 0 {
				note := indent + next + fmt.Sprintf(style.Ellipsis+" (%d more lines)", node.more)
				rows = append(rows, fg(style.FgMoreSubtle, ansi.Truncate(note, max(0, width), style.Ellipsis)))
			}

			draw(node.children, indent+next)
		}
	}
	draw(nodes, "")

	return rows
}

// The depth bound also keeps cyclic or unexpectedly deep SDK values from blocking rendering.
const argumentDepth = 64

func argumentChildren(value reflect.Value, tool string, depth int) []argumentNode {
	if depth >= argumentDepth {
		return []argumentNode{{key: style.Ellipsis}}
	}

	value = argumentIndirect(value)
	if !value.IsValid() {
		return nil
	}

	var nodes []argumentNode

	switch value.Kind() { //nolint:exhaustive // All other kinds are scalars or have no children.
	case reflect.Map:
		if value.Type().Key().Kind() != reflect.String {
			return nil
		}

		keys := value.MapKeys()
		slices.SortFunc(keys, func(a, b reflect.Value) int {
			return argumentKeyCompare(tool, a.String(), b.String())
		})

		for _, key := range keys {
			if node, ok := argumentValue(key.String(), value.MapIndex(key), tool, depth+1); ok {
				nodes = append(nodes, node)
			}
		}
	case reflect.Array, reflect.Slice:
		return argumentItems(value, tool, depth)
	default:
	}

	return nodes
}

func argumentItems(value reflect.Value, tool string, depth int) []argumentNode {
	var nodes []argumentNode

	for i := range value.Len() {
		if node, ok := argumentValue(strconv.Itoa(i+1), value.Index(i), tool, depth+1); ok {
			nodes = append(nodes, node)
		}
	}

	return nodes
}

func argumentValue(key string, value reflect.Value, tool string, depth int) (argumentNode, bool) {
	value = argumentIndirect(value)
	if !value.IsValid() {
		return argumentNode{}, false
	}

	node := argumentNode{key: key}

	switch value.Kind() { //nolint:exhaustive // All other kinds are scalars or have no children.
	case reflect.Map, reflect.Slice, reflect.Array:
		node.children = argumentChildren(value, tool, depth)

		return node, len(node.children) > 0
	case reflect.String:
		text := strings.ReplaceAll(value.String(), "\r\n", "\n")
		if text == "" {
			return argumentNode{}, false
		}

		lines := strings.Split(text, "\n")
		node.value = strings.ReplaceAll(lines[0], "\t", "    ")
		node.more = len(lines) - 1
	default:
		if !value.CanInterface() {
			return argumentNode{}, false
		}

		node.value = fmt.Sprint(value.Interface())
	}

	return node, true
}

func argumentIndirect(value reflect.Value) reflect.Value {
	for i := 0; value.IsValid() && (value.Kind() == reflect.Interface || value.Kind() == reflect.Pointer); i++ {
		if i >= argumentDepth || value.IsNil() {
			return reflect.Value{}
		}

		value = value.Elem()
	}

	return value
}

func argumentKeyCompare(tool, a, b string) int {
	var order []string

	switch tool {
	case "ask":
		order = []string{"questions", "header", "question", "options", "label", "description", "preview"}
	case toolTodo:
		order = []string{"todos", "content", "activeForm", "status"}
	case toolAgent, toolLegacyAgent, "crush_agent_status", "crush_agent_steer", "crush_agent_stop":
		order = []string{"action", "mode", "id"}
	default:
		order = mainArguments
	}

	ai, bi := slices.Index(order, a), slices.Index(order, b)
	if ai < 0 {
		ai = len(order)
	}

	if bi < 0 {
		bi = len(order)
	}

	if ai != bi {
		return ai - bi
	}

	return strings.Compare(a, b)
}
