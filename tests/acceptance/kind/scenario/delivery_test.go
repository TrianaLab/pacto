package main

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"context"
	"errors"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// first puts a rule before every other.
func (f *fake) first(match string, results ...Result) *fake {
	f.rules = append([]*rule{{match: match, results: results}}, f.rules...)
	return f
}

const deliveryVars = "vars: {PACTO: pacto, REG_HOST: reg:5000, CATALOG_ORG: acme, GROUP: g.io, SIGN_BIN: signer, KEYS: /keys, LOCAL_REG_PORT: '5000', CI_SUBJECT: ci, SOURCE: src, PACTO_CHART: /chart, NS: ns, DNS: dns}\n"

const (
	opsList = `{"items":[
 {"metadata":{"name":"p1"},"spec":{"stage":"shop-staging","type":"delivery.pacto.trianalab.io/promote","params":{"to":"sha256:d1"}}},
 {"metadata":{"name":"v1"},"spec":{"stage":"shop-staging","type":"delivery.pacto.trianalab.io/provision","params":{"to":"oci://reg/acme/shop@sha256:c1"}}}]}`
	heldVerify = `{"status":{"phase":"Held","reason":"VerifyUnknown","question":"accept?","plan":{"floor":{"decision":"approve","unknowns":[{"gate":"verify","check":"pacto.runtime"}]}}}}`
	heldPre    = `{"status":{"phase":"Held","question":"ship?","plan":{"floor":{"decision":"approve"}}}}`
	succeeded  = `{"status":{"phase":"Concluded","outcome":"Succeeded","verification":"Verified"}}`
	unverified = `{"status":{"phase":"Concluded","outcome":"Succeeded","verification":"Unverified"}}`
)

func deliveryFake() *fake {
	return (&fake{}).
		on("oras tag", ok("")).
		on("get stage shop-staging -n team-a", ok(`{"status":{"published":[]}}`), ok(`{"status":{"published":["sha256:d1"],"pointer":"sha256:d1"}}`)).
		on("get operations -n team-a", ok(opsList)).
		on("get operation p1 ", ok(heldPre), ok(heldPre), ok(heldVerify), ok(succeeded)).
		on("get operation v1 ", ok(unverified)).
		on("delivery approve", ok(""))
}

const deliverAction = `      - deliver: {service: shop, environment: staging, namespace: team-a, version: 0.1.0, repository: acme/apps/shop-staging, artifact: "sha256:d1", contract: "oci://reg/acme/shop@sha256:c1"}
        save: OP
      - pass: provision ${OP}
`

// kubeconfigOf is the KUBECONFIG a call reads (the last one set).
func kubeconfigOf(c Cmd) string {
	kc := ""
	for _, e := range c.Env {
		if v, ok := strings.CutPrefix(e, "KUBECONFIG="); ok {
			kc = v
		}
	}
	return kc
}

func TestDeliver(t *testing.T) {
	f := deliveryFake().on("config view", ok(`{"clusters":[{"cluster":{}}],"users":[{"user":{}}]}`))
	tr := newRawRunner(t, strings.Replace(steps(deliverAction), "steps:", deliveryVars+"steps:", 1), f, registry())
	if fl := tr.failure(t); fl != nil {
		t.Fatal(fl)
	}
	if !strings.Contains(tr.out.String(), "PASS: provision v1") || !strings.Contains(tr.out.String(), "p1 is held (ship?): carol approves") {
		t.Errorf("out %s", tr.out.String())
	}
	var approvals []string
	for _, c := range f.calls {
		if j := strings.Join(c.Argv, " "); strings.Contains(j, "delivery approve") {
			approvals = append(approvals, j)
		}
	}
	if len(approvals) != 2 || !strings.Contains(approvals[0], "--decision approve") || !strings.Contains(approvals[1], "--decision accept-unknown --note the kind run approves --accept-unknown verify/pacto.runtime") ||
		!strings.HasPrefix(approvals[0], "pacto delivery approve p1 -n team-a --keyless=false") {
		t.Errorf("approvals %v", approvals)
	}
	if tag := strings.Join(f.call(t, "oras tag").Argv, " "); !strings.HasSuffix(tag, "/acme/apps/shop-staging@sha256:d1 0.1.0") {
		t.Errorf("tag %s", tag)
	}

	// On a named cluster every call of the delivery reads that cluster's kubeconfig.
	f = deliveryFake().on("config view", ok(`{"clusters":[{"cluster":{}}],"users":[{"user":{}}]}`))
	onB := strings.Replace(deliverAction, "        save: OP\n", "        cluster: b\n        save: OP\n", 1)
	tr = newRawRunner(t, strings.Replace(steps(onB), "steps:", deliveryVars+"clusters: {b: /kc-b}\nsteps:", 1), f, registry())
	if fl := tr.failure(t); fl != nil {
		t.Fatal(fl)
	}
	for _, c := range f.calls {
		if c.Argv[0] == "kubectl" && kubeconfigOf(c) != "/kc-b" {
			t.Errorf("%v reads %s", c.Argv, kubeconfigOf(c))
		}
	}
	for _, bad := range []string{"{b: /kc-b}", "{b: '${NOPE}'}"} {
		body := strings.Replace(steps(strings.Replace(onB, "cluster: b", "cluster: '${C:-b}'", 1)), "steps:", deliveryVars+"clusters: "+bad+"\nsteps:", 1)
		if bad == "{b: /kc-b}" {
			body = strings.Replace(body, "'${C:-b}'", "'${C:-c}'", 1)
		}
		if fl := newRawRunner(t, body, deliveryFake(), registry()).failure(t); fl == nil {
			t.Errorf("cluster %s: no failure", bad)
		}
	}
	if fl := newRawRunner(t, strings.Replace(steps(strings.Replace(onB, "cluster: b", "cluster: '${NOPE}'", 1)), "steps:", deliveryVars+"clusters: {b: /kc-b}\nsteps:", 1), deliveryFake(), registry()).failure(t); fl == nil {
		t.Error("an undefined cluster: no failure")
	}

	noProv := strings.Replace(deliverAction, `contract: "oci://reg/acme/shop@sha256:c1"}`, `noProvision: true, approver: dave}`, 1)
	tr = newRawRunner(t, strings.Replace(steps(noProv), "steps:", deliveryVars+"steps:", 1), deliveryFake().on("config view", ok(`{"clusters":[{"cluster":{}}],"users":[{"user":{}}]}`)), registry())
	if fl := tr.failure(t); fl != nil || !strings.Contains(tr.out.String(), "PASS: provision p1") || !strings.Contains(tr.out.String(), "dave approves") {
		t.Fatalf("noProvision: %v %s", fl, tr.out.String())
	}
}

