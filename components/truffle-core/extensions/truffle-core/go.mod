module github.com/8-six/truffle/extensions/truffle-core

go 1.26.0

require github.com/Pi-in-Go/PiG/extensions/sdk v0.9.5

require (
	github.com/8-six/truffle/extensions/pig-kit v0.0.0-00010101000000-000000000000
	mvdan.cc/sh/v3 v3.13.1
)

replace github.com/8-six/truffle/extensions/pig-kit => ../../../pig-kit
