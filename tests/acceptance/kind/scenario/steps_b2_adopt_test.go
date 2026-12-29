package main

import (
	"context"
	"encoding/base64"
	"errors"
	"net/http"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

const adoptVars = "vars: {PACTO: /bin/pacto, REG_HOST: 'reg:5000', LREG: '127.0.0.1:5691', NS: ns, OP_CHART: /c.tgz, SIGN_BIN: /bin/ks}\n"

// adoptRunner is a raw runner with the adoption vars, alice's Sigstore
// files written (unless bare).
func adoptRunner(t *testing.T, actions string, f *fake, reg http.Handler, bare bool) *testRunner {
	t.Helper()
	tr := newRawRunner(t, strings.Replace(steps(actions), "steps:", adoptVars+"steps:", 1), f, reg)
	if reg == nil {
		tr.vars.saved["LREG"] = "127.0.0.1:5691"
	}
	if !bare {
		writeFiles(t, tr.vars.saved["WORK"], map[string]string{"sigstore.env": "export FULCIO_URL=http://f\nTSA_URL='http://t'\nOIDC_ISSUER=http://idp\nnoise\n", "settings-root.json": `{"root":"<r>"}`})
	}
	return tr
}

func TestAdoptSignerAndSign(t *testing.T) {
	f := (&fake{}).on("block publish", ok(`{"ref":"r@sha256:1"}`))
	tr := adoptRunner(t, `      - adopt: {signer: {}}
        save: SIGNERS
      - adopt: {sign: [block, publish, settings, -o, json]}
        expect: {contains: [sha256:1]}
      - pass: ${SIGNERS}
`, f, nil, false)
	if fl := tr.failure(t); fl != nil {
		t.Fatal(fl)
	}
	work := tr.vars.saved["WORK"]
	if len(f.started) != 1 || strings.Join(f.started[0].Argv, " ") != "/bin/ks -root "+work+"/settings-root.json -serve "+work+"/sigstore.env -person "+alice {
		t.Errorf("started %v", f.started)
	}
	signers := `[{"issuer":"http://idp","subjects":"[^@]+@acme\\.test","trustedRoot":"{\"root\":\"<r>\"}","usernamePrefix":"oidc:"}]`
	if got := strings.Join(f.call(t, "helm upgrade").Argv, " "); got != "helm upgrade pacto-operator /c.tgz -n ns --reuse-values --set-json delivery.identities.signers="+signers+" --wait --timeout 300s" {
		t.Errorf("helm %s", got)
	}
	pub := f.call(t, "block publish")
	// alice logs in herself (keylesssign -as opens her login): no ambient
	// token is set, as a token is never a person.
	if got := strings.Join(pub.Argv, " "); got != "/bin/ks -as "+alice+" -login "+work+"/sigstore.env /bin/pacto block publish settings -o json --oidc-issuer-url http://idp --fulcio-url http://f --timestamp-url http://t --rekor-url  --trusted-root "+work+"/settings-root.json" {
		t.Errorf("publish %s", got)
	}
	env := strings.Join(pub.Env, " ")
	if !strings.HasSuffix(env, "HTTP_PROXY=http://127.0.0.1:5691 NO_PROXY= no_proxy= PACTO_INSECURE_REGISTRIES=reg:5000 GITHUB_ACTIONS= GITLAB_CI= SIGSTORE_ID_TOKEN= ACTIONS_ID_TOKEN_REQUEST_URL= COSIGN_PASSWORD=") {
		t.Errorf("env %s", env)
	}
	if !strings.Contains(tr.out.String(), "PASS: "+signers) {
		t.Errorf("out %s", tr.out.String())
	}
}

func TestAdoptSignerFailures(t *testing.T) {
	for name, tc := range map[string]struct {
		f     *fake
		files map[string]string
		want  string
	}{
		"start":    {&fake{startErr: errors.New("no binary")}, nil, "no binary"},
		"no serve": {&fake{}, nil, "within 1m30s, alice's private Sigstore serves: got it wrote no FULCIO_URL, TSA_URL and OIDC_ISSUER"},
		"no root":  {&fake{}, map[string]string{"sigstore.env": "FULCIO_URL=f\nTSA_URL=t\nOIDC_ISSUER=i\n"}, "settings-root.json: no such file"},
		"helm":     {(&fake{}).on("helm upgrade", bad("rejected")), map[string]string{"sigstore.env": "FULCIO_URL=f\nTSA_URL=t\nOIDC_ISSUER=i\n", "settings-root.json": "{}"}, "the operator takes alice's approver signer"},
	} {
		tr := adoptRunner(t, "      - adopt: {signer: {}}\n", tc.f, nil, true)
		writeFiles(t, tr.vars.saved["WORK"], tc.files)
		if fl := tr.failure(t); fl == nil || !strings.Contains(fl.Error(), tc.want) {
			t.Errorf("%s: %v", name, fl)
		}
	}
	for name, actions := range map[string]string{
		"signer expand": "      - adopt: {signer: {chart: '${NOPE}'}}\n",
		"sign expand":   "      - adopt: {sign: ['${NOPE}']}\n",
	} {
		if fl := adoptRunner(t, actions, &fake{}, nil, true).failure(t); fl == nil || !strings.Contains(fl.Error(), "undefined variable NOPE") {
			t.Errorf("%s: %v", name, fl)
		}
	}
	if fl := adoptRunner(t, "      - adopt: {sign: [x]}\n", &fake{}, nil, true).failure(t); fl == nil || !strings.Contains(fl.Error(), "alice signs only once her Sigstore serves") {
		t.Errorf("unsigned: %v", fl)
	}
	// No forwarded registry, no pacto: a person's command cannot run.
	for _, drop := range []string{"LREG", "PACTO"} {
		tr := adoptRunner(t, "      - adopt: {sign: [x]}\n", &fake{}, nil, true)
		signed(tr)
		delete(tr.vars.saved, drop)
		delete(tr.vars.vars.Values, drop)
		if fl := tr.failure(t); fl == nil || !strings.Contains(fl.Error(), "undefined variable "+drop) {
			t.Errorf("%s: %v", drop, fl)
		}
	}
}

// signed puts alice's Sigstore in a runner's saved values.
func signed(tr *testRunner) *testRunner {
	tr.vars.saved[adoptIssuer], tr.vars.saved[adoptFulcio], tr.vars.saved[adoptTSA], tr.vars.saved[adoptRoot] = "http://idp", "http://f", "http://t", "/root.json"
	tr.vars.saved[adoptSignBin], tr.vars.saved[adoptLogin] = "/bin/ks", "/w/sigstore.env"
	return tr
}

func TestAdoptPublish(t *testing.T) {
	const step = "      - adopt:\n          publish: {kind: Kustomization, namespace: flux-system, name: payments, step: gate, registry: 'reg:5000/acme', want: impact/}\n        save: OUT\n      - pass: ${OUT}\n"
	f := (&fake{}).on("block plan", ok(`{"intentDigest":"sha256:i"}`)).on("block publish", Result{Stdout: `{"ref":"reg/pacto-adoptions@sha256:p"}`, Stderr: "open http://idp/auth?x to log in\n"}).
		on("get kustomizations.kustomize.toolkit.fluxcd.io payments", ok(`{"metadata":{}}`), ok(`{"metadata":{"annotations":{"pacto.trianalab.io/gate":"impact"}}}`))
	tr := signed(adoptRunner(t, step, f, nil, true))
	if fl := tr.failure(t); fl != nil {
		t.Fatal(fl)
	}
	if got := strings.Join(f.call(t, "block plan").Argv, " "); got != "/bin/pacto block plan adoption/payments -n flux-system --kind Kustomization --step gate --registry reg:5000/acme -o json" {
		t.Errorf("plan %s", got)
	}
	if got := strings.Join(f.call(t, "block publish").Argv, " "); got != "/bin/ks -as "+alice+" -login /w/sigstore.env /bin/pacto block publish adoption/payments -n flux-system --kind Kustomization --step gate --registry reg:5000/acme --intent sha256:i -o json --oidc-issuer-url http://idp --fulcio-url http://f --timestamp-url http://t --rekor-url  --trusted-root /root.json" {
		t.Errorf("publish %s", got)
	}
	if !strings.Contains(tr.out.String(), `PASS: {"ref":"reg/pacto-adoptions@sha256:p"}`) {
		t.Errorf("out %s", tr.out.String())
	}

	// A refused plan is the output: nothing is published.
	for _, plan := range []string{`{"intentDigest":"sha256:i","refusals":[{"code":"X"}]}`, `{"intentDigest":"sha256:i","detail":{"refusals":[{"code":"X"}]}}`, `not json`} {
		f = (&fake{}).on("block plan", ok(plan))
		tr = signed(adoptRunner(t, "      - adopt:\n          publish: {kind: Application, namespace: argocd, name: payments, step: oci, registry: r}\n        save: OUT\n", f, nil, true))
		if fl := tr.failure(t); fl != nil || tr.vars.saved["OUT"] != plan || f.ran("block publish") {
			t.Errorf("%s: %v %q", plan, fl, tr.vars.saved["OUT"])
		}
	}
}

func TestAdoptPublishFailures(t *testing.T) {
	const step = "      - adopt:\n          publish: {kind: HelmRelease, namespace: ns, name: payments, step: gate, registry: r, want: impact/}\n"
	clear := (&fake{}).on("block plan", ok(`{"intentDigest":"sha256:i"}`))
	for name, tc := range map[string]struct {
		f    *fake
		want string
	}{
		"no ref": {clear.on("block publish", ok(`{"refusal":{"code":"X"}}`)), `alice publishes the gate step of HelmRelease ns/payments: got {"refusal"`},
		"not applied": {(&fake{}).on("block plan", ok(`{"intentDigest":"sha256:i"}`)).on("block publish", ok(`{"ref":"x"}`)).
			on("get helmreleases.helm.toolkit.fluxcd.io payments", ok(`{"metadata":{"annotations":{"pacto.trianalab.io/delivery":"oci"}}}`)),
			"within 6m0s, the operator applies the gate step of HelmRelease ns/payments: its annotations read impact/: got annotations /oci"},
	} {
		if fl := signed(adoptRunner(t, step, tc.f, nil, true)).failure(t); fl == nil || !strings.Contains(fl.Error(), tc.want) {
			t.Errorf("%s: %v", name, fl)
		}
	}
	if fl := adoptRunner(t, step, (&fake{}).on("block plan", ok(`{"intentDigest":"sha256:i"}`)), nil, true).failure(t); fl == nil ||
		!strings.Contains(fl.Error(), "alice signs only once") {
		t.Errorf("unsigned: %v", fl)
	}
	tr := adoptRunner(t, step, &fake{}, nil, true)
	delete(tr.vars.vars.Values, "PACTO")
	if fl := tr.failure(t); fl == nil || !strings.Contains(fl.Error(), "undefined variable PACTO") {
		t.Errorf("no pacto: %v", fl)
	}
	if fl := adoptRunner(t, "      - adopt: {publish: {kind: K, namespace: '${NOPE}', name: n, step: s, registry: r}}\n", &fake{}, nil, true).failure(t); fl == nil ||
		!strings.Contains(fl.Error(), "undefined variable NOPE") {
		t.Errorf("expand: %v", fl)
	}
	if adoptResource("Application") != "applications.argoproj.io" {
		t.Error("Application")
	}
}

// statementRegistry serves the statement acme/pacto-targets:adoptions-u
// whose layer carries payload, and a broken one at :broken.
func statementRegistry(payload string) http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("/v2/acme/pacto-targets/manifests/adoptions-u", func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write([]byte(`{"layers":[{"digest":"sha256:l"}]}`))
	})
	mux.HandleFunc("/v2/acme/pacto-targets/blobs/sha256:l", func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write([]byte(`{"dsseEnvelope":{"payload":"` + base64.StdEncoding.EncodeToString([]byte(payload)) + `"}}`))
	})
	mux.HandleFunc("/v2/acme/hijack/", func(w http.ResponseWriter, r *http.Request) {
		if strings.Contains(r.URL.Path, "/blobs/") || strings.HasSuffix(r.URL.Path, "/now") {
			c, _, _ := w.(http.Hijacker).Hijack()
			_ = c.Close()
			return
		}
		_, _ = w.Write([]byte(`{"layers":[{"digest":"sha256:l"}]}`))
	})
	return mux
}