func TestDeliverFailures(t *testing.T) {
	cfg := ok(`{"clusters":[{"cluster":{}}],"users":[{"user":{}}]}`)
	for name, tc := range map[string]struct {
		override func(*fake)
		action   string
		want     string
	}{
		"tag":        {func(f *fake) { f.first("oras tag", bad("denied")) }, "", "oras tags shop 0.1.0 for staging: got denied"},
		"published":  {func(f *fake) { f.first("get stage", ok(`{"status":{"published":["sha256:other"]}}`)) }, "", `within 4m30s, shop 0.1.0 reaches status.published of team-a/shop-staging: got ["sha256:other"]`},
		"stage err":  {func(f *fake) { f.first("get stage", Result{Exit: -1, Err: errors.New("down")}) }, "", "down"},
		"no promote": {func(f *fake) { f.first("get operations", ok(`{"items":[]}`)) }, "", "a promote Operation of team-a/shop-staging to sha256:d1 appears: got none"},
		"ops err":    {func(f *fake) { f.first("get operations", Result{Exit: -1, Err: errors.New("gone")}) }, "", "gone"},
		"rolled back": {func(f *fake) {
			f.first("get operation p1 ", ok(`{"status":{"phase":"Concluded","outcome":"RolledBack"}}`))
		}, "", "team-a/p1 concludes Succeeded/"},
		"unreadable": {func(f *fake) { f.first("get operation p1 ", bad("NotFound")) }, "", "the Operation team-a/p1 can be read: got NotFound"},
		"never":      {func(f *fake) { f.first("get operation p1 ", ok(`{"status":{"phase":"Running"}}`)) }, "", "within 15m0s, team-a/p1 concludes"},
		"approve":    {func(f *fake) { f.first("delivery approve", bad("forbidden")) }, "", "carol approves team-a/p1: got forbidden"},
		"pointer": {func(f *fake) {
			f.first("get stage", ok(`{"status":{"published":["sha256:d1"],"pointer":"sha256:old"}}`))
		}, "", "team-a/shop-staging points at sha256:d1: got sha256:old"},
		"pointer err": {func(f *fake) {
			f.first("get stage", ok(`{"status":{"published":["sha256:d1"]}}`), Result{Exit: -1, Err: errors.New("lost")})
		}, "", "lost"},
		"provision":     {func(f *fake) { f.first("get operation v1 ", ok(succeeded)) }, "", "team-a/v1 concludes Succeeded/Unverified"},
		"provision err": {func(f *fake) { f.first("get operation v1 ", bad("x")) }, "", "the Operation team-a/v1 can be read"},
		"no provision": {func(f *fake) {
			f.first("get operations", ok(`{"items":[{"metadata":{"name":"p1"},"spec":{"stage":"shop-staging","type":"delivery.pacto.trianalab.io/promote","params":{"to":"sha256:d1"}}}]}`))
		}, "", "a provision Operation of team-a/shop-staging to oci://reg/acme/shop@sha256:c1 appears"},
		"expand":     {nil, "      - deliver: {service: '${NOPE}', environment: e, namespace: n, version: v, repository: r, artifact: a}\n", "undefined variable"},
		"approve as": {func(f *fake) { f.first("config view", ok("{}")) }, "", "names a cluster and a user to impersonate carol"},
	} {
		t.Run(name, func(t *testing.T) {
			f := deliveryFake().on("config view", cfg)
			if tc.override != nil {
				tc.override(f)
			}
			action := tc.action
			if action == "" {
				action = deliverAction
			}
			fl := newRawRunner(t, strings.Replace(steps(action), "steps:", deliveryVars+"steps:", 1), f, registry()).failure(t)
			if fl == nil || !strings.Contains(fl.Error(), tc.want) {
				t.Fatalf("%v, want %q", fl, tc.want)
			}
		})
	}
	// LREG and PACTO are read when used.
	for _, missing := range []string{"LREG", "PACTO"} {
		tr := newRawRunner(t, strings.Replace(steps(deliverAction), "steps:", deliveryVars+"steps:", 1), deliveryFake().on("config view", cfg), registry())
		delete(tr.vars.saved, missing)
		delete(tr.vars.vars.Values, missing)
		if fl := tr.failure(t); fl == nil || !strings.Contains(fl.Error(), "undefined variable "+missing) {
			t.Fatalf("no %s: %v", missing, fl)
		}
	}
	tr := newRawRunner(t, strings.Replace(steps(deliverAction), "steps:", deliveryVars+"steps:", 1), deliveryFake(), registry())
	tr.sleep = func(context.Context, time.Duration) error { return context.Canceled }
	if fl := tr.failure(t); fl == nil || !strings.Contains(fl.Error(), "context canceled") {
		t.Fatalf("canceled poll: %v", fl)
	}
}

