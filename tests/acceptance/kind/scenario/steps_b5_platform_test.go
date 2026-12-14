package main

import (
	"encoding/base64"
	"encoding/json"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
)

const b5ProvisionedAction = "      - provisioned: {namespace: team-a, stage: shop-staging, contract: 'oci://reg/acme/shop@sha256:c1'%s}\n        save: OP\n      - pass: op ${OP}\n"

func b5ProvisionedRunner(t *testing.T, mode string, op ...Result) (*testRunner, *fake) {
	t.Helper()
	f := (&fake{}).on("get operations -n team-a", ok(opsList)).on("get operation v1 ", op...).
		on("config view", ok(`{"clusters":[{"cluster":{}}],"users":[{"user":{}}]}`)).on("delivery approve", ok(""))
	return b5Runner(t, strings.Replace(b5ProvisionedAction, "%s", mode, 1), f, nil), f
}

const (
	b5HeldRefused = `{"status":{"phase":"Held","plan":{"verdicts":[{"message":"other"},{"message":"host held by invoices in staging","citation":{"code":"HostNotAllowed","next":"pick a host"}}]}}}`
	b5HumanFloor  = `{"status":{"phase":"Concluded","outcome":"Succeeded","verification":"Unverified","plan":{"floor":{"human":true}}}}`
	b5Running     = `{"status":{"phase":"Running"}}`
)

func TestProvisioned(t *testing.T) {
	for name, tc := range map[string]struct {
		mode string
		op   []Result
		out  string
	}{
		"settles":  {"", []Result{ok(heldPre), ok(unverified)}, "v1 is held (ship?): carol approves"},
		"noPerson": {", noPerson: true", []Result{bad("NotFound"), ok(b5Running), ok(unverified)}, "PASS: op v1"},
		"held":     {", held: true", []Result{ok(b5Running), ok(heldPre)}, "PASS: op v1"},
		"refused":  {", refused: HostNotAllowed, text: held by", []Result{ok(b5Running), ok(b5HeldRefused)}, "v1: HostNotAllowed: host held by invoices in staging Next: pick a host"},
		"appeared": {", appeared: true", []Result{bad("never read")}, "PASS: op v1"},
	} {
		t.Run(name, func(t *testing.T) {
			tr, _ := b5ProvisionedRunner(t, tc.mode, tc.op...)
			b5Passes(t, tr)
			if !strings.Contains(tr.out.String(), tc.out) {
				t.Errorf("out %s", tr.out.String())
			}
		})
	}
	// An Operation named outright is not looked up.
	f := (&fake{}).on("get operation v9 ", ok(unverified))
	b5Passes(t, b5Runner(t, "      - provisioned: {namespace: team-a, operation: v9}\n", f, nil))
	if f.ran("get operations") {
		t.Error("looked the Operation up")
	}
}

func TestProvisionedFailures(t *testing.T) {
	concludedRejected := `{"status":{"phase":"Concluded","outcome":"Rejected","plan":{"verdicts":[{"message":"m","citation":{"code":"Other"}}]}}}`
	for name, tc := range map[string]struct {
		mode string
		op   []Result
		want string
	}{
		"human":      {", noPerson: true", []Result{ok(b5HumanFloor)}, "concludes Succeeded/Unverified and never asks a person"},
		"outcome":    {", noPerson: true", []Result{ok(succeeded)}, "concludes Succeeded/Unverified and never asks a person"},
		"never held": {", held: true", []Result{ok(b5Running)}, "within 3m0s, team-a/v1 is Held"},
		"other code": {", refused: HostNotAllowed", []Result{ok(concludedRejected)}, "cites HostNotAllowed"},
		"not held":   {", refused: HostNotAllowed", []Result{ok(b5Running)}, "within 4m0s, team-a/v1 is held or refused"},
		"rejected":   {"", []Result{ok(concludedRejected)}, "concludes Succeeded/Unverified"},
	} {
		t.Run(name, func(t *testing.T) {
			tr, _ := b5ProvisionedRunner(t, tc.mode, tc.op...)
			b5Fails(t, tr, tc.want)
		})
	}
	b5Fails(t, b5Runner(t, "      - provisioned: {namespace: team-a, stage: s, contract: 'oci://x@sha256:none'}\n",
		(&fake{}).on("get operations", ok(`{"items":[]}`)), nil), "a provision Operation of team-a/s")
	b5Fails(t, b5Runner(t, "      - provisioned: {namespace: '${NOPE}', operation: x}\n", &fake{}, nil), "undefined variable NOPE")
	for _, p := range []*provisionedStep{{Namespace: "n"}, {Namespace: "n", Operation: "o", Stage: "s", Contract: "c"}, {Namespace: "n", Operation: "o", Held: true, NoPerson: true}} {
		if len(p.Validate()) == 0 {
			t.Errorf("%+v validates", p)
		}
	}
	if len((&provisionedStep{Namespace: "n", Stage: "s", Contract: "c", Approver: "dave"}).Validate()) != 0 {
		t.Error("a settle with its approver does not validate")
	}
}

