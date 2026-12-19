package main

import (
	"context"
	"errors"
	"regexp"
	"strings"
	"time"
)

// refusedStep is one attack and its refusal (security-attacks.sh refused):
// the request, a command (run or pacto, stdin on its standard input, with
// the action's as, cluster, dir and env) or an HTTP request, does not go
// through and its answer names one of Codes (an HTTP refusal reads
// "HTTP <status>"). An answer with a line ending in " unchanged" means the
// object existed already, so admission was never asked: a broken probe,
// failed at once. Timeout retries a refusal that names another code (a
// policy still propagating). A request that goes through fails at once,
// unless Undo names the command that removes what it created, so the next
// round is a create again. Absent are the effects that must not hold
// afterwards.
//
//	refused:
//	  run: [kubectl, --as=mallory, apply, -f, -]
//	  stdin: ...
//	  codes: [InstallerAccountRefused]
//	  undo: [kubectl, delete, ...]
//	  timeout: 90s
//	  absent: [{get: {kind: pod, name: x, namespace: ns}}]
type refusedStep struct {
	Command []string `yaml:"run,omitempty"`
	Pacto   []string `yaml:"pacto,omitempty"`
	HTTP    *HTTP    `yaml:"http,omitempty"`
	Stdin   string   `yaml:"stdin,omitempty"`
	Codes   []string `yaml:"codes"`
	Undo    []string `yaml:"undo,omitempty"`
	Timeout Duration `yaml:"timeout,omitempty"`
	Absent  []Check  `yaml:"absent,omitempty"`
}

func init() { register("refused", func() Typed { return &refusedStep{} }) }

var unchangedLine = regexp.MustCompile(`(?m) unchanged$`)

func (st *refusedStep) Validate() []error {
	var errs []error
	n := 0
	for _, set := range []bool{len(st.Command) > 0, len(st.Pacto) > 0, st.HTTP != nil} {
		if set {
			n++
		}
	}
	if n != 1 {
		errs = append(errs, errors.New("refused takes exactly one of run, pacto or http"))
	}
	if len(st.Codes) == 0 {
		errs = append(errs, errors.New("refused needs the codes a refusal names"))
	}
	for _, c := range st.Absent {
		errs = append(errs, validateCheck("absent", c)...)
	}
	return errs
}

func (st *refusedStep) Run(ctx context.Context, r *Runner, s *scope, a Action) error {
	codes, err := s.expandAll(st.Codes)
	if err != nil {
		return err
	}
	deadline := r.now().Add(time.Duration(st.Timeout))
	for {
		res, err := st.try(ctx, r, s, a)
		if err != nil {
			return err
		}
		out := res.combined()
		if unchangedLine.MatchString(out) {
			return fail("the probe's object did not exist yet, so admission was asked", out)
		}
		code := firstIn(out, codes)
		switch {
		case !res.ok() && code != "":
			r.printf("  refused: %s\n", code)
			return st.absent(ctx, r, s)
		case res.ok() && len(st.Undo) == 0:
			return fail("the request is refused naming one of %s", "it went through: "+out, strings.Join(codes, ", "))
		case res.ok():
			if err := st.undo(ctx, r, s, a); err != nil {
				return err
			}
		}
		if !r.now().Before(deadline) {
			return fail("the request is refused naming one of %s", out, strings.Join(codes, ", "))
		}
		if err := r.sleep(ctx, 3*time.Second); err != nil {
			return err
		}
	}
}

func (st *refusedStep) try(ctx context.Context, r *Runner, s *scope, a Action) (Result, error) {
	if st.HTTP != nil {
		return r.httpCall(ctx, s, st.HTTP)
	}
	argv := st.Command
	if len(st.Pacto) > 0 {
		argv = st.Pacto
	}
	c, err := r.command(ctx, s, argv, len(st.Pacto) > 0, a.As, a.Cluster, a.Dir, a.Env)
	if err != nil {
		return Result{}, err
	}
	if c.Stdin, err = s.Expand(st.Stdin); err != nil {
		return Result{}, err
	}
	return r.cmd.Run(ctx, c), nil
}

func (st *refusedStep) undo(ctx context.Context, r *Runner, s *scope, a Action) error {
	c, err := r.command(ctx, s, st.Undo, false, "", a.Cluster, "", nil)
	if err != nil {
		return err
	}
	if res := r.cmd.Run(ctx, c); !res.ok() {
		return fail("the undo %s succeeds", res.combined(), strings.Join(c.Argv, " "))
	}
	return nil
}

func (st *refusedStep) absent(ctx context.Context, r *Runner, s *scope) error {
	for i := range st.Absent {
		c := &st.Absent[i]
		if err := r.holds(ctx, s, Check{Not: c, Because: orDefault(c.Because, "the refused request left an effect")}); err != nil {
			return err
		}
	}
	return nil
}

// firstIn is the first of codes out contains, or "".
func firstIn(out string, codes []string) string {
	for _, c := range codes {
		if strings.Contains(out, c) {
			return c
		}
	}
	return ""
}
