package delivery

import "strings"

// PodLog is the newest lines one pod of a service writes, read as the
// caller (cold test 13 C16: a temporary environment and a service are tried
// from the dashboard, never only through kubectl). Why says why its lines
// could not be read.
type PodLog struct {
	Pod   string   `json:"pod" doc:"The pod's name"`
	Lines []string `json:"lines" doc:"Its newest lines, oldest first"`
	Why   string   `json:"why,omitempty" doc:"Why its lines could not be read"`
}

// LogTail is how many lines a log read keeps per pod when none is asked;
// MaxLogTail is the most it keeps.
const (
	LogTail    = 100
	MaxLogTail = 1000
)

// LogLines is raw split into lines, the trailing newline dropped.
func LogLines(raw string) []string {
	raw = strings.TrimRight(raw, "\n")
	if raw == "" {
		return []string{}
	}
	return strings.Split(raw, "\n")
}