const b5Kubeconfig = `apiVersion: v1
clusters:
- name: vc
  cluster:
    server: https://preview.team.svc:443
    certificate-authority-data: Q0E=
- not-a-map
- name: bare
users: [{name: u, user: {token: t}}]
`

func b5VclusterRunner(t *testing.T, server string, secret Result) *testRunner {
	t.Helper()
	return b5Runner(t, "      - vcluster: {namespace: team, secret: preview-kubeconfig, server: '"+server+"', local: '5622'}\n        save: VC\n      - pass: ${VC}\n",
		(&fake{}).on("get secret preview-kubeconfig", secret), nil)
}

func TestVcluster(t *testing.T) {
	tr := b5VclusterRunner(t, "https://preview.team.svc:443", ok(base64.StdEncoding.EncodeToString([]byte(b5Kubeconfig))))
	b5Passes(t, tr)
	got := readOr(t, b5WorkFile(tr, "vcluster-preview-kubeconfig"))
	if !strings.Contains(got, "server: https://127.0.0.1:5622") || !strings.Contains(got, "tls-server-name: preview.team.svc") || !strings.Contains(got, "token: t") {
		t.Errorf("kubeconfig:\n%s", got)
	}
	enc := func(s string) Result { return ok(base64.StdEncoding.EncodeToString([]byte(s))) }
	for name, tc := range map[string]struct {
		server string
		secret Result
		want   string
	}{
		"missing":    {"https://preview.team.svc:443", bad("NotFound"), "the Secret team/preview-kubeconfig holds a kubeconfig"},
		"not base64": {"https://preview.team.svc:443", ok("%%%"), "holds a kubeconfig"},
		"server":     {"https://other:443", enc(b5Kubeconfig), "names the in-cluster server https://other:443"},
		"not yaml":   {"https://x:443", enc("server: https://x:443\n\t: ["), "is YAML"},
		"not https":  {"${PACTO}", enc(b5Kubeconfig), "is an https:// address"},
		"unset":      {"${NOPE}", enc(b5Kubeconfig), "undefined variable NOPE"},
	} {
		t.Run(name, func(t *testing.T) { b5Fails(t, b5VclusterRunner(t, tc.server, tc.secret), tc.want) })
	}
	tr = b5VclusterRunner(t, "https://preview.team.svc:443", enc(b5Kubeconfig))
	tr.vars.saved["WORK"] = filepath.Join(t.TempDir(), "missing")
	b5Fails(t, tr, "no such file or directory")
	if len((&vclusterStep{Server: "http://x"}).Validate()) == 0 || len((&vclusterStep{Server: "https://${H}"}).Validate()) != 0 {
		t.Error("vcluster validation")
	}
}

const b5ShareAction = `      - catalogShare: {repo: a/catalogs/a, name: a, entry: team-cache, ref: 'reg/a/offerings/team-cache@sha256:a', root: /keys/root-a.json,
          subject: ci-a, repository: 'https://github.com/a/platform', sign: ['a/offerings/x@sha256:b']}
        save: PACK
      - pass: ${PACK}
`

