package main

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"time"
)

// What the typed steps that replaced the bash toolbox (lib.sh,
// idp-catalog-lib.sh, delivery-lib.sh) share: running a tool, the
// infrastructure retry and a list of commands each with its claim.

// runIn runs argv (already expanded) in dir with the scope's environment
// plus env.
func (r *Runner) runIn(ctx context.Context, s *scope, dir string, env []string, stdin string, argv ...string) Result {
	return r.cmd.Run(ctx, Cmd{Argv: argv, Env: append(s.environ(), env...), Dir: dir, Stdin: stdin})
}

// infra runs an infrastructure step (a cluster created, an image pulled or
// loaded, a third-party install or rollout) up to three times, 10s then 20s
// apart, as lib.sh infra did. When it never works it prints the
// INFRASTRUCTURE FAILED line scripts/ci/kind-run.sh reads and the claim is
// an infrastructure one: the run exits 75.
func (r *Runner) infra(ctx context.Context, desc string, try func() Result) error {
	var res Result
	for i := 1; ; i++ {
		if res = try(); res.ok() {
			return nil
		}
		if i == 3 {
			break
		}
		r.printf("  infra: %s failed (attempt %d of 3); retrying in %ds\n", desc, i, i*10)
		if err := r.sleep(ctx, time.Duration(i*10)*time.Second); err != nil {
			return err
		}
	}
	r.printf("  INFRASTRUCTURE FAILED: %s (3 attempts)\n", desc)
	return &claim{what: desc + " works within 3 attempts", got: tail(res.combined(), 2000), infra: true}
}

// op is one command of a typed step and the claim it makes.
type op struct {
	argv  []string
	stdin string
	what  string // the claim, when it does not hold
	// infra makes it an infrastructure step of that description (infra).
	infra string
	// wait retries it every 3s for that long, until it holds.
	wait time.Duration
	// holds reads its result (default: exit 0).
	holds func(Result) bool
}

// ops runs each op in turn and stops at the first that does not hold.
func (r *Runner) ops(ctx context.Context, s *scope, list []op) error {
	for _, o := range list {
		if err := r.op(ctx, s, o); err != nil {
			return err
		}
	}
	return nil
}

func (r *Runner) op(ctx context.Context, s *scope, o op) error {
	try := func() Result { return r.runIn(ctx, s, "", nil, o.stdin, o.argv...) }
	holds := o.holds
	if holds == nil {
		holds = Result.ok
	}
	switch {
	case o.infra != "":
		return r.infra(ctx, o.infra, try)
	case o.wait > 0:
		return r.poll(ctx, o.wait, 3*time.Second, o.what, func() (bool, string, error) {
			res := try()
			return holds(res), res.combined(), nil
		})
	}
	if res := try(); !holds(res) {
		return fail("%s", res.combined(), o.what)
	}
	return nil
}

// regEnv is the environment the reg wrapper gave a tool: the forwarded
// registry as a plain-HTTP proxy, so it reaches the registry as the host
// the cluster reads.
func regEnv(s *scope) ([]string, error) {
	f, err := s.expandAll([]string{"${LREG}", "${REG_HOST}"})
	if err != nil {
		return nil, err
	}
	return []string{"HTTP_PROXY=http://" + f[0], "NO_PROXY=", "no_proxy=", "PACTO_INSECURE_REGISTRIES=" + f[1]}, nil
}

// libPin is an image lib.sh pins (NAME="repo:tag@digest"), so the runner
// and the bash scenarios run the same one while both exist.
// ponytail: read from lib.sh; the pins move here when the libs go.
func (r *Runner) libPin(name string) (string, error) {
	b, err := os.ReadFile(filepath.Join(r.kindDir, "lib.sh"))
	if err != nil {
		return "", err
	}
	m := regexp.MustCompile(`(?m)^` + regexp.QuoteMeta(name) + `="([^"]+)"`).FindSubmatch(b)
	if m == nil {
		return "", fmt.Errorf("lib.sh pins no image %s", name)
	}
	return string(m[1]), nil
}

// lines are the non-empty lines of out.
func lines(out string) []string {
	var keep []string
	for _, l := range strings.Split(out, "\n") {
		if l = strings.TrimSpace(l); l != "" {
			keep = append(keep, l)
		}
	}
	return keep
}

// orDefault is v, or def when v is the zero value.
func orDefault[T comparable](v, def T) T {
	var zero T
	if v == zero {
		return def
	}
	return v
}
