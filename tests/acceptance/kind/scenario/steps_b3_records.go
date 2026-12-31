package main

import (
	"context"
	"crypto/ed25519"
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
	"slices"
	"strings"
	"time"

	"github.com/trianalab/pacto/v5/pkg/words"
)

// recordsStep reads, verifies and forges the delivery recorder's signed
// records (delivery-records.sh, delivery-ladder.sh ladder_record), exactly
// one of:
//
//	records: {record: {namespace: NS, operation: OP, stage: ST}, streams: LREG/REPO, trust: PUB}
//	    OP's record on ST's stream anchor, once it has one, verified by cosign
//	    with the recorder's key PUB and no Pacto involved; its in-toto
//	    statement is the output
//	records: {bundle: {from: F, edit: JQ, key: PEM, out: F}}
//	    F's record with its statement edited by the jq filter JQ, written to
//	    out: signed again with the Ed25519 key PEM as the recorder signs
//	    (DSSE in a sigstore bundle), or with F's signature kept when no key
//	    is given
//	records: {stats: {repository: LREG/REPO, dir: D}}
//	    every run record under the anchor of each service a concluded
//	    Operation of the run names, fetched into D/runs (and all of them, as
//	    one JSON array, into D/all.json); the output is the concluded
//	    Operations with no run record or more than one, as a JSON list
//	records: {verify: {trust: PUB, kubeconfig: KC, min: N}}
//	    `pacto delivery record verify` on every Stage with a stream anchor
//	    holds one record per seq, no gap and no seq twice; at least N Stages
//
// It is a check's step source too: the output is what expect reads.
type recordsStep struct {
	Record  *recordRef     `yaml:"record,omitempty"`
	Streams string         `yaml:"streams,omitempty"`
	Trust   string         `yaml:"trust,omitempty"`
	Bundle  *recordBundle  `yaml:"bundle,omitempty"`
	Stats   *recordStats   `yaml:"stats,omitempty"`
	Verify  *recordsVerify `yaml:"verify,omitempty"`
}

type recordRef struct {
	Namespace string `yaml:"namespace"`
	Operation string `yaml:"operation"`
	Stage     string `yaml:"stage"`
}

type recordBundle struct {
	From string `yaml:"from"`
	Edit string `yaml:"edit"`
	Key  string `yaml:"key,omitempty"`
	Out  string `yaml:"out"`
}

type recordStats struct {
	Repository string `yaml:"repository"`
	Dir        string `yaml:"dir"`
}

type recordsVerify struct {
	Trust      string `yaml:"trust"`
	Kubeconfig string `yaml:"kubeconfig"`
	Min        int    `yaml:"min,omitempty"`
}

const (
	operationPredicate = "delivery.pacto.trianalab.io/operation/v1"
	inTotoType         = "application/vnd.in-toto+json"
)

func init() { register("records", func() Typed { return &recordsStep{} }) }

func (rs *recordsStep) Validate() []error {
	n := 0
	for _, set := range []bool{rs.Record != nil, rs.Bundle != nil, rs.Stats != nil, rs.Verify != nil} {
		if set {
			n++
		}
	}
	if n != 1 {
		return []error{errors.New("records takes exactly one of record, bundle, stats and verify")}
	}
	if rs.Record != nil && (rs.Streams == "" || rs.Trust == "") {
		return []error{errors.New("records record needs streams and trust")}
	}
	return nil
}

func (rs *recordsStep) Run(ctx context.Context, r *Runner, s *scope, a Action) error {
	res, err := rs.Result(ctx, r, s, a)
	if err != nil {
		return err
	}
	return r.finish(s, a, res)
}

func (rs *recordsStep) Result(ctx context.Context, r *Runner, s *scope, _ Action) (Result, error) {
	switch {
	case rs.Record != nil:
		f, err := s.expandAll([]string{rs.Record.Namespace, rs.Record.Operation, rs.Record.Stage, rs.Streams, rs.Trust})
		if err != nil {
			return Result{}, err
		}
		return r.recordOf(ctx, s, f[0], f[1], f[2], f[3], f[4])
	case rs.Bundle != nil:
		f, err := s.expandAll([]string{rs.Bundle.From, rs.Bundle.Edit, rs.Bundle.Key, rs.Bundle.Out})
		if err != nil {
			return Result{}, err
		}
		return Result{Stdout: f[3]}, r.editBundle(ctx, s, f[0], f[1], f[2], f[3])
	case rs.Stats != nil:
		f, err := s.expandAll([]string{rs.Stats.Repository, rs.Stats.Dir})
		if err != nil {
			return Result{}, err
		}
		return r.statsProblems(ctx, s, f[0], f[1])
	}
	f, err := s.expandAll([]string{rs.Verify.Trust, rs.Verify.Kubeconfig})
	if err != nil {
		return Result{}, err
	}
	return r.verifyStreams(ctx, s, f[0], f[1], rs.Verify.Min)
}