func TestCatalogShare(t *testing.T) {
	f := (&fake{}).on("oras push", ok("sha256:pack\n"))
	tr := b5Runner(t, b5ShareAction, f, nil)
	b5Passes(t, tr)
	push := strings.Join(f.call(t, "oras push").Argv, " ")
	sign := strings.Join(f.call(t, "signer").Argv, " ")
	if !strings.Contains(push, "127.0.0.1:1/a/catalogs/a:1.0.0 "+b5WorkFile(tr, "a-pack.json")+":application/vnd.pacto.catalog.v1+json") ||
		sign != "signer -root /keys/root-a.json -registry 127.0.0.1:1 -subject ci-a -repository https://github.com/a/platform a/catalogs/a@sha256:pack a/offerings/x@sha256:b" ||
		!strings.Contains(tr.out.String(), "PASS: sha256:pack") {
		t.Errorf("push %s sign %s out %s", push, sign, tr.out.String())
	}
	var pack map[string]any
	if err := json.Unmarshal([]byte(readOr(t, b5WorkFile(tr, "a-pack.json"))), &pack); err != nil || pack["name"] != "a" {
		t.Errorf("pack %v %v", pack, err)
	}
	for name, tc := range map[string]struct {
		f    *fake
		want string
	}{
		"push":   {(&fake{}).on("oras push", bad("denied")), "oras pushes the catalog a to a/catalogs/a"},
		"digest": {(&fake{}).on("oras push", ok("")), "names its digest"},
		"sign":   {(&fake{}).on("oras push", ok("sha256:p")).on("signer", bad("no")), "ci-a signs the catalog a"},
	} {
		t.Run(name, func(t *testing.T) { b5Fails(t, b5Runner(t, b5ShareAction, tc.f, nil), tc.want) })
	}
	b5Fails(t, b5Runner(t, strings.Replace(b5ShareAction, "repo: a/catalogs/a", "repo: '${NOPE}'", 1), &fake{}, nil), "undefined variable NOPE")
	b5Fails(t, b5Runner(t, strings.Replace(b5ShareAction, "a/offerings/x@sha256:b", "${NOPE}", 1), &fake{}, nil), "undefined variable NOPE")
	tr = b5Runner(t, b5ShareAction, &fake{}, nil)
	tr.vars.saved["WORK"] = filepath.Join(t.TempDir(), "missing")
	b5Fails(t, tr, "no such file or directory")
	for _, c := range []*catalogShareStep{{}, {Copied: "acme", Drop: "acme/q", Index: "acme/i"}, {Drop: "acme/q"}} {
		if len(c.Validate()) == 0 {
			t.Errorf("%+v validates", c)
		}
	}
}

// b5TagsRegistry serves each repository's tags (a repository it lacks: 404).
func b5TagsRegistry(tags map[string]string) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		repo := strings.TrimSuffix(strings.TrimPrefix(r.URL.Path, "/v2/"), "/tags/list")
		body, found := tags[repo]
		if !found {
			http.NotFound(w, r)
			return
		}
		_, _ = w.Write([]byte(`{"tags":` + body + `}`))
	})
}

func TestCatalogShareCopied(t *testing.T) {
	all := map[string]string{"acme/interfaces/queue": `["1.0.0"]`, "acme/adapters/queue/nats": `["1.0.0"]`, "acme/queue": `["1.2.0"]`,
		"acme/worker": `["2.0.0"]`, "acme/crossplane/queue": `["2.0.0"]`}
	tr := b5Runner(t, "      - catalogShare: {copied: acme}\n", &fake{}, b5TagsRegistry(all))
	b5Passes(t, tr)
	if !strings.Contains(tr.out.String(), "every row of the starter catalog is copied into acme: 5 entries") {
		t.Errorf("out %s", tr.out.String())
	}
	all["acme/queue"] = `["1.1.0","1.2.0"]`
	b5Fails(t, b5Runner(t, "      - catalogShare: {copied: acme}\n", &fake{}, b5TagsRegistry(all)), `the copy leaves acme/queue with the tags ["1.2.0"]: got ["1.1.0","1.2.0"]`)
	b5Fails(t, b5Runner(t, "      - catalogShare: {copied: acme}\n", &fake{}, nil), "connection refused")
	b5Fails(t, b5Runner(t, "      - catalogShare: {copied: '${NOPE}'}\n", &fake{}, nil), "undefined variable NOPE")
	tr = b5Runner(t, "      - catalogShare: {copied: acme}\n", &fake{}, b5TagsRegistry(all))
	_ = os.Remove(filepath.Join(tr.root, "catalog", "starter", "catalog.yaml"))
	b5Fails(t, tr, "no such file or directory")
}

// b5IndexRegistry serves acme/queue's tags and the index acme/pacto-index,
// whose v2 entry names acme/queue, until gone is set.
type b5IndexRegistry struct {
	mu   sync.Mutex
	gone bool
}

