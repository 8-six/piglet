package keybinds

import "testing"

func TestOpensClassifiers(t *testing.T) {
	tests := []struct {
		name  string
		opens func(string) bool
		input string
		want  bool
	}{
		{"commands legacy ctrl+p", OpensCommands, "\x10", true},
		{"commands kitty ctrl+p", OpensCommands, "\x1b[112;5u", true},
		{"commands release", OpensCommands, "\x1b[112;5:3u", false},
		{"commands ctrl+shift+p", OpensCommands, "\x1b[112;6u", false},
		{"commands plain p", OpensCommands, "p", false},

		{"model legacy ctrl+l", OpensModel, "\x0c", true},
		{"model kitty ctrl+l", OpensModel, "\x1b[108;5u", true},
		{"model release", OpensModel, "\x1b[108;5:3u", false},
		{"model ctrl+shift+l", OpensModel, "\x1b[108;6u", false},
		{"model plain l", OpensModel, "l", false},

		{"settings ctrl+,", OpensSettings, "\x1b[44;5u", true},
		{"settings plain comma", OpensSettings, ",", false},
		{"settings ctrl+shift+,", OpensSettings, "\x1b[44;6u", false},

		{"context ctrl+shift+c lower", OpensContext, "\x1b[99;6u", true},
		{"context ctrl+shift+c upper", OpensContext, "\x1b[67;6u", true},
		{"context ctrl+c", OpensContext, "\x1b[99;5u", false},
		{"context legacy ctrl+c", OpensContext, "\x03", false},
		{"context plain c", OpensContext, "c", false},

		{"checkpoints ctrl+shift+k", OpensCheckpoints, "\x1b[107;6u", true},
		{"checkpoints ctrl+k", OpensCheckpoints, "\x1b[107;5u", false},

		{"agents ctrl+shift+a", OpensAgents, "\x1b[97;6u", true},
		{"agents ctrl+a", OpensAgents, "\x1b[97;5u", false},
		{"pruned ctrl+shift+r", OpensPruned, "\x1b[114;6u", true},
		{"pruned released", OpensPruned, "\x1b[114;6:3u", false},

		{"quota ctrl+shift+u", OpensQuota, "\x1b[117;6u", true},
		{"quota ctrl+u", OpensQuota, "\x1b[117;5u", false},

		{"sessions ctrl+shift+j", OpensSessions, "\x1b[106;6u", true},
		{"sessions ctrl+j", OpensSessions, "\x1b[106;5u", false},
		{"sessions plain j", OpensSessions, "j", false},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := tt.opens(tt.input); got != tt.want {
				t.Errorf("%q = %v, want %v", tt.input, got, tt.want)
			}
		})
	}
}

func TestOpens(t *testing.T) {
	tests := []struct {
		name          string
		input         string
		composerEmpty bool
		want          bool
	}{
		{"ctrl+/ with text", "\x1b[47;5u", false, true},
		{"question mark in an empty composer", "?", true, true},
		{"question mark typed into text", "?", false, false},
		{"legacy 0x1f is undo", "\x1f", true, false},
		{"release", "\x1b[47;5:3u", true, false},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := Opens(tt.input, tt.composerEmpty); got != tt.want {
				t.Errorf("Opens(%q, %v) = %v, want %v", tt.input, tt.composerEmpty, got, tt.want)
			}
		})
	}
}
