package main

import (
	"crypto/ecdsa"
	"crypto/ed25519"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/sha256"
	"crypto/x509"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"encoding/pem"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

const (
	recordAct  = "      - records: {record: {namespace: ladder, operation: op1, stage: wallet}, streams: '127.0.0.1:5602/streams', trust: /pub}\n        save: STMT\n"
	recordOp   = `{"metadata":{"uid":"u1"},"status":{"record":{"digest":"sha256:r"}}}`
	recordRefs = `{"manifests":[{"digest":"sha256:other","annotations":{"dev.pacto.uid":"u2"}},{"referrers":[{"digest":"sha256:m1","annotations":{"dev.pacto.uid":"u1","dev.sigstore.bundle.predicateType":"delivery.pacto.trianalab.io/operation/v1"}}]}]}`
)

// recordFake answers the reads of one operation record.
func recordFake() *fake {
	return (&fake{}).
		on("get operation op1", ok(recordOp)).
		on("get stage wallet", ok(`{"status":{"stream":{"anchor":"reg/streams@sha256:a1"}}}`)).
		on("oras discover", ok(recordRefs)).
		on("oras manifest fetch", ok(`{"layers":[{"digest":"sha256:l1"}]}`))
}

// writeBundle writes a sigstore bundle of statement to path.
func writeBundle(t *testing.T, path, statement string) {
	t.Helper()
	b, _ := json.Marshal(map[string]any{"dsseEnvelope": map[string]any{"payload": base64.StdEncoding.EncodeToString([]byte(statement)), "signatures": []any{map[string]string{"sig": "old"}}}})
	if err := os.WriteFile(path, b, 0o644); err != nil {
		t.Fatal(err)
	}
}

func TestRecordsRecord(t *testing.T) {
	f := recordFake()
	tr := b3Runner(t, recordAct, f)
	writeBundle(t, filepath.Join(tr.vars.saved["WORK"], "record-u1.json"), `{"predicate":{"outcome":"x"}}`)
	if fl := tr.failure(t); fl != nil {
		t.Fatal(fl)
	}
	if got := tr.vars.saved["STMT"]; got != `{"predicate":{"outcome":"x"}}` {
		t.Errorf("statement %q", got)
	}
	if c := strings.Join(f.call(t, "cosign").Argv, " "); !strings.HasSuffix(c, "--bundle "+tr.vars.saved["WORK"]+"/record-u1.json --key /pub --type delivery.pacto.trianalab.io/operation/v1 --insecure-ignore-tlog --digest a1 --digestAlg sha256") {
		t.Errorf("cosign %s", c)
	}
	if !f.ran("oras discover --plain-http --format json 127.0.0.1:5602/streams@sha256:a1") || !f.ran("oras blob fetch --plain-http --output") {
		t.Error("the record was not read from the anchor")
	}
	// As a check's step source, its statement is what expect reads.
	src := strings.Replace(recordAct, "      - records:", "      - check:\n          step: {records:", 1)
	src = strings.Replace(src, "trust: /pub}\n        save: STMT\n", "trust: /pub}}\n          expect: {json: [{path: '{.predicate.outcome}', equals: x}]}\n", 1)
	tr = b3Runner(t, src, recordFake())
	writeBundle(t, filepath.Join(tr.vars.saved["WORK"], "record-u1.json"), `{"predicate":{"outcome":"x"}}`)
	if fl := tr.failure(t); fl != nil {
		t.Fatal(fl)
	}
}

func TestRecordsRecordFailures(t *testing.T) {
	for name, tc := range map[string]struct {
		f      *fake
		bundle string
		want   string
	}{
		"unrecorded": {recordFake().first("get operation op1", ok(`{"status":{}}`)), "", "within 2m0s, ladder/op1 is recorded"},
		"read":       {recordFake().first("get operation op1", Result{Exit: -1, Err: errors.New("down")}), "", "down"},
		"stage":      {recordFake().first("get stage wallet", Result{Exit: -1, Err: errors.New("stage down")}), "", "stage down"},
		"discover":   {recordFake().first("oras discover", bad("no")), "", "oras discover --plain-http --format json 127.0.0.1:5602/streams@sha256:a1 answers JSON"},
		"no record":  {recordFake().first("oras discover", ok(`{"manifests":[]}`)), "", "the anchor sha256:a1 holds the record of ladder/op1"},
		"manifest":   {recordFake().first("oras manifest fetch", bad("x")), "", "oras manifest fetch"},
		"no layer":   {recordFake().first("oras manifest fetch", ok(`{"layers":[]}`)), "", "127.0.0.1:5602/streams@sha256:m1 has a layer"},
		"blob":       {recordFake().first("oras blob fetch", bad("x")), "", "oras fetches 127.0.0.1:5602/streams@sha256:l1"},
		"cosign":     {recordFake().first("verify-blob-attestation", bad("bad signature")), "{}", "cosign verifies the record of ladder/op1: got bad signature"},
		"bundle":     {recordFake(), "not json", "is a sigstore bundle"},
		"no bundle":  {recordFake(), "", "no such file"},
		"expand":     {recordFake(), "", "NOPE"},
	} {
		t.Run(name, func(t *testing.T) {
			act := recordAct
			if name == "expand" {
				act = strings.Replace(act, "op1", "'${NOPE}'", 1)
			}
			tr := b3Runner(t, act, tc.f)
			if tc.bundle != "" {
				if err := os.WriteFile(filepath.Join(tr.vars.saved["WORK"], "record-u1.json"), []byte(tc.bundle), 0o644); err != nil {
					t.Fatal(err)
				}
			}
			if fl := tr.failure(t); fl == nil || !strings.Contains(fl.Error(), tc.want) {
				t.Fatalf("got %v, want %q", fl, tc.want)
			}
		})
	}
}

// ed25519Key writes a PKCS#8 PEM Ed25519 key and returns its path and public half.
func ed25519Key(t *testing.T, dir string) (string, ed25519.PublicKey) {
	t.Helper()
	pub, priv, _ := ed25519.GenerateKey(rand.Reader)
	der, _ := x509.MarshalPKCS8PrivateKey(priv)
	p := filepath.Join(dir, "key.pem")
	if err := os.WriteFile(p, pem.EncodeToMemory(&pem.Block{Type: "PRIVATE KEY", Bytes: der}), 0o600); err != nil {
		t.Fatal(err)
	}
	return p, pub
}

func TestRecordsBundle(t *testing.T) {
	f := (&fake{}).on("jq -cj", ok(`{"edited":true}`))
	dir := t.TempDir()
	writeBundle(t, filepath.Join(dir, "head.json"), `{"edited":false}`)
	tr := b3Runner(t, fmt.Sprintf("      - records: {bundle: {from: %s/head.json, edit: '.edited = true', out: %s/tampered.json}}\n", dir, dir), f)
	if fl := tr.failure(t); fl != nil {
		t.Fatal(fl)
	}
	if c := f.call(t, "jq -cj"); c.Stdin != `{"edited":false}` || c.Argv[2] != ".edited = true" {
		t.Errorf("jq %v %q", c.Argv, c.Stdin)
	}
	var tampered struct {
		DSSE struct {
			Payload    string           `json:"payload"`
			Signatures []map[string]any `json:"signatures"`
		} `json:"dsseEnvelope"`
	}
	raw, _ := os.ReadFile(filepath.Join(dir, "tampered.json"))
	if json.Unmarshal(raw, &tampered) != nil || tampered.DSSE.Signatures[0]["sig"] != "old" {
		t.Errorf("the signature is not kept: %s", raw)
	}
	if p, _ := base64.StdEncoding.DecodeString(tampered.DSSE.Payload); string(p) != `{"edited":true}` {
		t.Errorf("payload %s", p)
	}

	key, pub := ed25519Key(t, dir)
	tr = b3Runner(t, fmt.Sprintf("      - records: {bundle: {from: %s/head.json, edit: '.x', key: %s, out: %s/fork.json}}\n", dir, key, dir), f)
	if fl := tr.failure(t); fl != nil {
		t.Fatal(fl)
	}
	var fork struct {
		Material struct {
			PublicKey struct {
				Hint string `json:"hint"`
			} `json:"publicKey"`
		} `json:"verificationMaterial"`
		DSSE struct {
			Payload     string `json:"payload"`
			PayloadType string `json:"payloadType"`
			Signatures  []struct {
				Sig string `json:"sig"`
			} `json:"signatures"`
		} `json:"dsseEnvelope"`
	}
	raw, _ = os.ReadFile(filepath.Join(dir, "fork.json"))
	if err := json.Unmarshal(raw, &fork); err != nil {
		t.Fatal(err)
	}
	payload, _ := base64.StdEncoding.DecodeString(fork.DSSE.Payload)
	sig, _ := base64.StdEncoding.DecodeString(fork.DSSE.Signatures[0].Sig)
	pae := fmt.Sprintf("DSSEv1 %d %s %d %s", len(inTotoType), inTotoType, len(payload), payload)
	spki, _ := x509.MarshalPKIXPublicKey(pub)
	hint := sha256.Sum256(spki)
	if !ed25519.Verify(pub, []byte(pae), sig) || fork.DSSE.PayloadType != inTotoType || fork.Material.PublicKey.Hint != hex.EncodeToString(hint[:]) {
		t.Errorf("the forged record does not verify: %s", raw)
	}
}

func TestRecordsBundleFailures(t *testing.T) {
	dir := t.TempDir()
	writeBundle(t, filepath.Join(dir, "head.json"), `{}`)
	key, _ := ed25519Key(t, dir)
	if err := os.WriteFile(filepath.Join(dir, "nopem"), []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "notpkcs8"), pem.EncodeToMemory(&pem.Block{Type: "PRIVATE KEY", Bytes: []byte("x")}), 0o600); err != nil {
		t.Fatal(err)
	}
	ec, _ := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	der, _ := x509.MarshalPKCS8PrivateKey(ec)
	if err := os.WriteFile(filepath.Join(dir, "ec"), pem.EncodeToMemory(&pem.Block{Type: "PRIVATE KEY", Bytes: der}), 0o600); err != nil {
		t.Fatal(err)
	}
	jq := (&fake{}).on("jq -cj", ok(`{}`))
	for name, tc := range map[string]struct {
		f         *fake
		from, key string
		want      string
	}{
		"from":     {jq, "none.json", "", "no such file"},
		"edit":     {(&fake{}).on("jq -cj", bad("syntax")), "head.json", "", "jq .x edits the statement: got syntax"},
		"key":      {jq, "head.json", dir + "/none", "no such file"},
		"no pem":   {jq, "head.json", dir + "/nopem", "holds no PEM key"},
		"pkcs8":    {jq, "head.json", dir + "/notpkcs8", "asn1"},
		"not ed":   {jq, "head.json", dir + "/ec", "is not an Ed25519 key"},
		"good key": {jq, "head.json", key, ""},
		"expand":   {jq, "${NOPE}", "", "NOPE"},
	} {
		t.Run(name, func(t *testing.T) {
			act := fmt.Sprintf("      - records: {bundle: {from: '%s/%s', edit: .x, key: '%s', out: %s/out.json}}\n", dir, tc.from, tc.key, dir)
			if name == "expand" {
				act = "      - records: {bundle: {from: '${NOPE}', edit: .x, out: o}}\n"
			}
			fl := b3Runner(t, act, tc.f).failure(t)
			if tc.want == "" {
				if fl != nil {
					t.Fatal(fl)
				}
				return
			}
			if fl == nil || !strings.Contains(fl.Error(), tc.want) {
				t.Fatalf("got %v, want %q", fl, tc.want)
			}
		})
	}
}