func (x *b5IndexRegistry) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	x.mu.Lock()
	gone := x.gone
	x.mu.Unlock()
	switch r.URL.Path {
	case "/v2/acme/queue/tags/list":
		if gone {
			http.NotFound(w, r)
			return
		}
		_, _ = w.Write([]byte(`{"tags":["2.0.0"]}`))
	case "/v2/acme/pacto-index/tags/list":
		if gone {
			_, _ = w.Write([]byte(`{"tags":["v1"]}`))
			return
		}
		_, _ = w.Write([]byte(`{"tags":["v1","v2"]}`))
	case "/v2/acme/pacto-index/manifests/v1":
		_, _ = w.Write([]byte(`{"layers":[{"digest":"sha256:l1"}]}`))
	case "/v2/acme/pacto-index/manifests/v2":
		_, _ = w.Write([]byte(`{"layers":[{"digest":"sha256:l1"},{"digest":"sha256:l2"}]}`))
	case "/v2/acme/pacto-index/blobs/sha256:l1":
		_, _ = w.Write([]byte(`{"entries":[{"ref":"reg/acme/bucket@sha256:b"}]}`))
	case "/v2/acme/pacto-index/blobs/sha256:l2":
		_, _ = w.Write([]byte(`{"entries":[{"ref":"reg/acme/queue@sha256:q"}]}`))
	}
}

const b5DropAction = "      - catalogShare: {drop: acme/queue, index: acme/pacto-index}\n"

func b5DropRunner(t *testing.T, reg http.Handler, deleted Result, flip func()) (*testRunner, *fake) {
	t.Helper()
	f := (&fake{}).on("oras manifest delete", deleted)
	tr := b5Runner(t, b5DropAction, f, reg)
	tr.cmd = &b5Hooked{fake: f, hook: func(c Cmd) {
		if strings.Contains(strings.Join(c.Argv, " "), "pacto-index:v2") {
			flip()
		}
	}}
	return tr, f
}

func TestCatalogShareDrop(t *testing.T) {
	reg := &b5IndexRegistry{}
	flip := func() { reg.mu.Lock(); reg.gone = true; reg.mu.Unlock() }
	tr, f := b5DropRunner(t, reg, ok(""), flip)
	b5Passes(t, tr)
	var deleted []string
	for _, c := range f.calls {
		deleted = append(deleted, c.Argv[len(c.Argv)-1])
	}
	if strings.Join(deleted, " ") != "127.0.0.1:"+strings.TrimPrefix(tr.vars.saved["LREG"], "127.0.0.1:")+"/acme/queue:2.0.0 "+tr.vars.saved["LREG"]+"/acme/pacto-index:v2" ||
		!strings.Contains(tr.out.String(), "dropped acme/queue and the acme/pacto-index entries naming it") {
		t.Errorf("deleted %v out %s", deleted, tr.out.String())
	}
	tr, _ = b5DropRunner(t, &b5IndexRegistry{}, ok(""), func() {})
	b5Fails(t, tr, "deleting acme/queue leaves no tag and no index entry")
	tr, _ = b5DropRunner(t, &b5IndexRegistry{}, bad("denied"), func() {})
	b5Fails(t, tr, "oras deletes acme/queue:2.0.0")
	for _, cut := range []string{"/acme/queue/tags", "/pacto-index/tags", "/manifests/v1", "/blobs/sha256:l1"} {
		tr, _ = b5DropRunner(t, b5Hijacker(cut, &b5IndexRegistry{}), ok(""), func() {})
		b5Fails(t, tr, `Get "http://`)
	}
	// The second read fails once the first deleted.
	reg = &b5IndexRegistry{}
	var cut sync.Once
	broken := false
	h := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		reg.mu.Lock()
		b := broken
		reg.mu.Unlock()
		if b && r.URL.Path == "/v2/acme/queue/tags/list" {
			b5Hijacker("/", reg).ServeHTTP(w, r)
			return
		}
		reg.ServeHTTP(w, r)
	})
	tr, _ = b5DropRunner(t, h, ok(""), func() { cut.Do(func() { reg.mu.Lock(); broken = true; reg.mu.Unlock() }) })
	b5Fails(t, tr, `Get "http://`)
	b5Fails(t, b5Runner(t, "      - catalogShare: {drop: '${NOPE}', index: i}\n", &fake{}, nil), "undefined variable NOPE")
}

