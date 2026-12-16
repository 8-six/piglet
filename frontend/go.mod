module github.com/8-six/pig-crush/frontend

go 1.26.0

require (
	charm.land/glamour/v2 v2.0.1
	github.com/8-six/pig-crush/extensions/crush v0.0.0-00010101000000-000000000000
	github.com/8-six/pig-crush/extensions/crush-agents v0.0.0-00010101000000-000000000000
	github.com/8-six/pig-crush/extensions/crush-bg-tasks v0.0.0-00010101000000-000000000000
	github.com/8-six/pig-crush/extensions/crush-shared v0.0.0-00010101000000-000000000000
	github.com/Pi-in-Go/PiG/extensions/sdk v0.9.5
	github.com/alecthomas/chroma/v2 v2.14.0
	github.com/aymanbagabas/go-udiff v0.4.1
	github.com/charmbracelet/x/ansi v0.11.7
	github.com/charmbracelet/x/term v0.2.2
	github.com/rivo/uniseg v0.4.7
)

require (
	charm.land/lipgloss/v2 v2.0.4 // indirect
	github.com/aymerick/douceur v0.2.0 // indirect
	github.com/charmbracelet/colorprofile v0.4.3 // indirect
	github.com/charmbracelet/ultraviolet v0.0.0-20251205161215-1948445e3318 // indirect
	github.com/charmbracelet/x/exp/slice v0.0.0-20250327172914-2fdc97757edf // indirect
	github.com/charmbracelet/x/termios v0.1.1 // indirect
	github.com/charmbracelet/x/windows v0.2.2 // indirect
	github.com/clipperhouse/displaywidth v0.11.0 // indirect
	github.com/clipperhouse/uax29/v2 v2.7.0 // indirect
	github.com/dlclark/regexp2 v1.11.0 // indirect
	github.com/gorilla/css v1.0.1 // indirect
	github.com/lucasb-eyer/go-colorful v1.4.0 // indirect
	github.com/mattn/go-runewidth v0.0.23 // indirect
	github.com/microcosm-cc/bluemonday v1.0.27 // indirect
	github.com/muesli/cancelreader v0.2.2 // indirect
	github.com/xo/terminfo v0.0.0-20220910002029-abceb7e1c41e // indirect
	github.com/yuin/goldmark v1.8.5 // indirect
	github.com/yuin/goldmark-emoji v1.0.5 // indirect
	golang.org/x/net v0.39.0 // indirect
	golang.org/x/sync v0.25.0 // indirect
	golang.org/x/sys v0.50.0 // indirect
	golang.org/x/text v0.44.0 // indirect
	gopkg.in/yaml.v3 v3.0.1 // indirect
	mvdan.cc/sh/v3 v3.13.1 // indirect
)

replace github.com/8-six/pig-crush/extensions/crush => ../extensions/crush

replace github.com/8-six/pig-crush/extensions/crush-agents => ../extensions/crush-agents

replace github.com/8-six/pig-crush/extensions/crush-bg-tasks => ../extensions/crush-bg-tasks

replace github.com/8-six/pig-crush/extensions/crush-shared => ../extensions/crush-shared