// statsOps are the run's operations: two concluded under services, one
// running and one with no service.
const statsOps = `{"items":[
 {"metadata":{"namespace":"test","name":"a","uid":"u-a"},"status":{"phase":"Concluded","policy":{"service":{"name":"payments"}}}},
 {"metadata":{"namespace":"test","name":"b","uid":"u-b"},"status":{"phase":"Concluded","policy":{"service":{"name":"billing"}}}},
 {"metadata":{"namespace":"test","name":"c","uid":"u-c"},"status":{"phase":"Running","policy":{"service":{"name":"payments"}}}},
 {"metadata":{"namespace":"test","name":"d","uid":"u-d"},"status":{"phase":"Concluded"}}]}`

func statsTag(svc string) string {
	sum := sha256.Sum256([]byte(svc))
	return "pacto-stats-" + hex.EncodeToString(sum[:])
}

func TestRecordsStats(t *testing.T) {
	f := (&fake{}).on("get operations -A", ok(statsOps)).
		on("oras discover --plain-http --format json reg/stats:"+statsTag("payments"), ok(`{"manifests":[{"digest":"sha256:p1","artifactType":"application/vnd.pacto.run.v1"},{"digest":"sha256:x","artifactType":"other"},{"digest":"sha256:p2","artifactType":"application/vnd.pacto.run.v1"}]}`)).
		on("oras discover", bad("no anchor")).
		on("oras manifest fetch", ok(`{"layers":[{"digest":"sha256:l"}]}`))
	tr := b3Runner(t, "      - records: {stats: {repository: reg/stats, dir: '${WORK}/stats'}}\n        save: PROBLEMS\n", f)
	runs := filepath.Join(tr.vars.saved["WORK"], "stats", "runs")
	if err := os.MkdirAll(runs, 0o755); err != nil {
		t.Fatal(err)
	}
	// p1 was fetched before: it is not fetched again; p2 is fetched (the fake
	// writes nothing, so it counts no record).
	if err := os.WriteFile(filepath.Join(runs, "p1.json"), []byte(`{"id":"u-a","type":"promote"}`), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(runs, "junk.json"), []byte(`not json`), 0o644); err != nil {
		t.Fatal(err)
	}
	if fl := tr.failure(t); fl != nil {
		t.Fatal(fl)
	}
	if got := tr.vars.saved["PROBLEMS"]; got != `["test/b: 0 records"]` {
		t.Errorf("problems %s", got)
	}
	if f.ran("reg/stats@sha256:p1") || !f.ran("oras manifest fetch --plain-http reg/stats@sha256:p2") {
		t.Error("a fetched record was fetched again, or a new one was not")
	}
	all, _ := os.ReadFile(filepath.Join(tr.vars.saved["WORK"], "stats", "all.json"))
	if string(all) != `[{"id":"u-a","type":"promote"}]` {
		t.Errorf("all.json %s", all)
	}
}