const b5ArgoManifest = `spec:
  containers:
  - name: a
    image: quay.io/argoproj/argocd:v3.5.2
    imagePullPolicy: Always
  - name: r
    image: public.ecr.aws/docker/library/redis:8
`

// b5ArgoRunner runs platformArgoCD on f, the manifest download writing
// manifest (nothing when it is empty).
func b5ArgoRunner(t *testing.T, f *fake, manifest string) *testRunner {
	t.Helper()
	tr := b5Runner(t, "      - platformArgoCD: {cluster: kind-x}\n", f, nil)
	tr.cmd = &b5Hooked{fake: f, hook: func(c Cmd) {
		if c.Argv[0] == "curl" && manifest != "" {
			_ = os.WriteFile(c.Argv[3], []byte(manifest), 0o644)
		}
	}}
	return tr
}

func TestPlatformArgoCD(t *testing.T) {
	f := &fake{}
	tr := b5ArgoRunner(t, f, b5ArgoManifest)
	b5Passes(t, tr)
	got := readOr(t, b5WorkFile(tr, "argocd-core-install.yaml"))
	load := strings.Join(f.call(t, "kindload").Argv, " ")
	if strings.Contains(got, "Always") || !strings.Contains(load, "-cluster kind-x public.ecr.aws/docker/library/redis:8 quay.io/argoproj/argocd:v3.5.2") ||
		!f.ran("kubectl -n argocd scale deploy argocd-applicationset-controller --replicas=0") || f.ran("docker.io/library") {
		t.Errorf("manifest %s load %s", got, load)
	}
	// The mirrored image falls back to Docker Hub's official one.
	f = (&fake{}).first("docker pull public.ecr.aws/docker/library/redis:8", bad("throttled"))
	tr = b5ArgoRunner(t, f, b5ArgoManifest)
	b5Passes(t, tr)
	if !f.ran("docker tag docker.io/library/redis:8 public.ecr.aws/docker/library/redis:8") || !strings.Contains(tr.out.String(), "pulling docker.io/library/redis:8 instead") {
		t.Errorf("out %s", tr.out.String())
	}
}

func TestPlatformArgoCDFailures(t *testing.T) {
	for name, tc := range map[string]struct {
		f        *fake
		manifest string
		want     string
	}{
		"download":  {(&fake{}).on("curl", bad("404")), b5ArgoManifest, "download Argo CD v3.5.2 works within 3 attempts"},
		"no file":   {&fake{}, "", "no such file or directory"},
		"pull":      {(&fake{}).on("docker pull quay.io", bad("denied")), b5ArgoManifest, "pull quay.io/argoproj/argocd:v3.5.2 works within 3 attempts"},
		"hub":       {(&fake{}).on("docker pull", bad("denied")), "image: public.ecr.aws/docker/library/redis:8\n", "pull docker.io/library/redis:8 works within 3 attempts"},
		"tag":       {(&fake{}).on("docker pull public.ecr.aws", bad("x")).on("docker tag", bad("no")), "image: public.ecr.aws/docker/library/redis:8\n", "docker tags docker.io/library/redis:8"},
		"load":      {(&fake{}).on("kindload", bad("no node")), b5ArgoManifest, "load the images into the cluster"},
		"apply":     {(&fake{}).on("--server-side", bad("conflict")), b5ArgoManifest, "Argo CD's core install applies"},
		"discovery": {(&fake{}).on("appprojects.argoproj.io,applications.argoproj.io", bad("not served")), b5ArgoManifest, "argoproj.io reaches discovery"},
		"rollout":   {(&fake{}).on("statefulset/argocd-application-controller", bad("timeout")), b5ArgoManifest, "Argo CD's controller rolls out"},
	} {
		t.Run(name, func(t *testing.T) { b5Fails(t, b5ArgoRunner(t, tc.f, tc.manifest), tc.want) })
	}
	b5Fails(t, b5Runner(t, "      - platformArgoCD: {cluster: '${NOPE}'}\n", &fake{}, nil), "undefined variable NOPE")
	// A manifest the run cannot rewrite.
	f := &fake{}
	tr := b5Runner(t, "      - platformArgoCD: {cluster: kind-x}\n", f, nil)
	tr.cmd = &b5Hooked{fake: f, hook: func(c Cmd) {
		if c.Argv[0] == "curl" {
			_ = os.WriteFile(c.Argv[3], []byte(b5ArgoManifest), 0o444)
		}
	}}
	b5Fails(t, tr, "permission denied")
}
