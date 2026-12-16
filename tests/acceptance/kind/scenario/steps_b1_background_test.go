package main

import (
	"errors"
	"strings"
	"testing"
)

func TestBackground(t *testing.T) {
	f := &fake{}
	tr, msg := outcome(t, "      - background: {argv: [pacto, dashboard, --port, '1'], log: '${WORK}/d.log'}\n        dir: ${WORK}/d\n", f)
	if msg != "" {
		t.Fatal(msg)
	}
	c := f.started[0]
	if got := strings.Join(c.Argv, " "); got != `sh -c exec "$0" "$@" >"$SCENARIO_LOG" 2>&1 pacto dashboard --port 1` ||
		c.Dir != tr.vars.saved["WORK"]+"/d" || !strings.HasSuffix(c.Env[len(c.Env)-1], "/d.log") || f.stopped != 1 {
		t.Errorf("%+v stopped %d", c, f.stopped)
	}

	for name, tc := range map[string]struct {
		actions string
		f       *fake
		want    string
	}{
		"bad log":   {"      - background: {argv: [a], log: '${NOPE}'}\n", &fake{}, "undefined variable NOPE"},
		"bad argv":  {"      - background: {argv: ['${NOPE}'], log: l}\n", &fake{}, "undefined variable NOPE"},
		"no start":  {"      - background: {argv: [a], log: l}\n", &fake{startErr: errors.New("no exec")}, "no exec"},
		"validated": {"      - background: {argv: [], log: l}\n", &fake{}, "needs argv"},
	} {
		var fl *Failure
		if name == "validated" {
			errs := (&backgroundStep{Log: "l"}).Validate()
			if len(errs) != 1 || !strings.Contains(errs[0].Error(), tc.want) {
				t.Errorf("%s: %v", name, errs)
			}
			continue
		}
		if fl = newRawRunner(t, steps(tc.actions), tc.f, nil).failure(t); fl == nil || !strings.Contains(fl.Error(), tc.want) {
			t.Errorf("%s: %v", name, fl)
		}
	}
}

func TestBackgroundEnvFile(t *testing.T) {
	f := &fake{}
	tr := newRawRunner(t, steps(`      - background: {name: sigstore, argv: [signer, -serve], envFile: '${WORK}/s.env', exports: [FULCIO_URL]}
      - pass: ${FULCIO_URL}
      - stop: sigstore
`), f, nil)
	writeFiles(t, tr.vars.saved["WORK"], map[string]string{"s.env": "FULCIO_URL=http://f\nnoise\n"})
	if fl := tr.failure(t); fl != nil || !strings.Contains(tr.out.String(), "PASS: http://f") || f.stopped != 1 {
		t.Fatalf("%v %s stopped %d", fl, tr.out.String(), f.stopped)
	}
	if fl := newRawRunner(t, steps("      - background: {argv: [signer], envFile: '${WORK}/none.env'}\n"), &fake{}, nil).failure(t); fl == nil ||
		!strings.Contains(fl.Error(), "within 1m0s, signer writes") {
		t.Errorf("%v", fl)
	}
	if _, err := Load(writeScenario(t, t.TempDir(), "s.yaml", steps("      - background: {argv: [s], exports: [K]}\n      - pass: ${K}\n"))); err != nil {
		t.Errorf("exports validate: %v", err)
	}
}