func TestAdoptStatement(t *testing.T) {
	const payload = `{"predicate":{"sources":[{"completeness":"complete"}],"adoptions":[{"object":{"kind":"Application","namespace":"argocd","name":"payments"}}]}}`
	tr := adoptRunner(t, `      - adopt: {statement: 'acme/pacto-targets:adoptions-u', timeout: 1m}
        expect: {json: [{path: '{.predicate.adoptions[*].object.name}', equals: payments}]}
        save: {var: DONE, path: '{.predicate.sources[0].completeness}'}
      - pass: ${DONE}
`, &fake{}, statementRegistry(payload), true)
	if fl := tr.failure(t); fl != nil || !strings.Contains(tr.out.String(), "PASS: complete") {
		t.Fatalf("%v %s", fl, tr.out.String())
	}
	for name, tc := range map[string]struct {
		actions string
		payload string
		want    string
	}{
		"absent":      {"      - adopt: {statement: 'acme/other:t', timeout: 9s}\n", payload, "within 9s, exit 0: got exit 1: no statement at acme/other:t (HTTP 404)"},
		"absent once": {"      - adopt: {statement: 'acme/other:t'}\n", payload, "exit 0: got exit 1: no statement at acme/other:t"},
		"bad payload": {"      - adopt: {statement: 'acme/pacto-targets:adoptions-u'}\n", "not json", "carries no DSSE JSON payload"},
		"no tag":      {"      - adopt: {statement: 'acme'}\n", payload, "the statement acme names no tag"},
		"manifest":    {"      - adopt: {statement: 'acme/hijack:now'}\n", payload, "EOF"},
		"blob":        {"      - adopt: {statement: 'acme/hijack:t'}\n", payload, "EOF"},
		"expand":      {"      - adopt: {statement: '${NOPE}'}\n", payload, "undefined variable NOPE"},
		"bad regex":   {"      - adopt: {statement: 'acme/pacto-targets:adoptions-u'}\n        expect: {matches: ['${OPEN}']}\n", payload, "the expanded regex"},
	} {
		tr := adoptRunner(t, tc.actions, &fake{}, statementRegistry(tc.payload), true)
		tr.vars.saved["OPEN"] = "("
		if fl := tr.failure(t); fl == nil || !strings.Contains(fl.Error(), tc.want) {
			t.Errorf("%s: %v", name, fl)
		}
	}
	tr = adoptRunner(t, "      - adopt: {statement: 'a:b'}\n", &fake{}, nil, true)
	delete(tr.vars.saved, "LREG")
	delete(tr.vars.vars.Values, "LREG")
	if fl := tr.failure(t); fl == nil || !strings.Contains(fl.Error(), "undefined variable LREG") {
		t.Errorf("no registry: %v", fl)
	}
}