func TestRecordsStatsFailures(t *testing.T) {
	act := "      - records: {stats: {repository: reg/stats, dir: '${WORK}/stats'}}\n"
	ops := ok(statsOps)
	for name, tc := range map[string]struct {
		f     *fake
		setup func(work string)
		want  string
	}{
		"ops":    {(&fake{}).on("get operations", Result{Exit: -1, Err: errors.New("down")}), nil, "down"},
		"none":   {(&fake{}).on("get operations", ok(`{"items":[]}`)), nil, "a concluded operation of the run names a service"},
		"mkdir":  {(&fake{}).on("get operations", ops), func(w string) { _ = os.WriteFile(filepath.Join(w, "stats"), nil, 0o644) }, "not a directory"},
		"fetch":  {(&fake{}).on("get operations", ops).on("oras discover", ok(`{"manifests":[{"digest":"sha256:p1","artifactType":"application/vnd.pacto.run.v1"}]}`)).on("oras manifest fetch", bad("gone")), nil, "oras manifest fetch"},
		"all":    {(&fake{}).on("get operations", ops).on("oras discover", bad("x")), func(w string) { _ = os.MkdirAll(filepath.Join(w, "stats", "all.json"), 0o755) }, "is a directory"},
		"expand": {&fake{}, nil, "NOPE"},
	} {
		t.Run(name, func(t *testing.T) {
			a := act
			if name == "expand" {
				a = "      - records: {stats: {repository: '${NOPE}', dir: d}}\n"
			}
			tr := b3Runner(t, a, tc.f)
			if tc.setup != nil {
				tc.setup(tr.vars.saved["WORK"])
			}
			if fl := tr.failure(t); fl == nil || !strings.Contains(fl.Error(), tc.want) {
				t.Fatalf("got %v, want %q", fl, tc.want)
			}
		})
	}
}