func TestArtifact(t *testing.T) {
	var pushed []byte
	f := &fake{}
	f.rules = append(f.rules, &rule{match: "oras push", results: []Result{ok("sha256:art\n")}})
	tr := newRawRunner(t, steps(`      - artifact:
          ref: ${LREG}/acme/apps/shop:held-0.1.0
          mediaType: application/vnd.cncf.flux.content.v1.tar+gzip
          files: {deployment.yaml: "kind: Deployment\n", pacto.yaml: "kind: Pacto\n"}
          annotations: {b: "2", a: "1"}
        save: D
      - pass: ${D}
`), f, registry())
	tr.cmd = recordFile{f, &pushed}
	if fl := tr.failure(t); fl != nil {
		t.Fatal(fl)
	}
	args := strings.Join(f.call(t, "oras push").Argv, " ")
	if !strings.Contains(args, "--annotation a=1 --annotation b=2 ") || !strings.HasSuffix(args, ".tgz:application/vnd.cncf.flux.content.v1.tar+gzip") {
		t.Errorf("args %s", args)
	}
	if !strings.Contains(tr.out.String(), "PASS: sha256:art") {
		t.Errorf("save: %s", tr.out.String())
	}
	gz, err := gzip.NewReader(bytes.NewReader(pushed))
	if err != nil {
		t.Fatal(err)
	}
	tw := tar.NewReader(gz)
	var names []string
	for {
		h, err := tw.Next()
		if err == io.EOF {
			break
		}
		names = append(names, h.Name)
	}
	if strings.Join(names, ",") != "deployment.yaml,pacto.yaml" {
		t.Errorf("tar %v", names)
	}

}

func TestArtifactFailures(t *testing.T) {
	_ = t.TempDir() // the temp base exists before TMPDIR moves
	for name, tc := range map[string]struct {
		res  Result
		body string
		want string
	}{
		"push fails":  {bad("unauthorized"), "", "oras pushes the artifact"},
		"no digest":   {ok("done"), "", "names its digest: got done"},
		"annotations": {ok(""), "annotations: {a: '${NOPE}'}", "undefined variable"},
		"ref":         {ok(""), "ref: '${NOPE}'", "undefined variable"},
	} {
		t.Run(name, func(t *testing.T) {
			body := "      - artifact: {ref: r, mediaType: m, files: {a: b}}\n"
			if tc.body != "" {
				body = "      - artifact: {mediaType: m, files: {a: b}, " + tc.body + "}\n"
				if !strings.HasPrefix(tc.body, "ref") {
					body = strings.Replace(body, "{mediaType", "{ref: r, mediaType", 1)
				}
			}
			fl := newRawRunner(t, steps(body), (&fake{}).on("oras push", tc.res), nil).failure(t)
			if fl == nil || !strings.Contains(fl.Error(), tc.want) {
				t.Fatalf("%v, want %q", fl, tc.want)
			}
		})
	}
	t.Setenv("TMPDIR", "/nonexistent/tmp")
	if fl := newRawRunner(t, steps("      - artifact: {ref: r, mediaType: m, files: {a: b}}\n"), &fake{}, nil).failure(t); fl == nil || !strings.Contains(fl.Error(), "no such file") {
		t.Fatalf("no temp dir: %v", fl)
	}
}

// recordFile keeps the tarball an oras push names before it is removed.
type recordFile struct {
	*fake
	into *[]byte
}

func (r recordFile) Run(ctx context.Context, c Cmd) Result {
	for _, a := range c.Argv {
		if p, _, ok := strings.Cut(a, ".tgz:"); ok {
			*r.into, _ = os.ReadFile(p + ".tgz")
		}
	}
	return r.fake.Run(ctx, c)
}

// catalogRegistry serves the fixture catalog's copies under acme.
func catalogRegistry(missing string) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if missing != "" && strings.Contains(r.URL.Path, missing) {
			w.WriteHeader(http.StatusNotFound)
			return
		}
		w.Header().Set("Docker-Content-Digest", "sha256:"+strings.ReplaceAll(strings.TrimPrefix(r.URL.Path, "/v2/acme/"), "/", "_"))
	})
}