func TestAdoptFingerprint(t *testing.T) {
	const obj = `{"metadata":{"labels":{"a":"b"},"annotations":{"pacto.trianalab.io/gate":"impact","argocd.argoproj.io/refresh":"hard"}},"spec":{"source":{"path":"deploy"}}}`
	const refreshed = `{"metadata":{"labels":{"a":"b"},"annotations":{"pacto.trianalab.io/gate":"impact"}},"spec":{"source":{"path":"deploy"}}}`
	if fingerprint(obj) != fingerprint(refreshed) || fingerprint(obj) == fingerprint(`{"spec":{"source":{"path":"oci"}}}`) {
		t.Fatal("the fingerprint reads more than labels, pacto annotations and spec")
	}
	f := (&fake{}).on("get applications.argoproj.io payments", ok(obj), ok(refreshed), ok(refreshed), ok(`{"spec":{}}`))
	tr := adoptRunner(t, `      - adopt: {fingerprint: {kind: Application, namespace: argocd, name: payments}}
        save: FP
      - always: {for: 3s, check: {step: {adopt: {fingerprint: {kind: Application, namespace: argocd, name: payments}}}, expect: {equals: '${FP}'}}}
`, f, nil, true)
	if fl := tr.failure(t); fl != nil || tr.vars.saved["FP"] != fingerprint(obj) {
		t.Fatalf("%v %q", fl, tr.vars.saved["FP"])
	}
	// The object changes: the hold breaks.
	tr = adoptRunner(t, `      - adopt: {fingerprint: {kind: Application, namespace: argocd, name: payments}}
        save: FP
      - always: {for: 30s, check: {step: {adopt: {fingerprint: {kind: Application, namespace: argocd, name: payments}}}, expect: {equals: '${FP}'}}}
`, f, nil, true)
	f.rules[0].n = 0
	f.rules[0].results = []Result{ok(obj), ok(obj), ok(`{"spec":{}}`)}
	if fl := tr.failure(t); fl == nil || !strings.Contains(fl.Error(), "for 30s, the output is") || !strings.Contains(fl.Error(), "broke after 3s") {
		t.Errorf("broke: %v", fl)
	}
	// Not there: the read fails.
	if fl := adoptRunner(t, "      - adopt: {fingerprint: {kind: Application, namespace: a, name: n}}\n", (&fake{}).on("get applications", bad("NotFound")), nil, true).failure(t); fl == nil ||
		!strings.Contains(fl.Error(), "NotFound") {
		t.Errorf("absent: %v", fl)
	}
	if fl := adoptRunner(t, "      - adopt: {fingerprint: {kind: '${NOPE}', namespace: a, name: n}}\n", &fake{}, nil, true).failure(t); fl == nil ||
		!strings.Contains(fl.Error(), "undefined variable NOPE") {
		t.Errorf("expand: %v", fl)
	}
}

