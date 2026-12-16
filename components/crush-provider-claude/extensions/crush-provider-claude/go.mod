module github.com/8-six/pig-crush/extensions/crush-provider-claude

go 1.26.0

require github.com/Pi-in-Go/PiG/extensions/sdk v0.9.5

require (
	github.com/8-six/pig-crush/extensions/crush-shared v0.0.0-00010101000000-000000000000
	golang.org/x/text v0.43.0
)

replace github.com/8-six/pig-crush/extensions/crush-shared => ../../../crush-shared
