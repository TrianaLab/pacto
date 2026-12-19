package main

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

const b3Vars = "vars: {PACTO: pacto, LREG: '127.0.0.1:5602', REG_HOST: reg:5000}\n"

const (
	b3Config = `{"clusters":[{"cluster":{}}],"users":[{"user":{}}]}`
	b3Who    = `{"status":{"userInfo":{"groups":["team-a","system:authenticated"]}}}`
	b3Op     = `{"metadata":{"uid":"u1"},"spec":{"intentDigest":"i1"},"status":{"phase":"Held","plan":{"floor":{"decision":"approve"}}}}`
	b3Again  = `{"metadata":{"uid":"u1"},"spec":{"intentDigest":"i1"},"status":{"phase":"Held","reason":"VerifyUnknown","plan":{"floor":{"decision":"approve"}}}}`
	b3Done   = `{"status":{"phase":"Concluded","outcome":"Succeeded","verification":"Unverified"}}`
)

// b3Runner runs actions with the batch 3 vars on f.
func b3Runner(t *testing.T, actions string, f *fake) *testRunner {
	t.Helper()
	return newRawRunner(t, strings.Replace(steps(actions), "steps:", b3Vars+"steps:", 1), f, nil)
}

// personFake answers a person's kubeconfig, whoami and the Approval create.
func personFake() *fake {
	return (&fake{}).on("config view", ok(b3Config)).on("auth whoami", ok(b3Who))
}

// created is the stdin of the first `kubectl create` and its kubeconfig.
func created(t *testing.T, f *fake) (string, string) {
	t.Helper()
	c := f.call(t, "create -f -")
	kc := ""
	for _, e := range c.Env {
		if v, ok := strings.CutPrefix(e, "KUBECONFIG="); ok {
			kc = v
		}
	}
	return c.Stdin, kc
}

func TestPersonLogin(t *testing.T) {
	f := personFake().on("get operation op1", ok(b3Op))
	tr := b3Runner(t, "      - personLogin: {user: carol, group: team-a, namespace: test, operation: op1, note: try it}\n", f)
	if fl := tr.failure(t); fl != nil {
		t.Fatal(fl)
	}
	body, kc := created(t, f)
	for _, want := range []string{`"decision":"approve"`, `"authTime":"1970-01-12T13:46:40Z"`, `"groups":["team-a","system:authenticated"]`,
		`"operationUID":"u1"`, `"intentDigest":"i1"`, `"generateName":"op1-"`, `"by":"carol"`, `"note":"try it"`} {
		if !strings.Contains(body, want) {
			t.Errorf("approval lacks %s: %s", want, body)
		}
	}
	if !strings.Contains(kc, "person-carol-") || !strings.Contains(tr.out.String(), "carol (team-a) records approve on test/op1") {
		t.Errorf("kubeconfig %q out %s", kc, tr.out.String())
	}

	f = personFake().on("get operation op1", ok(b3Again))
	if fl := b3Runner(t, "      - personLogin: {user: carol, namespace: test, operation: op1, decision: reject}\n", f).failure(t); fl != nil {
		t.Fatal(fl)
	}
	if body, _ := created(t, f); !strings.Contains(body, `"decision":"reject"`) {
		t.Errorf("an explicit decision: %s", body)
	}
	f = personFake().on("get operation op1", ok(b3Again))
	if fl := b3Runner(t, "      - personLogin: {user: carol, namespace: test, operation: op1}\n", f).failure(t); fl != nil {
		t.Fatal(fl)
	}
	if body, _ := created(t, f); !strings.Contains(body, `"decision":"accept-unknown"`) {
		t.Errorf("a VerifyUnknown hold: %s", body)
	}
}

func TestPersonLoginIfHeld(t *testing.T) {
	f := personFake().on("get operation op1", ok(b3Done))
	if fl := b3Runner(t, "      - personLogin: {user: carol, namespace: test, operation: op1, ifHeld: true}\n", f).failure(t); fl != nil {
		t.Fatal(fl)
	}
	if f.ran("create -f -") {
		t.Error("an Operation that is not held got an Approval")
	}
	f = personFake().on("get operation op1", ok(b3Op))
	if fl := b3Runner(t, "      - personLogin: {user: carol, namespace: test, operation: op1, ifHeld: true}\n", f).failure(t); fl != nil || !f.ran("create -f -") {
		t.Fatalf("a held Operation: %v", fl)
	}
	f = personFake().on("get operation op1", bad("gone"))
	if fl := b3Runner(t, "      - personLogin: {user: carol, namespace: test, operation: op1, ifHeld: true}\n", f).failure(t); fl == nil || !strings.Contains(fl.Error(), "the Operation test/op1 can be read") {
		t.Fatalf("an unreadable Operation: %v", fl)
	}
}

