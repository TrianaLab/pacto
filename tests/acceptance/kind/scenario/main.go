// Command scenario runs a declarative kind scenario (Lane N): a YAML file
// under tests/acceptance/kind/scenarios names the profile it installs, the
// blocks it publishes, the requests and operations it makes through the
// pacto CLI, kubectl and the dashboard API, what it expects with timeouts
// and budgets, the failures it injects and the cleanup it asserts.
//
//	go run ./tests/acceptance/kind/scenario run [-report FILE] FILE
//	go run ./tests/acceptance/kind/scenario validate FILE...
//
// run executes one scenario and writes its JSON report (default
// $RUNNER_TEMP/diagnostics/<name>/scenario-report.json, or under the temp
// directory); every failure names the scenario, the phase and step, the
// action, the step's context and the expectation. validate loads and checks
// files without running anything. Exit status: 0 pass, 1 a check failed, 75
// the environment broke (an infrastructure harness step), 2 usage.
package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"os/signal"
	"path/filepath"
	"syscall"
)

var exit = os.Exit

func main() { exit(cli(os.Args[1:], os.Stdout, os.Stderr)) }

func cli(args []string, stdout, stderr io.Writer) int {
	if len(args) == 0 {
		_, _ = fmt.Fprintln(stderr, "usage: scenario run [-report FILE] FILE | scenario validate FILE...")
		return 2
	}
	switch args[0] {
	case "validate":
		return validate(args[1:], stdout, stderr)
	case "run":
		fs := flag.NewFlagSet("run", flag.ContinueOnError)
		fs.SetOutput(stderr)
		report := fs.String("report", "", "where the JSON report goes")
		if fs.Parse(args[1:]) != nil || fs.NArg() != 1 {
			_, _ = fmt.Fprintln(stderr, "usage: scenario run [-report FILE] FILE")
			return 2
		}
		ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
		defer stop()
		return run(ctx, fs.Arg(0), *report, osCommander{console: stdout}, stdout, stderr)
	}
	_, _ = fmt.Fprintf(stderr, "unknown command %q\n", args[0])
	return 2
}

func validate(files []string, stdout, stderr io.Writer) int {
	rc := 0
	for _, f := range files {
		if _, err := Load(f); err != nil {
			_, _ = fmt.Fprintln(stderr, err)
			rc = 1
			continue
		}
		_, _ = fmt.Fprintf(stdout, "ok %s\n", f)
	}
	return rc
}

// run loads and runs one scenario and writes its report.
func run(ctx context.Context, file, report string, cmd Commander, stdout, stderr io.Writer) int {
	sc, err := Load(file)
	if err != nil {
		_, _ = fmt.Fprintln(stderr, err)
		return 2
	}
	root, err := repoRoot(file)
	if err != nil {
		_, _ = fmt.Fprintln(stderr, err)
		return 2
	}
	r := newRunner(sc, cmd, stdout, root)
	runErr := r.Run(ctx)
	if report == "" {
		base := os.Getenv("RUNNER_TEMP")
		if base == "" {
			base = os.TempDir()
		}
		report = filepath.Join(base, "diagnostics", sc.Name, "scenario-report.json")
	}
	if err := r.writeReport(report); err != nil {
		_, _ = fmt.Fprintf(stderr, "writing the report %s: %v\n", report, err)
	} else {
		_, _ = fmt.Fprintf(stdout, "report: %s\n", report)
	}
	var f *Failure
	switch {
	case runErr == nil:
		return 0
	case errors.As(runErr, &f) && f.Infra:
		_, _ = fmt.Fprintf(stdout, "  INFRASTRUCTURE FAILED: %s\n", f.Got)
		return 75
	}
	return 1
}

// repoRoot is the directory above the scenario file holding go.mod.
func repoRoot(file string) (string, error) {
	dir, err := filepath.Abs(filepath.Dir(file))
	if err != nil {
		return "", err
	}
	for {
		if _, err := os.Stat(filepath.Join(dir, "go.mod")); err == nil {
			return dir, nil
		}
		parent := filepath.Dir(dir)
		if parent == dir {
			return "", fmt.Errorf("no go.mod above %s", file)
		}
		dir = parent
	}
}