func TestSignAndResolvers(t *testing.T) {
	f := (&fake{}).on("get compositeresourcedefinitions", ok(`{"items":[
		{"spec":{"group":"g.io","names":{"plural":"queues"}}},{"spec":{"group":"other.io","names":{"plural":"x"}}},{"spec":{"group":"g.io","names":{"plural":"buckets"}}}]}`)).
		on("get deploy pacto-dashboard", bad("NotFound"))
	tr := newRawRunner(t, strings.Replace(steps(`      - sign: {offerings: [queue], refs: ["acme/apps/shop@${D}"]}
      - pass: ${ref:queue} ${ref:worker} ${kinds:g.io}
`), "steps:", deliveryVars+"steps:", 1), f, catalogRegistry(""))
	tr.vars.saved["D"] = "sha256:d"
	if fl := tr.failure(t); fl != nil {
		t.Fatal(fl)
	}
	line := strings.Join(f.call(t, "-subject").Argv, " ")
	if !strings.HasPrefix(line, "signer -root /keys/trusted_root.json -registry 127.0.0.1:5000 -subject ci -repository src acme/") ||
		!f.ran("helm upgrade pacto-operator /chart -n ns --reuse-values --set-file delivery.publishers.trustedRoot=/keys/trusted_root.json") {
		t.Errorf("sign line %s", line)
	}
	for _, want := range []string{"acme/interfaces/queue@sha256:interfaces_queue_manifests_1.0.0", "acme/adapters/queue/nats@sha256:", "acme/queue@sha256:queue_manifests_1.2.0", "acme/apps/shop@sha256:d"} {
		if !strings.Contains(line, want) {
			t.Errorf("sign line lacks %q: %s", want, line)
		}
	}
	if strings.Contains(line, "crossplane/queue") {
		t.Errorf("a package was signed: %s", line)
	}
	out := tr.out.String()
	if !strings.Contains(out, "PASS: oci://reg:5000/acme/queue:1.2.0@sha256:queue_manifests_1.2.0 oci://reg:5000/acme/worker:2.0.0@sha256:worker_manifests_2.0.0 queues.g.io,buckets.g.io") {
		t.Errorf("resolvers: %s", out)
	}
	if (catalogEntry{Kind: "package", Name: "q"}).repo() != "crossplane/q" {
		t.Error("package repo")
	}

}

func TestSignAndResolverFailures(t *testing.T) {
	for name, tc := range map[string]struct {
		pass, missing string
		f             *fake
		want          string
	}{
		"unknown fn":  {"${nope:x}", "", &fake{}, "no resolver nope"},
		"no entry":    {"${ref:absent}", "", &fake{}, "lists no offering or golden path absent"},
		"no digest":   {"${ref:queue}", "queue", &fake{}, "acme/queue:1.2.0 has no digest"},
		"no kinds":    {"${kinds:none.io}", "", (&fake{}).on("compositeresourcedefinitions", ok(`{"items":[]}`)), "serves no composite kind of none.io"},
		"kinds down":  {"${kinds:g.io}", "", (&fake{}).on("compositeresourcedefinitions", bad("no crd")), "the cluster's XRDs could not be read"},
		"sign digest": {"", "interfaces", &fake{}, "acme/interfaces/queue:1.0.0 has a digest to sign"},
		"sign refs":   {"", "", &fake{}, "undefined variable"},
	} {
		t.Run(name, func(t *testing.T) {
			action := "      - pass: '" + tc.pass + "'\n"
			if tc.pass == "" {
				action = "      - sign: {offerings: [queue], refs: ['${NOPE}']}\n"
			}
			fl := newRawRunner(t, strings.Replace(steps(action), "steps:", deliveryVars+"steps:", 1), tc.f, catalogRegistry(tc.missing)).failure(t)
			if fl == nil || !strings.Contains(fl.Error(), tc.want) {
				t.Fatalf("%v, want %q", fl, tc.want)
			}
		})
	}
	tr := newRawRunner(t, steps("      - pass: '${ref:queue}'\n"), &fake{}, catalogRegistry(""))
	if fl := tr.failure(t); fl == nil || !strings.Contains(fl.Error(), "undefined variable REG_HOST") {
		t.Fatalf("no REG_HOST: %v", fl)
	}
	tr = newRawRunner(t, steps("      - sign: {offerings: [queue]}\n"), &fake{}, catalogRegistry(""))
	if fl := tr.failure(t); fl == nil || !strings.Contains(fl.Error(), "undefined variable CATALOG_ORG") {
		t.Fatalf("no CATALOG_ORG: %v", fl)
	}
	for _, body := range []string{"entries: [", ""} {
		tr = newRawRunner(t, strings.Replace(steps("      - sign: {offerings: [queue]}\n"), "steps:", deliveryVars+"steps:", 1), &fake{}, catalogRegistry(""))
		p := filepath.Join(tr.root, "catalog", "starter", "catalog.yaml")
		if body == "" {
			_ = os.Remove(p)
		} else {
			_ = os.WriteFile(p, []byte(body), 0o644)
		}
		if fl := tr.failure(t); fl == nil {
			t.Fatalf("a broken catalog (%q) signed", body)
		}
		tr = newRawRunner(t, strings.Replace(steps("      - pass: '${ref:queue}'\n"), "steps:", deliveryVars+"steps:", 1), &fake{}, catalogRegistry(""))
		if body == "" {
			_ = os.Remove(filepath.Join(tr.root, "catalog", "starter", "catalog.yaml"))
		} else {
			_ = os.WriteFile(filepath.Join(tr.root, "catalog", "starter", "catalog.yaml"), []byte(body), 0o644)
		}
		if fl := tr.failure(t); fl == nil {
			t.Fatalf("a broken catalog (%q) resolved", body)
		}
	}
}

