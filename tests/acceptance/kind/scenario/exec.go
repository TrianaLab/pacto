package main

import (
	"bytes"
	"context"
	"errors"
	"io"
	"os/exec"
	"strings"
	"time"
)

// Cmd is one process the runner starts: argv, extra environment (after the
// scope's), a working directory and stdin. Stream copies its output to the
// console as it runs (harness lines, long installs).
type Cmd struct {
	Argv   []string
	Env    []string
	Dir    string
	Stdin  string
	Stream bool
}

// Result is what a process left: its stdout, its stderr and its exit status
// (-1 when it never ran or was killed by the run's deadline).
type Result struct {
	Stdout, Stderr string
	Exit           int
	Err            error
}

// ok reports a zero exit.
func (r Result) ok() bool { return r.Err == nil && r.Exit == 0 }

// combined is stdout and stderr as one text, then why the process did not
// run or was stopped (an exec refused with E2BIG writes no stderr).
func (r Result) combined() string {
	out := r.Stdout + r.Stderr
	if r.Err != nil {
		out += r.Err.Error()
	}
	return out
}

// Commander is every process boundary of the runner: unit tests replace it.
type Commander interface {
	Run(ctx context.Context, c Cmd) Result
	// Start runs a process in the background until stop is called.
	Start(c Cmd) (stop func(), err error)
}

// osCommander runs real processes.
type osCommander struct{ console io.Writer }

func (o osCommander) build(ctx context.Context, c Cmd) *exec.Cmd {
	cmd := exec.CommandContext(ctx, c.Argv[0], c.Argv[1:]...)
	cmd.Env = c.Env
	cmd.Dir = c.Dir
	cmd.Stdin = strings.NewReader(c.Stdin)
	// A background child a harness line leaves running (a port-forward)
	// may hold the output pipes: stop waiting for them once the process
	// itself exited.
	cmd.WaitDelay = 5 * time.Second
	return cmd
}

func (o osCommander) Run(ctx context.Context, c Cmd) Result {
	cmd := o.build(ctx, c)
	var stdout, stderr bytes.Buffer
	cmd.Stdout, cmd.Stderr = &stdout, &stderr
	if c.Stream {
		cmd.Stdout = io.MultiWriter(&stdout, o.console)
		cmd.Stderr = io.MultiWriter(&stderr, o.console)
	}
	err := cmd.Run()
	res := Result{Stdout: stdout.String(), Stderr: stderr.String()}
	var exit *exec.ExitError
	switch {
	case err == nil:
	case errors.As(err, &exit) && ctx.Err() == nil:
		res.Exit = exit.ExitCode()
	default:
		res.Exit, res.Err = -1, err
		if ctx.Err() != nil {
			res.Err = ctx.Err()
		}
	}
	return res
}

func (o osCommander) Start(c Cmd) (func(), error) {
	ctx, cancel := context.WithCancel(context.Background())
	cmd := o.build(ctx, c)
	if err := cmd.Start(); err != nil {
		cancel()
		return nil, err
	}
	return func() { cancel(); _ = cmd.Wait() }, nil
}