// recordOf fetches OP's operation record from ST's stream anchor, has
// cosign verify it and returns its statement.
func (r *Runner) recordOf(ctx context.Context, s *scope, ns, name, st, streams, trust string) (Result, error) {
	var op map[string]any
	err := r.poll(ctx, 120*time.Second, 3*time.Second, fmt.Sprintf("%s/%s is recorded", ns, name), func() (bool, string, error) {
		var err error
		op, err = r.kubeJSON(ctx, s, "operation", name, "-n", ns)
		return str(op, "status", "record", "digest") != "", str(op, "status"), err
	})
	if err != nil {
		return Result{}, err
	}
	stage, err := r.kubeJSON(ctx, s, "stage", st, "-n", ns)
	if err != nil {
		return Result{}, err
	}
	anchor := str(stage, "status", "stream", "anchor")
	anchor = anchor[strings.LastIndex(anchor, "@")+1:]
	refs, err := r.orasJSON(ctx, s, "discover", "--plain-http", "--format", "json", streams+"@"+anchor)
	if err != nil {
		return Result{}, err
	}
	uid := str(op, "metadata", "uid")
	manifests := descriptors(refs, func(d map[string]any) bool {
		ann, _ := d["annotations"].(map[string]any)
		return ann["dev.pacto.uid"] == uid && ann["dev.sigstore.bundle.predicateType"] == operationPredicate
	})
	if len(manifests) == 0 {
		return Result{}, fail("the anchor %s holds the record of %s/%s", str(refs), anchor, ns, name)
	}
	file := filepath.Join(s.because("${WORK}"), "record-"+uid+".json")
	if err := r.fetchLayer(ctx, s, streams, manifests[0], file); err != nil {
		return Result{}, err
	}
	if res := r.runIn(ctx, s, "", nil, "", "cosign", "verify-blob-attestation", "--bundle", file, "--key", trust, "--type", operationPredicate,
		"--insecure-ignore-tlog", "--digest", strings.TrimPrefix(anchor, "sha256:"), "--digestAlg", "sha256"); !res.ok() {
		return Result{}, fail("cosign verifies the record of %s/%s", res.combined(), ns, name)
	}
	payload, err := bundlePayload(file)
	return Result{Stdout: string(payload)}, err
}

// orasJSON runs oras and decodes its JSON answer.
func (r *Runner) orasJSON(ctx context.Context, s *scope, args ...string) (map[string]any, error) {
	res := r.runIn(ctx, s, "", nil, "", append([]string{"oras"}, args...)...)
	var m map[string]any
	if !res.ok() || json.Unmarshal([]byte(res.Stdout), &m) != nil {
		return nil, fail("oras %s answers JSON", res.combined(), strings.Join(args, " "))
	}
	return m, nil
}

// fetchLayer writes the first layer of repo@manifest to file.
func (r *Runner) fetchLayer(ctx context.Context, s *scope, repo, manifest, file string) error {
	m, err := r.orasJSON(ctx, s, "manifest", "fetch", "--plain-http", repo+"@"+manifest)
	if err != nil {
		return err
	}
	layers, _ := m["layers"].([]any)
	if len(layers) == 0 {
		return fail("%s@%s has a layer", str(m), repo, manifest)
	}
	layer := str(layers[0].(map[string]any), "digest")
	if res := r.runIn(ctx, s, "", nil, "", "oras", "blob", "fetch", "--plain-http", "--output", file, repo+"@"+layer); !res.ok() {
		return fail("oras fetches %s@%s", res.combined(), repo, layer)
	}
	return nil
}

// descriptors are the digests, once each in the order found, of the
// objects anywhere under v that keep holds for.
func descriptors(v any, keep func(map[string]any) bool) []string {
	var out []string
	var walk func(any)
	walk = func(v any) {
		switch t := v.(type) {
		case map[string]any:
			if d, ok := t["digest"].(string); ok && keep(t) && !slices.Contains(out, d) {
				out = append(out, d)
			}
			for _, k := range sortedKeys(t) {
				walk(t[k])
			}
		case []any:
			for _, e := range t {
				walk(e)
			}
		}
	}
	walk(v)
	return out
}

