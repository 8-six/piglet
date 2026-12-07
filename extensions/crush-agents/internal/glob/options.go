package glob

// Options mirror the picomatch options that change matching.
type Options struct {
	// Bash makes `*` match `/` too, as picomatch's `bash: true` does. Shell command patterns use it.
	Bash bool
	// Dot lets `*`, `?` and `**` match a leading `.` of a path segment.
	Dot bool
	// NoCase compares letters without case.
	NoCase bool
}

// Command is the option set used for shell command patterns: stars cross `/`, dots are ordinary.
//
//nolint:gochecknoglobals // Existing callers use this configurable option set.
var Command = Options{Bash: true, Dot: true}

// Path is the option set used for file path patterns: picomatch defaults.
//
//nolint:gochecknoglobals // Existing callers use this configurable option set.
var Path = Options{}
