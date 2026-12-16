module github.com/8-six/truffle/extensions/pig-claude-agent

go 1.26.0

require github.com/Pi-in-Go/PiG/extensions/sdk v0.9.5

require (
	github.com/8-six/truffle/extensions/pig-kit v0.0.0-00010101000000-000000000000
	golang.org/x/text v0.43.0
)

replace github.com/8-six/truffle/extensions/pig-kit => ../../../pig-kit
