// Command agenteval measures how well a blind agent completes IDP tasks
// through MCP alone (#625). See README.md.
package main

import (
	"flag"
	"fmt"
	"os"
)

func main() {
	tasks := flag.String("tasks", "tests/acceptance/kind/agenteval/tasks.yaml", "the task set")
	baseline := flag.String("baseline", "tests/acceptance/kind/agenteval/baseline.json", "the committed baseline")
	check := flag.Bool("check", false, "validate the task set and the baseline, then exit")
	flag.Parse()
	if err := run(*tasks, *baseline, *check); err != nil {
		fmt.Fprintln(os.Stderr, "agenteval:", err)
		os.Exit(2)
	}
}

// run loads the task set and the baseline. P4 adds the measured run; until
// then only -check is served.
func run(tasks, baseline string, check bool) error {
	ts, err := LoadTaskSet(tasks)
	if err != nil {
		return err
	}
	if _, err := LoadBaseline(baseline); err != nil {
		return err
	}
	if !check {
		return fmt.Errorf("only -check is served") // TODO(515-S12 P4): the runner command
	}
	fmt.Printf("task set v%d: %d tasks, model %s, effort %s\n", ts.Version, len(ts.Tasks), ts.Model, ts.Effort)
	return nil
}
