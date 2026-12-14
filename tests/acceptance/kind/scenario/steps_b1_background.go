package main

import (
	"context"
	"errors"
)

// backgroundStep starts a process that runs until the scenario ends, or
// until a `stop: NAME` action when it has a name (a dashboard on the
// runner, a watcher); its stdout and stderr are written to log when given,
// dropped otherwise. The action's dir, env, as and cluster apply to it.
//
//	background: {name: dash, argv: ["${PACTO}", dashboard, --port, "18541"], log: ${WORK}/dashboard.log}
//	dir: ${WORK}
//	...
//	stop: dash
type backgroundStep struct {
	Name string   `yaml:"name,omitempty"`
	Argv []string `yaml:"argv"`
	Log  string   `yaml:"log,omitempty"`
}

func init() { register("background", func() Typed { return &backgroundStep{} }) }

func (b *backgroundStep) Validate() []error {
	if len(b.Argv) == 0 {
		return []error{errors.New("background needs argv")}
	}
	return nil
}

func (b *backgroundStep) Run(ctx context.Context, r *Runner, s *scope, a Action) error {
	f, err := s.expandAll([]string{b.Name, b.Log})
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
	return nil
}