func TestPersonLoginFailures(t *testing.T) {
	act := "      - personLogin: {user: carol, namespace: test, operation: op1}\n"
	for name, tc := range map[string]struct {
		f    *fake
		act  string
		want string
	}{
		"read":     {personFake().on("get operation op1", Result{Exit: -1, Err: errors.New("down")}), act, "down"},
		"missing":  {personFake().on("get operation op1", bad("NotFound")), act, "the Operation test/op1 is there for carol to decide"},
		"config":   {(&fake{}).on("get operation op1", ok(b3Op)).on("config view", ok("{}")), act, "kubectl config view names a cluster"},
		"whoami":   {(&fake{}).on("get operation op1", ok(b3Op)).on("config view", ok(b3Config)).on("auth whoami", ok("no")), act, "kubectl auth whoami names the groups of carol"},
		"create":   {personFake().on("get operation op1", ok(b3Op)).on("create -f -", bad("denied")), act, "carol records approve on test/op1: got denied"},
		"expand":   {personFake(), "      - personLogin: {user: carol, namespace: test, operation: '${NOPE}'}\n", "NOPE"},
		"bad name": {personFake().on("get operation op1", ok(b3Op)), act, ""},
	} {
		t.Run(name, func(t *testing.T) {
			tr := b3Runner(t, tc.act, tc.f)
			switch name {
			case "bad name":
				tr.vars.saved["WORK"] = filepath.Join(t.TempDir(), "missing")
				tc.want = "no such file"
			}
			if fl := tr.failure(t); fl == nil || !strings.Contains(fl.Error(), tc.want) {
				t.Fatalf("got %v, want %q", fl, tc.want)
			}
		})
	}
}

func TestAuthTimeOf(t *testing.T) {
	p := filepath.Join(t.TempDir(), "kc")
	if err := os.WriteFile(p, []byte(`{"users":[{"user":{}}]}`), 0o644); err != nil {
		t.Fatal(err)
	}
	if got := authTimeOf(p) + authTimeOf(filepath.Join(t.TempDir(), "none")); got != "" {
		t.Errorf("a kubeconfig with no auth-time read %q", got)
	}
}

func TestB3Validate(t *testing.T) {
	for kind, step := range map[string]stepValidator{
		"personLogin":     &personLoginStep{},
		"autonomy":        &autonomyStep{Namespace: "n", Stage: "s", Team: "t"},
		"autonomy both":   &autonomyStep{Namespace: "n", Stage: "s", Team: "t", To: "advise", Climb: true},
		"records none":    &recordsStep{},
		"records two":     &recordsStep{Stats: &recordStats{}, Verify: &recordsVerify{}},
		"records streams": &recordsStep{Record: &recordRef{}},
	} {
		if errs := step.Validate(); len(errs) != 1 {
			t.Errorf("%s: %v", kind, errs)
		}
	}
	for kind, step := range map[string]stepValidator{
		"personLogin": &personLoginStep{User: "u", Namespace: "n", Operation: "o"},
		"autonomy":    &autonomyStep{Namespace: "n", Stage: "s", Team: "t", Climb: true},
		"records":     &recordsStep{Record: &recordRef{}, Streams: "s", Trust: "t"},
	} {
		if errs := step.Validate(); len(errs) != 0 {
			t.Errorf("%s: %v", kind, errs)
		}
	}
}

// autonomyFake answers a raise: the propose, the Operation in turn, the
// Approval and the Stage.
func autonomyFake(ops []Result, stages ...Result) *fake {
	return personFake().
		on("-n test get operation payments-to-", ops...).
		on("get operation payments-to-", ok(b3Op)).
		on("get stage payments", stages...)
}