const (
	retireOp = `{"status":{"phase":"Concluded","plan":{"provision":{
		"changes":[{"action":"delete","deletionPolicy":"Orphan","name":"shop-jobs-staging","configuration":"jobs","kept":["StatefulSet.apps/shop-jobs-nats","Secret/shop-jobs-creds"]},
		           {"action":"update","name":"shop-files-staging","configuration":"files"}],
		"notes":[{"code":"DATA_KEPT","configuration":"jobs","next":"pacto delivery plan --type delete-data --configuration jobs"}]}}}}`
	xrds     = `{"items":[{"spec":{"group":"g.io","names":{"plural":"queues"}}}]}`
	leftObjs = `{"items":[{"kind":"StatefulSet","metadata":{"name":"shop-jobs-nats"}},{"kind":"Pod","metadata":{"name":"shop-jobs-nats-0"}},{"kind":"Secret","metadata":{"name":"shop-jobs-creds"}}]}`
	ddPlan   = `{"provision":{"changes":[{"kept":["StatefulSet/shop-jobs-nats"]}]},"floor":{"human":true},"verdicts":[{"gate":"pacto.destructive","citation":{"code":"DestructiveNeedsPerson"}}]}`
	ddDone   = `{"status":{"phase":"Concluded","outcome":"Succeeded","verification":"Verified","approvals":[{"by":"carol","decision":"approve"}]}}`
)

func retireFake() *fake {
	return (&fake{}).
		on("get operation r1 ", ok(retireOp)).
		on("compositeresourcedefinitions", ok(xrds)).
		on("get queues.g.io -n team-a -l", ok(`{"items":[{"kind":"Queue","metadata":{"name":"shop-jobs-staging"}}]}`), ok(`{"items":[]}`)).
		on("ingresses -n team-a -l", ok(leftObjs)).
		on("get Pod/shop-jobs-nats-0 -n team-a", ok(`{"metadata":{"ownerReferences":[{"kind":"StatefulSet","name":"shop-jobs-nats"}]}}`)).
		on("all,secrets,configmaps,pvc -n team-a -l crossplane.io/composite=shop-jobs-staging", ok(`{"items":[{"metadata":{"name":"cm","ownerReferences":[{"kind":"Deployment","apiVersion":"apps/v1","controller":true}]}}]}`)).
		on("get ", bad("the server doesn't have a resource type"))
}

const retiredAction = "      - retired: {namespace: team-a, service: shop, environment: staging, operation: r1}\n"

func TestRetired(t *testing.T) {
	tr := newRawRunner(t, strings.Replace(steps(retiredAction), "steps:", deliveryVars+"steps:", 1), retireFake(), nil)
	if fl := tr.failure(t); fl != nil {
		t.Fatal(fl)
	}
	if !strings.Contains(tr.out.String(), "PASS: retiring shop in staging left nothing but what its result lists as kept: Secret/shop-jobs-creds StatefulSet/shop-jobs-nats") {
		t.Errorf("out %s", tr.out.String())
	}
}

// TestRetiredAlso: what an earlier Operation's Orphan delete kept is kept
// too, and that Operation is read and checked like the retire.
func TestRetiredAlso(t *testing.T) {
	const r0 = `{"status":{"plan":{"provision":{"changes":[{"action":"delete","deletionPolicy":"Orphan","name":"shop-cache-staging","configuration":"cache","kept":["Secret/shop-cache-creds"]}],` +
		`"notes":[{"code":"DATA_KEPT","configuration":"cache","next":"pacto delivery plan --type delete-data --configuration cache"}]}}}}`
	action := strings.Replace(retiredAction, "operation: r1}", "operation: r1, also: [r0]}", 1)
	alsoFake := func() *fake {
		return retireFake().
			first("get operation r0 ", ok(r0)).
			first("ingresses -n team-a -l", ok(`{"items":[{"kind":"Secret","metadata":{"name":"shop-cache-creds"}},{"kind":"Secret","metadata":{"name":"shop-jobs-creds"}}]}`)).
			first("crossplane.io/composite=shop-cache-staging", ok(`{"items":[]}`))
	}
	tr := newRawRunner(t, strings.Replace(steps(action), "steps:", deliveryVars+"steps:", 1), alsoFake(), nil)
	if fl := tr.failure(t); fl != nil {
		t.Fatal(fl)
	}
	if !strings.Contains(tr.out.String(), "kept: Secret/shop-jobs-creds StatefulSet/shop-jobs-nats Secret/shop-cache-creds") {
		t.Errorf("out %s", tr.out.String())
	}
	for name, tc := range map[string]struct {
		action string
		f      *fake
		want   string
	}{
		"unread":   {action, retireFake(), "the Operation team-a/r0 can be read"},
		"no note":  {action, alsoFake().first("get operation r0 ", ok(strings.Replace(r0, `"DATA_KEPT"`, `"X"`, 1))), "names the delete-data for what cache keeps"},
		"variable": {strings.Replace(action, "[r0]", "[\"${NOPE}\"]", 1), alsoFake(), "undefined variable NOPE"},
	} {
		t.Run(name, func(t *testing.T) {
			fl := newRawRunner(t, strings.Replace(steps(tc.action), "steps:", deliveryVars+"steps:", 1), tc.f, nil).failure(t)
			if fl == nil || !strings.Contains(fl.Error(), tc.want) {
				t.Fatalf("%v, want %q", fl, tc.want)
			}
		})
	}
}

