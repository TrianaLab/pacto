package main

import (
	"bytes"
	"context"
	"errors"
	"os"
	"strings"
	"time"
)

// backgroundStep starts a process that runs until the scenario ends, or
// until a `stop: NAME` action when it has a name (a dashboard on the
// runner, a private Sigstore, a TLS front); its stdout and stderr are
// written to log when given, dropped otherwise. The action's dir, env, as
// and cluster apply to it. With envFile it waits (60s) for the file the
// process writes and saves each KEY=VALUE line of it; exports names those
// keys, so the scenario's references to them validate.
//
//	background: {name: dash, argv: ["${PACTO}", dashboard, --port, "18541"], log: ${WORK}/dashboard.log}
//	background: {name: sigstore, argv: [keylesssign, -serve, F], envFile: F, exports: [FULCIO_URL, TSA_URL]}
//	...
//	stop: dash
type backgroundStep struct {
	Name    string   `yaml:"name,omitempty"`
	Argv    []string `yaml:"argv"`
	Log     string   `yaml:"log,omitempty"`
	EnvFile string   `yaml:"envFile,omitempty"`
	Var     []string `yaml:"exports,omitempty"` // Var: the names validation reads as saved
}

func init() { register("background", func() Typed { return &backgroundStep{} }) }

func (b *backgroundStep) Validate() []error {
	if len(b.Argv) == 0 {
		return []error{errors.New("background needs argv")}
	}
	return nil
}

func (b *backgroundStep) Run(ctx context.Context, r *Runner, s *scope, a Action) error {
	f, err := s.expandAll([]string{b.Name, b.Log, b.EnvFile})
	if err != nil {
		return err
	}
	c, err := r.command(ctx, s, b.Argv, false, a.As, a.Cluster, a.Dir, a.Env)
	if err != nil {
		return err
	}
	if f[1] != "" {
		// The one redirection Commander.Start has no field for.
		c.Argv = append([]string{"sh", "-c", `exec "$0" "$@" >"$SCENARIO_LOG" 2>&1`}, c.Argv...)
		c.Env = append(c.Env, "SCENARIO_LOG="+f[1])
	}
	stop, err := r.cmd.Start(c)
	if err != nil {
		return err
	}
	r.keep(f[0], stop)
	if f[2] == "" {
		return nil
	}
	return r.poll(ctx, time.Minute, 3*time.Second, orDefault(f[0], b.Argv[0])+" writes "+f[2], func() (bool, string, error) {
		raw, err := os.ReadFile(f[2])
		if err != nil || len(bytes.TrimSpace(raw)) == 0 {
			return false, "nothing yet", nil
		}
		for _, l := range lines(string(raw)) {
			if k, v, ok := strings.Cut(l, "="); ok {
				s.saved[k] = v
			}
		}
		return true, "", nil
	})
}