const verifyStages = `{"items":[
 {"metadata":{"namespace":"test","name":"payments"},"status":{"stream":{"anchor":"a","seq":2}}},
 {"metadata":{"namespace":"prod","name":"payments"},"status":{"stream":{"anchor":"b"}}},
 {"metadata":{"namespace":"x","name":"none"},"status":{}}]}`

func TestRecordsVerify(t *testing.T) {
	f := (&fake{}).on("get stages -A", ok(verifyStages)).
		on("record verify -n test", ok(`{"ok":true,"records":[{"kind":"operation","seq":1},{"kind":"operation","seq":2}]}`)).
		on("record verify -n prod", ok(`{"ok":true,"records":[]}`))
	tr := b3Runner(t, "      - records: {verify: {trust: /pub, kubeconfig: /agent, min: 2}}\n        save: N\n", f)
	if fl := tr.failure(t); fl != nil {
		t.Fatal(fl)
	}
	c := f.call(t, "record verify -n test")
	if tr.vars.saved["N"] != "2" || strings.Join(c.Argv, " ") != "pacto delivery --trust /pub record verify -n test --stage payments --output-format json" ||
		!contains(c.Env, "KUBECONFIG=/agent") || !contains(c.Env, "HTTP_PROXY=http://127.0.0.1:5602") {
		t.Errorf("n %s call %v %v", tr.vars.saved["N"], c.Argv, c.Env)
	}
}