func TestRetiredFailures(t *testing.T) {
	for name, tc := range map[string]struct {
		override func(*fake)
		want     string
	}{
		"unread": {func(f *fake) { f.first("get operation r1 ", bad("NotFound")) }, "the Operation team-a/r1 can be read"},
		"no kept list": {func(f *fake) {
			f.first("get operation r1 ", ok(`{"status":{"plan":{"provision":{"changes":[{"action":"delete","deletionPolicy":"Orphan","configuration":"jobs"}]}}}}`))
		}, "the retire team-a/r1 lists what jobs keeps"},
		"no note": {func(f *fake) {
			f.first("get operation r1 ", ok(`{"status":{"plan":{"provision":{"changes":[{"action":"delete","deletionPolicy":"Orphan","configuration":"jobs","kept":["Secret/x"]}]}}}}`))
		}, "the retire team-a/r1 names the delete-data for what jobs keeps"},
		"left over": {func(f *fake) {
			f.first("ingresses -n team-a -l", ok(`{"items":[{"kind":"ConfigMap","metadata":{"name":"stray"}}]}`)).first("get ConfigMap/stray", ok(`{"metadata":{}}`))
		}, "leaves nothing but what its result lists as kept (Secret/shop-jobs-creds StatefulSet/shop-jobs-nats): got ConfigMap/stray"},
		"composite": {func(f *fake) {
			f.first("get queues.g.io -n team-a -l", ok(`{"items":[{"kind":"Queue","metadata":{"name":"q"}}]}`))
		}, "got Queue/q"},
		"left err": {func(f *fake) {
			f.first("ingresses -n team-a", Result{Exit: -1, Err: errors.New("api down")})
		}, "api down"},
		"kinds err": {func(f *fake) { f.first("compositeresourcedefinitions", bad("no")) }, "the cluster's XRDs could not be read"},
		"owner err": {func(f *fake) {
			f.first("get Pod/shop-jobs-nats-0", Result{Exit: -1, Err: errors.New("owner lookup")})
		}, "owner lookup"},
		"still owned": {func(f *fake) {
			f.first("crossplane.io/composite=shop-jobs-staging", ok(`{"items":[{"metadata":{"name":"cm","ownerReferences":[{"kind":"Queue","apiVersion":"g.io/v1","controller":true}]}}]}`))
		}, "the orphaned objects of shop-jobs-staging no longer belong to its deleted composite: got cm"},
		"orphan err": {func(f *fake) {
			f.first("crossplane.io/composite=shop-jobs-staging", Result{Exit: -1, Err: errors.New("orphan list")})
		}, "orphan list"},
	} {
		t.Run(name, func(t *testing.T) {
			f := retireFake()
			tc.override(f)
			fl := newRawRunner(t, strings.Replace(steps(retiredAction), "steps:", deliveryVars+"steps:", 1), f, nil).failure(t)
			if fl == nil || !strings.Contains(fl.Error(), tc.want) {
				t.Fatalf("%v, want %q", fl, tc.want)
			}
		})
	}
	if fl := newRawRunner(t, steps(retiredAction), retireFake(), nil).failure(t); fl == nil || !strings.Contains(fl.Error(), "undefined variable GROUP") {
		t.Fatalf("no GROUP: %v", fl)
	}
	tr := newRawRunner(t, strings.Replace(steps(retiredAction), "steps:", deliveryVars+"steps:", 1), retireFake(), nil)
	ctx := context.Background()
	if ok, err := tr.keptOrOwned(ctx, tr.vars, "team-a", nil, "Gone/x"); ok || err != nil {
		t.Errorf("a missing object is neither kept nor an error: %t %v", ok, err)
	}
	chain := (&fake{}).on("get A/", ok(`{"metadata":{"ownerReferences":[{"kind":"A","name":"next"}]}}`))
	tr = newRawRunner(t, steps(retiredAction), chain, nil)
	if ok, err := tr.keptOrOwned(ctx, tr.vars, "team-a", []string{"B/x"}, "A/first"); ok || err != nil {
		t.Errorf("a five-deep chain with nothing kept: %t %v", ok, err)
	}
	if keptRef("StatefulSet.apps/x") != "StatefulSet/x" || keptRef("Secret/y") != "Secret/y" {
		t.Error("keptRef")
	}
	if controlledByComposite(map[string]any{}, "g.io") {
		t.Error("an object with no owners is controlled")
	}
}

func deleteKeptFake() *fake {
	f := retireFake()
	f.first("ingresses -n team-a -l", ok(`{"items":[]}`)).first("get queues.g.io -n team-a -l", ok(`{"items":[]}`))
	return f.first("delivery plan", ok(ddPlan)).
		first("delivery propose", ok(`{"operation":{"metadata":{"name":"dd1"}}}`)).
		first("get operation dd1 ", ok(ddDone)).
		first("-n team-a get StatefulSet/shop-jobs-nats", ok("still here"), bad("NotFound")).
		first("config view", ok(`{"clusters":[{"cluster":{}}],"users":[{"user":{}}]}`))
}

const deleteKeptAction = "      - deleteKept: {namespace: team-a, service: shop, environment: staging, configurations: [jobs], proposer: dave, approver: carol, evidenceURL: 'http://127.0.0.1:5679'}\n"

