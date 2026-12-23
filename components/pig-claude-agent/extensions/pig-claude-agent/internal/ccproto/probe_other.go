//go:build !unix

package ccproto

import "os/exec"

// killGroup does nothing here: the end of the context kills cmd alone.
func killGroup(*exec.Cmd) {}
