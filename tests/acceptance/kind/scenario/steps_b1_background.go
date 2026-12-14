package main

import (
	"context"
	"errors"
)

// backgroundStep starts a process that runs until the scenario ends (a
// dashboard on the runner), its stdout and stderr written to log; the
// action's dir, env, as and cluster apply to it.
//
//	background: {argv: ["${PACTO}", dashboard, --port, "18541"], log: ${WORK}/dashboard.log}
//	dir: ${WORK}
type backgroundStep struct {
	Argv []string `yaml:"argv"`
	Log  string   `yaml:"log"`
}

func init() { register("background", func() Typed { return &backgroundStep{} }) }

func (b *backgroundStep) Validate() []error {
	if len(b.Argv) == 0 || b.Log == "" {
		return []error{errors.New("background needs argv and log")}
	}
	return nil
}

func (b *backgroundStep) Run(ctx context.Context, r *Runner, s *scope, a Action) error {
	log, err := s.Expand(b.Log)
	if err != nil {
		return err
	}
	c, err := r.command(ctx, s, b.Argv, false, a.As, a.Cluster, a.Dir, a.Env)
	if err != nil {
		return err
	}
	// The one redirection Commander.Start has no field for.
	c.Argv = append([]string{"sh", "-c", `exec "$0" "$@" >"$SCENARIO_LOG" 2>&1`}, c.Argv...)
	c.Env = append(c.Env, "SCENARIO_LOG="+log)
	stop, err := r.cmd.Start(c)
	if err != nil {
		return err
	}
	r.stops = append(r.stops, stop)
	return nil
}