func TestDeleteKept(t *testing.T) {
	f := deleteKeptFake()
	tr := newRawRunner(t, strings.Replace(steps(deleteKeptAction), "steps:", deliveryVars+"steps:", 1), f, registry())
	if fl := tr.failure(t); fl != nil {
		t.Fatal(fl)
	}
	out := tr.out.String()
	if !strings.Contains(out, "PASS: delete-data team-a/dd1 (dave proposed, carol approved) deleted what retiring jobs kept: StatefulSet/shop-jobs-nats") || !strings.Contains(out, "PASS: nothing of shop is left in staging") {
		t.Errorf("out %s", out)
	}
	plan := f.call(t, "delivery plan")
	if !strings.Contains(strings.Join(plan.Argv, " "), "pacto delivery plan -n team-a --stage shop-staging --type delete-data --configuration jobs --output-format json") ||
		!strings.Contains(strings.Join(plan.Env, "\n"), "PACTO_EVIDENCE_SOURCE_URL=http://127.0.0.1:5679") {
		t.Errorf("plan %+v", plan)
	}
	for name, tc := range map[string]struct {
		override func(*fake)
		want     string
	}{
		"plan fails":   {func(f *fake) { f.first("delivery plan", bad("NotFound")) }, "dave plans the delete-data of jobs, listing what the retire kept: got NotFound"},
		"nothing kept": {func(f *fake) { f.first("delivery plan", ok(`{"provision":{"changes":[{}]}}`)) }, "listing what the retire kept"},
		"no person": {func(f *fake) {
			f.first("delivery plan", ok(`{"provision":{"changes":[{"kept":["x/y"]}]},"floor":{"human":false}}`))
		}, "the delete-data of jobs waits for a person (DestructiveNeedsPerson)"},
		"propose fails": {func(f *fake) { f.first("delivery propose", bad("forbidden")) }, "dave proposes the delete-data of jobs and names its Operation: got forbidden"},
		"no op name":    {func(f *fake) { f.first("delivery propose", ok(`{}`)) }, "names its Operation"},
		"failed": {func(f *fake) {
			f.first("get operation dd1 ", ok(`{"status":{"phase":"Concluded","outcome":"Failed"}}`))
		}, "team-a/dd1 concludes Succeeded/"},
		"no approval": {func(f *fake) {
			f.first("get operation dd1 ", ok(`{"status":{"phase":"Concluded","outcome":"Succeeded","approvals":[{"by":"dave","decision":"approve"}]}}`))
		}, "the delete-data team-a/dd1 ran with an approval by carol"},
		"kept stays": {func(f *fake) { f.first("-n team-a get StatefulSet/shop-jobs-nats", ok("here")) }, "the delete-data team-a/dd1 deletes StatefulSet/shop-jobs-nats: got StatefulSet/shop-jobs-nats is still there"},
		"left over": {func(f *fake) {
			f.first("ingresses -n team-a -l", ok(`{"items":[{"kind":"Secret","metadata":{"name":"s"}}]}`))
		}, "nothing of shop is left in staging once what the retire kept was deleted: got Secret/s"},
		"no config": {func(f *fake) { f.first("config view", ok("{}")) }, "impersonate dave"},
	} {
		t.Run(name, func(t *testing.T) {
			f := deleteKeptFake()
			tc.override(f)
			fl := newRawRunner(t, strings.Replace(steps(deleteKeptAction), "steps:", deliveryVars+"steps:", 1), f, registry()).failure(t)
			if fl == nil || !strings.Contains(fl.Error(), tc.want) {
				t.Fatalf("%v, want %q", fl, tc.want)
			}
		})
	}
	expandErr := strings.Replace(deleteKeptAction, "namespace: team-a", "namespace: '${NOPE}'", 1)
	if fl := newRawRunner(t, steps(expandErr), deleteKeptFake(), registry()).failure(t); fl == nil || !strings.Contains(fl.Error(), "undefined variable") {
		t.Fatalf("expand: %v", fl)
	}
	// The propose runs as the proposer too: its kubeconfig is made again.
	f = deleteKeptFake().first("config view", ok(`{"clusters":[{"cluster":{}}],"users":[{"user":{}}]}`), ok("{}"))
	if fl := newRawRunner(t, strings.Replace(steps(deleteKeptAction), "steps:", deliveryVars+"steps:", 1), f, registry()).failure(t); fl == nil || !strings.Contains(fl.Error(), "impersonate dave") {
		t.Fatalf("propose identity: %v", fl)
	}
}

func TestUncoveredEdges(t *testing.T) {
	// left reads GROUP when it is used.
	fl := newRawRunner(t, strings.Replace(steps(deleteKeptAction), "steps:", "vars: {PACTO: pacto, REG_HOST: r}\nsteps:", 1), deleteKeptFake(), registry()).failure(t)
	if fl == nil || !strings.Contains(fl.Error(), "undefined variable GROUP") {
		t.Fatalf("no GROUP: %v", fl)
	}
	// A port-forward on a cluster whose kubeconfig does not expand.
	tr := newRawRunner(t, header+"clusters: {m: '${NOPE}'}\nsteps: [{name: a, do: [{portForward: {namespace: n, target: t, local: '1', remote: '1'}, cluster: m}]}]\n", &fake{}, nil)
	if fl := tr.failure(t); fl == nil || !strings.Contains(fl.Error(), "undefined variable NOPE") {
		t.Fatalf("port-forward cluster: %v", fl)
	}
}