// bundle is the part of a sigstore bundle a record's checks read.
type bundle struct {
	DSSE struct {
		Payload string `json:"payload"`
	} `json:"dsseEnvelope"`
}

func bundlePayload(file string) ([]byte, error) {
	b, err := os.ReadFile(file)
	if err != nil {
		return nil, err
	}
	var bd bundle
	if err := json.Unmarshal(b, &bd); err != nil {
		return nil, fail("%s is a sigstore bundle", err.Error(), file)
	}
	return base64.StdEncoding.DecodeString(bd.DSSE.Payload)
}

// editBundle writes from's record with its statement edited, signed again
// with key when one is given.
func (r *Runner) editBundle(ctx context.Context, s *scope, from, edit, key, out string) error {
	payload, err := bundlePayload(from)
	if err != nil {
		return err
	}
	res := r.runIn(ctx, s, "", nil, string(payload), "jq", "-cj", edit)
	if !res.ok() {
		return fail("jq %s edits the statement", res.combined(), edit)
	}
	edited := []byte(res.Stdout)
	var doc map[string]any
	if key == "" {
		raw, _ := os.ReadFile(from)
		_ = json.Unmarshal(raw, &doc)
		doc["dsseEnvelope"].(map[string]any)["payload"] = base64.StdEncoding.EncodeToString(edited)
	} else if doc, err = signedBundle(key, edited); err != nil {
		return err
	}
	b, _ := json.Marshal(doc)
	return os.WriteFile(out, b, 0o644)
}

// signedBundle signs payload as the recorder does: DSSE (its PAE) with the
// Ed25519 key in PEM, in a sigstore bundle naming the key by its hint.
func signedBundle(keyFile string, payload []byte) (map[string]any, error) {
	raw, err := os.ReadFile(keyFile)
	if err != nil {
		return nil, err
	}
	block, _ := pem.Decode(raw)
	if block == nil {
		return nil, fmt.Errorf("%s holds no PEM key", keyFile)
	}
	k, err := x509.ParsePKCS8PrivateKey(block.Bytes)
	if err != nil {
		return nil, err
	}
	priv, ok := k.(ed25519.PrivateKey)
	if !ok {
		return nil, fmt.Errorf("%s is not an Ed25519 key", keyFile)
	}
	spki, _ := x509.MarshalPKIXPublicKey(priv.Public())
	hint := sha256.Sum256(spki)
	pae := fmt.Sprintf("DSSEv1 %d %s %d %s", len(inTotoType), inTotoType, len(payload), payload)
	return map[string]any{
		"mediaType":            "application/vnd.dev.sigstore.bundle.v0.3+json",
		"verificationMaterial": map[string]any{"publicKey": map[string]string{"hint": hex.EncodeToString(hint[:])}},
		"dsseEnvelope": map[string]any{"payload": base64.StdEncoding.EncodeToString(payload), "payloadType": inTotoType,
			"signatures": []any{map[string]string{"sig": base64.StdEncoding.EncodeToString(ed25519.Sign(priv, []byte(pae)))}}},
	}, nil
}

// concludedOp is a concluded Operation a run record is owed for.
type concludedOp struct{ uid, name string }

// statsProblems fetches the run records of every service a concluded
// Operation names and lists the Operations without exactly one.
func (r *Runner) statsProblems(ctx context.Context, s *scope, repo, dir string) (Result, error) {
	list, err := r.kubeJSON(ctx, s, "operations", "-A")
	if err != nil {
		return Result{}, err
	}
	ops, services := concludedOps(list)
	if len(ops) == 0 {
		return Result{}, fail("a concluded operation of the run names a service", str(list))
	}
	runs := filepath.Join(dir, "runs")
	if err := os.MkdirAll(runs, 0o755); err != nil {
		return Result{}, err
	}
	if err := r.fetchRuns(ctx, s, repo, runs, services); err != nil {
		return Result{}, err
	}
	counts, err := countRuns(runs, filepath.Join(dir, "all.json"))
	if err != nil {
		return Result{}, err
	}
	problems := []string{}
	for _, o := range ops {
		if counts[o.uid] != 1 {
			problems = append(problems, fmt.Sprintf("%s: %s", o.name, words.Count(counts[o.uid], "record", "records")))
		}
	}
	out, _ := json.Marshal(problems)
	return Result{Stdout: string(out)}, nil
}