func TestAdoptSleepStops(t *testing.T) {
	tr := adoptRunner(t, "      - adopt: {fingerprint: {kind: Application, namespace: a, name: n}, timeout: 1m}\n", (&fake{}).on("get", bad("NotFound")), nil, true)
	stop := errors.New("stopped")
	tr.sleep = func(context.Context, time.Duration) error { return stop }
	if fl := tr.failure(t); fl == nil || !strings.Contains(fl.Error(), "stopped") {
		t.Errorf("stop: %v", fl)
	}
}

func TestAdoptValidate(t *testing.T) {
	root := harnessFixture(t)
	for actions, want := range map[string]string{
		"      - adopt: {statement: s, sign: [x]}\n": "adopt takes one of signer, sign, publish, statement or fingerprint, this one has 2",
		"      - adopt: {}\n":                        "this one has 0",
	} {
		p := writeScenario(t, root, "tests/acceptance/kind/scenarios/s.yaml", steps(actions))
		if _, err := Load(p); err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("%s: %v", actions, err)
		}
	}
	if got := shellAssignments(filepath.Join(t.TempDir(), "none")); len(got) != 0 {
		t.Errorf("assignments %v", got)
	}
}

func TestAdoptAsCheckSource(t *testing.T) {
	const obj = `{"metadata":{"labels":{"a":"b"}},"spec":{"source":{"path":"deploy"}}}`
	f := (&fake{}).on("get applications.argoproj.io payments", ok(obj))
	tr := adoptRunner(t, `      - always:
          for: 6s
          check:
            step: {adopt: {fingerprint: {kind: Application, namespace: argocd, name: payments}}}
            expect: {equals: '`+fingerprint(obj)+`'}
`, f, nil, true)
	if fl := tr.failure(t); fl != nil {
		t.Fatal(fl)
	}
	for name, tc := range map[string]struct{ actions, want string }{
		"other mode": {"      - check: {step: {adopt: {sign: [x]}}}\n", "only as statement or fingerprint"},
		"expand":     {"      - check: {step: {adopt: {fingerprint: {kind: '${NOPE}', namespace: a, name: n}}}}\n", "undefined variable NOPE"},
	} {
		if fl := adoptRunner(t, tc.actions, f, nil, true).failure(t); fl == nil || !strings.Contains(fl.Error(), tc.want) {
			t.Errorf("%s: %v", name, fl)
		}
	}
}