func TestRecordsVerifyFailures(t *testing.T) {
	two := `{"items":[{"metadata":{"namespace":"test","name":"payments"},"status":{"stream":{"anchor":"a","seq":2}}}]}`
	for name, tc := range map[string]struct {
		answer Result
		act    string
		want   string
	}{
		"fails":   {bad("unreadable"), "", "record verify passes on test/payments: got unreadable"},
		"gap":     {ok(`{"ok":true,"records":[{"kind":"gap","seq":1},{"seq":2}]}`), "", "hold no gap and no seq twice"},
		"twice":   {ok(`{"ok":true,"records":[{"seq":1},{"seq":1}]}`), "", "hold no gap and no seq twice"},
		"count":   {ok(`{"ok":true,"records":[{"seq":1}]}`), "", "the records of test/payments match its 2 seqs"},
		"not ok":  {ok(`{"ok":false,"records":[{"seq":1},{"seq":2}]}`), "", "match its 2 seqs"},
		"min":     {ok(`{"ok":true,"records":[{"seq":1},{"seq":2}]}`), "      - records: {verify: {trust: /pub, kubeconfig: /agent, min: 4}}\n", "at least 4 Stages have a stream anchor: got 1"},
		"command": {ok(""), "no LREG", "LREG"},
		"stages":  {ok(""), "stages down", "down"},
		"expand":  {ok(""), "      - records: {verify: {trust: '${NOPE}', kubeconfig: k}}\n", "NOPE"},
	} {
		t.Run(name, func(t *testing.T) {
			f := (&fake{}).on("get stages -A", ok(two)).on("record verify", tc.answer)
			act := "      - records: {verify: {trust: /pub, kubeconfig: /agent}}\n"
			if strings.HasPrefix(tc.act, " ") {
				act = tc.act
			}
			var tr *testRunner
			switch tc.act {
			case "no LREG":
				tr = newRawRunner(t, strings.Replace(steps(act), "steps:", "vars: {PACTO: pacto, REG_HOST: r}\nsteps:", 1), f, nil)
			case "stages down":
				f.first("get stages", Result{Exit: -1, Err: errors.New("down")})
				tr = b3Runner(t, act, f)
			default:
				tr = b3Runner(t, act, f)
			}
			if fl := tr.failure(t); fl == nil || !strings.Contains(fl.Error(), tc.want) {
				t.Fatalf("got %v, want %q", fl, tc.want)
			}
		})
	}
}
