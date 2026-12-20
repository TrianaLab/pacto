package main

import (
	"bytes"
	"context"
	"os"
	"strings"
	"testing"
	"time"
)

func TestOSCommanderRun(t *testing.T) {
	var console bytes.Buffer
	o := osCommander{console: &console}
	ctx := context.Background()
	env := os.Environ()

	res := o.Run(ctx, Cmd{Argv: []string{"sh", "-c", "read x; echo out:$x; echo err >&2; echo $FOO"}, Env: append(env, "FOO=bar"), Stdin: "in\n"})
	if !res.ok() || res.Stdout != "out:in\nbar\n" || res.Stderr != "err\n" || res.combined() != "out:in\nbar\nerr\n" {
		t.Errorf("run %+v", res)
	}
	res = o.Run(ctx, Cmd{Argv: []string{"sh", "-c", "pwd; echo streamed; exit 3"}, Env: env, Dir: os.TempDir(), Stream: true})
	if res.Exit != 3 || res.Err != nil || res.ok() || !strings.Contains(console.String(), "streamed") {
		t.Errorf("exit %+v console %q", res, console.String())
	}
	if (Result{Stdout: "x"}).combined() != "x" {
		t.Error("combined with no stderr")
	}
	res = o.Run(ctx, Cmd{Argv: []string{"/nonexistent/binary"}, Env: env})
	if res.Exit != -1 || res.Err == nil {
		t.Errorf("missing binary %+v", res)
	}
	short, cancel := context.WithTimeout(ctx, 50*time.Millisecond)
	defer cancel()
	res = o.Run(short, Cmd{Argv: []string{"sleep", "5"}, Env: env})
	if res.Exit != -1 || res.Err != context.DeadlineExceeded {
		t.Errorf("deadline %+v", res)
	}
}

func TestOSCommanderStart(t *testing.T) {
	o := osCommander{}
	stop, err := o.Start(Cmd{Argv: []string{"sleep", "30"}, Env: os.Environ()})
	if err != nil {
		t.Fatal(err)
	}
	done := make(chan struct{})
	go func() { stop(); close(done) }()
	select {
	case <-done:
	case <-time.After(10 * time.Second):
		t.Fatal("stop did not stop the process")
	}
	if _, err := o.Start(Cmd{Argv: []string{"/nonexistent/binary"}}); err == nil {
		t.Fatal("Start of a missing binary succeeded")
	}
}