func TestAutonomy(t *testing.T) {
	f := autonomyFake([]Result{ok(b3Op), ok(b3Done)}, ok(`{"status":{"level":"advise"}}`))
	tr := b3Runner(t, "      - autonomy: {namespace: test, stage: payments, team: team-a, to: advise}\n        save: UP\n", f)
	if fl := tr.failure(t); fl != nil {
		t.Fatal(fl)
	}
	if got := tr.vars.saved["UP"]; got != "payments-to-advise-1000000" {
		t.Errorf("saved %q", got)
	}
	p := f.call(t, "delivery propose")
	if strings.Join(p.Argv, " ") != "pacto delivery propose -n test --stage payments --type autonomy --to advise --name payments-to-advise-1000000 --reason the kind run moves payments to advise" {
		t.Errorf("propose %v", p.Argv)
	}
	if body, _ := created(t, f); !strings.Contains(body, `"by":"carol"`) || !strings.Contains(body, `"note":"the kind run moves it to advise"`) {
		t.Errorf("approval %s", body)
	}

	ready := `{"status":{"conditions":[{"type":"Other"},{"type":"RecordStoreReady","status":"True"}]}}`
	f = autonomyFake([]Result{ok(b3Done)}, ok(`{"status":{}}`), ok(ready), ok(`{"status":{"level":"auto-nonbreaking"}}`), ok(`{"status":{"level":"autonomous"}}`))
	tr = b3Runner(t, "      - autonomy: {namespace: test, stage: payments, team: team-a, climb: true}\n", f)
	if fl := tr.failure(t); fl != nil {
		t.Fatal(fl)
	}
	if !strings.Contains(tr.out.String(), "test/payments moved to autonomous") || f.ran("create -f -") {
		t.Errorf("out %s", tr.out.String())
	}
}

func TestAutonomyFailures(t *testing.T) {
	to := "      - autonomy: {namespace: test, stage: payments, team: team-a, to: advise}\n"
	climb := "      - autonomy: {namespace: test, stage: payments, team: team-a, climb: true}\n"
	level := ok(`{"status":{"level":"advise"}}`)
	for name, tc := range map[string]struct {
		f    *fake
		act  string
		want string
	}{
		"propose":   {autonomyFake([]Result{ok(b3Done)}, level).first("delivery propose", bad("refused")), to, "alice proposes test/payments to advise: got refused"},
		"planned":   {autonomyFake([]Result{bad("gone")}, level), to, "within 1m30s, test/payments-to-advise-1000000 is planned"},
		"approve":   {autonomyFake([]Result{ok(b3Op)}, level).on("create -f -", bad("denied")), to, "carol records approve"},
		"concludes": {autonomyFake([]Result{ok(b3Op), bad("gone")}, level), to, "within 4m0s, test/payments-to-advise-1000000 concludes"},
		"outcome":   {autonomyFake([]Result{ok(`{"status":{"phase":"Concluded","outcome":"Rejected"}}`)}, level), to, "concludes Succeeded/Unverified"},
		"stage":     {autonomyFake([]Result{ok(b3Done)}, Result{Exit: -1, Err: errors.New("down")}), to, "down"},
		"level":     {autonomyFake([]Result{ok(b3Done)}, ok(`{"status":{"level":"observe"}}`)), to, "test/payments is on advise: got observe"},
		"recording": {autonomyFake([]Result{ok(b3Done)}, ok(`{}`)), climb, "within 3m0s, the recorder reports on test/payments"},
		"climb":     {autonomyFake([]Result{ok(b3Done)}, ok(`{"status":{"conditions":[{"type":"RecordStoreReady","status":"True"}]}}`)), climb, "is on auto-nonbreaking"},
		"expand":    {autonomyFake(nil), "      - autonomy: {namespace: '${NOPE}', stage: s, team: t, to: x}\n", "NOPE"},
	} {
		t.Run(name, func(t *testing.T) {
			if fl := b3Runner(t, tc.act, tc.f).failure(t); fl == nil || !strings.Contains(fl.Error(), tc.want) {
				t.Fatalf("got %v, want %q", fl, tc.want)
			}
		})
	}
	tr := newRawRunner(t, steps(to), autonomyFake(nil), nil)
	if fl := tr.failure(t); fl == nil || !strings.Contains(fl.Error(), "PACTO") {
		t.Fatalf("no PACTO: %v", fl)
	}
}
