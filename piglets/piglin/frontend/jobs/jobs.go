// Package jobs is pig-durable's background jobs as the frontend reads them: their report and the end of their logs.
package jobs

import (
	"io"
	"os"
	"strings"
	"time"

	"github.com/8-six/piglin/extensions/pig-kit/termtext"
)

// Job is one background job. Times are Unix milliseconds; Ended is 0 while it runs.
type Job struct {
	ID      string `json:"id"`
	Command string `json:"command"`
	Log     string `json:"log"`
	Started int64  `json:"started"`
	Ended   int64  `json:"ended"`
	Exit    int    `json:"exit"` // -1 for a job that a signal ended
}

// Live reports whether the job still runs.
func (j Job) Live() bool { return j.Ended == 0 }

// Status is running, done, failed or stopped.
func (j Job) Status() string {
	switch {
	case j.Live():
		return "running"
	case j.Exit == 0:
		return "done"
	case j.Exit < 0:
		return "stopped"
	default:
		return "failed"
	}
}

// Elapsed is the time the job took, or has taken so far.
func (j Job) Elapsed(now time.Time) time.Duration {
	if !j.Live() {
		now = time.UnixMilli(j.Ended)
	}

	return max(now.Sub(time.UnixMilli(j.Started)), 0)
}

// Line is the command on one row.
func (j Job) Line() string { return strings.Join(strings.Fields(termtext.Plain(j.Command)), " ") }

// Running is how many of the jobs still run.
func Running(list []Job) int {
	n := 0

	for _, j := range list {
		if j.Live() {
			n++
		}
	}

	return n
}

const tailBytes = 16 << 10

// Tail is the last lines of the log at path, at most limit, as plain text; nil when it is empty or cannot be read.
func Tail(path string, limit int) []string {
	info, err := os.Lstat(path)
	if err != nil || !info.Mode().IsRegular() { // opening a pipe would block
		return nil
	}

	f, err := os.Open(path) //nolint:gosec // the log pig-durable wrote and names
	if err != nil {
		return nil
	}
	defer func() { _ = f.Close() }()

	from := max(info.Size()-tailBytes, 0)

	data, err := io.ReadAll(io.NewSectionReader(f, from, tailBytes))
	if err != nil {
		return nil
	}

	text := strings.TrimRight(termtext.Plain(strings.ReplaceAll(string(data), "\t", "    ")), "\n ")
	if text == "" {
		return nil
	}

	lines := strings.Split(text, "\n")
	if from > 0 && len(lines) > 1 { // the first one is cut
		lines = lines[1:]
	}

	return lines[max(len(lines)-limit, 0):]
}