// concludedOps are the concluded Operations that name a service, and those
// services, once each.
func concludedOps(list map[string]any) ([]concludedOp, []string) {
	var ops []concludedOp
	var services []string
	for _, it := range items(list) {
		svc := str(it, "status", "policy", "service", "name")
		if str(it, "status", "phase") != "Concluded" || svc == "" {
			continue
		}
		ops = append(ops, concludedOp{str(it, "metadata", "uid"), str(it, "metadata", "namespace") + "/" + str(it, "metadata", "name")})
		if !slices.Contains(services, svc) {
			services = append(services, svc)
		}
	}
	return ops, services
}

// fetchRuns fetches into runs every run record under each service's
// pacto-stats-<sha256(service)> anchor not fetched before; a service with
// no anchor yet has none.
func (r *Runner) fetchRuns(ctx context.Context, s *scope, repo, runs string, services []string) error {
	for _, svc := range services {
		sum := sha256.Sum256([]byte(svc))
		refs, err := r.orasJSON(ctx, s, "discover", "--plain-http", "--format", "json", repo+":pacto-stats-"+hex.EncodeToString(sum[:]))
		if err != nil {
			continue
		}
		for _, m := range descriptors(refs, func(d map[string]any) bool { return d["artifactType"] == "application/vnd.pacto.run.v1" }) {
			file := filepath.Join(runs, strings.TrimPrefix(m, "sha256:")+".json")
			if st, err := os.Stat(file); err == nil && st.Size() > 0 {
				continue
			}
			if err := r.fetchLayer(ctx, s, repo, m, file); err != nil {
				return err
			}
		}
	}
	return nil
}

// countRuns counts the run records in runs by id and writes them all, as one
// JSON array, to all.
func countRuns(runs, all string) (map[string]int, error) {
	records, counts := []any{}, map[string]int{}
	files, _ := filepath.Glob(filepath.Join(runs, "*.json"))
	for _, f := range files {
		var rec map[string]any
		if b, err := os.ReadFile(f); err == nil && json.Unmarshal(b, &rec) == nil {
			records = append(records, rec)
			counts[str(rec, "id")]++
		}
	}
	b, _ := json.Marshal(records)
	return counts, os.WriteFile(all, b, 0o644)
}

// verifyStreams runs record verify on every Stage with a stream anchor.
func (r *Runner) verifyStreams(ctx context.Context, s *scope, trust, kubeconfig string, min int) (Result, error) {
	list, err := r.kubeJSON(ctx, s, "stages", "-A")
	if err != nil {
		return Result{}, err
	}
	n := 0
	for _, st := range items(list) {
		if str(st, "status", "stream", "anchor") == "" {
			continue
		}
		ns, name, seq := str(st, "metadata", "namespace"), str(st, "metadata", "name"), str(st, "status", "stream", "seq")
		c, err := r.command(ctx, s, []string{"delivery", "--trust", trust, "record", "verify", "-n", ns, "--stage", name, "--output-format", "json"},
			true, "", "", "", map[string]string{"KUBECONFIG": kubeconfig})
		if err != nil {
			return Result{}, err
		}
		res := r.cmd.Run(ctx, c)
		var v struct {
			OK      bool `json:"ok"`
			Records []struct {
				Kind string `json:"kind"`
				Seq  int    `json:"seq"`
			} `json:"records"`
		}
		if !res.ok() || json.Unmarshal([]byte(res.Stdout), &v) != nil {
			return Result{}, fail("record verify passes on %s/%s", res.combined(), ns, name)
		}
		seen := map[int]bool{}
		for _, rec := range v.Records {
			if rec.Kind == "gap" || seen[rec.Seq] {
				return Result{}, fail("the records of %s/%s hold no gap and no seq twice", res.Stdout, ns, name)
			}
			seen[rec.Seq] = true
		}
		if want := orDefault(seq, "0"); !v.OK || fmt.Sprint(len(v.Records)) != want {
			return Result{}, fail("the records of %s/%s match its %s seqs", res.Stdout, ns, name, want)
		}
		n++
	}
	if n < min {
		return Result{}, fail("at least %d Stages have a stream anchor", fmt.Sprint(n), min)
	}
	return Result{Stdout: fmt.Sprint(n)}, nil
}
