module github.com/8-six/truffle/extensions/pig-durable

go 1.26.0

require (
	github.com/8-six/truffle/extensions/pig-kit v0.0.0-00010101000000-000000000000
	github.com/Pi-in-Go/PiG/extensions/sdk v0.9.5
	golang.org/x/sys v0.50.0
	gopkg.in/yaml.v3 v3.0.1
	mvdan.cc/sh/v3 v3.13.1
)

replace github.com/8-six/truffle/extensions/pig-kit => ../../../pig-kit
