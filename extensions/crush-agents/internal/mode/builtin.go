package mode

import (
	"embed"
	"fmt"
	"io/fs"
)

// Builtins parses the embedded modes. They are part of the binary, so a parse error is a bug.
func Builtins() []Mode {
	entries, err := fs.ReadDir(builtinFiles, "builtin")
	if err != nil {
		panic(err)
	}

	modes := make([]Mode, 0, len(entries))

	for _, entry := range entries {
		data, err := builtinFiles.ReadFile("builtin/" + entry.Name())
		if err != nil {
			panic(err)
		}

		m, err := Parse("built-in:"+entry.Name(), data)
		if err != nil {
			panic(fmt.Sprintf("crush-agents: built-in mode %s: %v", entry.Name(), err))
		}

		modes = append(modes, m)
	}

	return modes
}

// builtinFiles are the modes that exist without any user file, in `.mode` files (the format of the `.md` modes, named
// so that Markdown tools leave the frontmatter alone). A user file of the same name replaces one.
//
//go:embed builtin/*.mode
var builtinFiles embed.FS
