package main

import (
	"context"
	"errors"
	"strings"
	"testing"
)

// probeStep is a registered step the tests use: it echoes Say, expanded.
type probeStep struct {
	Say string `yaml:"say"`
}

func (p *probeStep) Run(_ context.Context, r *Runner, s *scope, _ Action) error {
	v, err := s.Expand(p.Say)
	if err != nil {
		return err
	}
	r.printf("  probe: %s\n", v)
	return nil
}

func (p *probeStep) Validate() []error {
	if p.Say == "" {
		return []error{errors.New("probe needs say")}
	}
	return nil
}

type otherStep struct{}

func (otherStep) Run(context.Context, *Runner, *scope, Action) error { return nil }

func init() {
	register("probe", func() Typed { return &probeStep{} })
	register("other", func() Typed { return otherStep{} })
}

func TestRegisteredStep(t *testing.T) {
	tr, msg := outcome(t, "      - probe: {say: \"hi ${SCENARIO}\"}\n        because: it says hi\n      - other: {}\n", &fake{})
	if msg != "" || !strings.Contains(tr.out.String(), "probe: hi t") {
		t.Fatalf("%s %s", msg, tr.out.String())
	}
	dir := t.TempDir()
	for name, tc := range map[string]struct{ actions, want string }{
		"two kinds":     {"      - probe: {say: x}\n        other: {}\n", "exactly one kind, this one has probe and other"},
		"step and pass": {"      - probe: {say: x}\n        pass: y\n", "exactly one kind, this one has 2"},
		"step field":    {"      - probe: {say: x, loud: true}\n", "probe: yaml: unmarshal errors"},
		"action field":  {"      - probe: {say: x}\n        nope: 1\n", "field nope not found in type main.Action"},
		"nested field":  {"      - get: {kind: x, nope: 1}\n", "field nope not found"},
		"not a mapping": {"      - just-a-string\n", "an action is a mapping"},
		"validator":     {"      - probe: {say: ''}\n", "probe needs say"},
	} {
		t.Run(name, func(t *testing.T) {
			_, err := Load(writeScenario(t, dir, "s.yaml", steps(tc.actions)))
			if err == nil || !strings.Contains(err.Error(), tc.want) {
				t.Fatalf("Load: %v, want %q", err, tc.want)
			}
		})
	}
	if fl := newRawRunner(t, steps("      - probe: {say: '${NOPE}'}\n"), &fake{}, nil).failure(t); fl == nil || !strings.Contains(fl.Error(), "action=0:probe") {
		t.Fatalf("a typed step's failure names its kind: %v", fl)
	}
	defer func() {
		if recover() == nil {
			t.Error("a second registration of a kind did not panic")
		}
	}()
	register("probe", func() Typed { return &probeStep{} })
}