// A promote waiting for its resources has carol approve, once each, the
// provisions of its Stage held for a person.
func TestDeliverApprovesHeldProvisions(t *testing.T) {
	const (
		waiting = `{"spec":{"stage":"shop-staging"},"status":{"phase":"Running","message":"waiting for the resources the revision asks for"}}`
		held    = `{"items":[
 {"metadata":{"name":"v2"},"spec":{"stage":"shop-staging","type":"delivery.pacto.trianalab.io/provision"},"status":{"phase":"Held"}},
 {"metadata":{"name":"v3"},"spec":{"stage":"shop-staging","type":"delivery.pacto.trianalab.io/provision"},"status":{"phase":"Running"}},
 {"metadata":{"name":"v4"},"spec":{"stage":"other","type":"delivery.pacto.trianalab.io/provision"},"status":{"phase":"Held"}},
 {"metadata":{"name":"p2"},"spec":{"stage":"shop-staging","type":"delivery.pacto.trianalab.io/promote"},"status":{"phase":"Held"}}]}`
	)
	run := func(over func(*fake)) (*testRunner, *fake, error) {
		f := deliveryFake().on("config view", ok(`{"clusters":[{"cluster":{}}],"users":[{"user":{}}]}`)).
			first("get operation p1 ", ok(waiting), ok(waiting), ok(succeeded)).
			first("get operations.delivery.pacto.trianalab.io -n team-a", ok(held)).
			first("get operation v2 ", ok(heldPre))
		if over != nil {
			over(f)
		}
		tr := newRawRunner(t, strings.Replace(steps(deliverAction), "steps:", deliveryVars+"steps:", 1), f, registry())
		fl := tr.failure(t)
		if fl == nil {
			return tr, f, nil
		}
		return tr, f, fl
	}
	tr, f, err := run(nil)
	if err != nil {
		t.Fatal(err)
	}
	var approved []string
	for _, c := range f.calls {
		if j := strings.Join(c.Argv, " "); strings.Contains(j, "delivery approve") {
			approved = append(approved, j)
		}
	}
	if len(approved) != 1 || !strings.Contains(approved[0], "approve v2 -n team-a") || !strings.Contains(tr.out.String(), "p1 waits for its resources and v2 is held: carol approves") {
		t.Errorf("approved %v\n%s", approved, tr.out.String())
	}
	for name, tc := range map[string]struct {
		over func(*fake)
		want string
	}{
		"list":    {func(f *fake) { f.first("get operations.delivery", Result{Exit: -1, Err: errors.New("down")}) }, "down"},
		"read":    {func(f *fake) { f.first("get operation v2 ", bad("NotFound")) }, "the Operation team-a/v2 can be read"},
		"approve": {func(f *fake) { f.first("delivery approve v2", bad("forbidden")) }, "carol approves team-a/v2: got forbidden"},
	} {
		t.Run(name, func(t *testing.T) {
			if _, _, err := run(tc.over); err == nil || !strings.Contains(err.Error(), tc.want) {
				t.Fatalf("%v, want %q", err, tc.want)
			}
		})
	}
}

// leaveProvisions answers the promote's holds but leaves the held provision
// for a person and saves it; a promote that concludes first fails.
func TestDeliverLeavesHeldProvisions(t *testing.T) {
	const (
		waiting = `{"spec":{"stage":"shop-staging"},"status":{"phase":"Running","message":"waiting for the resources the revision asks for"}}`
		held    = `{"items":[{"metadata":{"name":"v2"},"spec":{"stage":"shop-staging","type":"delivery.pacto.trianalab.io/provision"},"status":{"phase":"Held"}}]}`
	)
	leave := strings.Replace(deliverAction, `contract: "oci://reg/acme/shop@sha256:c1"}`, `leaveProvisions: true}`, 1)
	run := func(promote ...Result) (*testRunner, *fake) {
		f := deliveryFake().on("config view", ok(`{"clusters":[{"cluster":{}}],"users":[{"user":{}}]}`)).
			first("get operation p1 ", promote...).
			first("get operations.delivery.pacto.trianalab.io -n team-a", ok(held))
		return newRawRunner(t, strings.Replace(steps(leave), "steps:", deliveryVars+"steps:", 1), f, registry()), f
	}
	tr, f := run(ok(heldPre), ok(waiting))
	if fl := tr.failure(t); fl != nil {
		t.Fatal(fl)
	}
	if out := tr.out.String(); !strings.Contains(out, "PASS: provision v2") || !strings.Contains(out, "p1 waits for its resources and v2 is held: nobody answers") || f.ran("approve v2") {
		t.Errorf("out %s", out)
	}
	tr, _ = run(ok(succeeded))
	if fl := tr.failure(t); fl == nil || !strings.Contains(fl.Error(), "team-a/p1 concludes before a provision of shop-staging is held") {
		t.Errorf("concluded first: %v", fl)
	}
	tr, _ = run(ok(waiting))
	tr.fake.first("get operations.delivery", Result{Exit: -1, Err: errors.New("down")})
	if fl := tr.failure(t); fl == nil || !strings.Contains(fl.Error(), "down") {
		t.Errorf("list: %v", fl)
	}
}
