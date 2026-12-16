module github.com/8-six/truffle/extensions/pig-background

go 1.26.0

require (
	github.com/8-six/truffle/extensions/pig-kit v0.0.0-00010101000000-000000000000
	github.com/Pi-in-Go/PiG/extensions/sdk v0.9.5
)

replace github.com/8-six/truffle/extensions/pig-kit => ../../../pig-kit
