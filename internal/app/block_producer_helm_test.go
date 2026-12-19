package app

import (
	"archive/tar"
	"bytes"
	"cmp"
	"compress/gzip"
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"

	"github.com/trianalab/pacto/v5/internal/testutil"

	"github.com/ProtonMail/go-crypto/openpgp"
	"github.com/ProtonMail/go-crypto/openpgp/clearsign"

	"github.com/trianalab/pacto/v5/pkg/block"
	"github.com/trianalab/pacto/v5/pkg/delivery"
	"github.com/trianalab/pacto/v5/pkg/producer"
	"github.com/trianalab/pacto/v5/pkg/publish"
	"github.com/trianalab/pacto/v5/pkg/refusal"
)

const (
	helmRepoURL  = "https://charts.example.com/stable"
	helmChartURL = helmRepoURL + "/nginx-1.2.3.tgz"
)

// chartYAML is the Chart.yaml of the nginx chart at version.
func chartYAML(version string) string {
	return "apiVersion: v2\nname: nginx\nversion: " + version + "\n"
}

// chartTgz is the packaged nginx chart at version, its Chart.yaml body.
func chartTgz(t *testing.T, version, body string) []byte {
	t.Helper()
	var buf bytes.Buffer
	zw := gzip.NewWriter(&buf)
	tw := tar.NewWriter(zw)
	if err := tw.WriteHeader(&tar.Header{Name: "nginx/Chart.yaml", Mode: 0o644, Size: int64(len(body))}); err != nil {
		t.Fatal(err)
	}
	_, _ = tw.Write([]byte(body))
	_ = tw.Close()
	_ = zw.Close()
	return buf.Bytes()
}

// pgpKey is a fresh PGP publisher named name.
func pgpKey(t *testing.T, name string) *openpgp.Entity {
	t.Helper()
	e, err := openpgp.NewEntity(name, "", name+"@charts.example.com", nil)
	if err != nil {
		t.Fatal(err)
	}
	return e
}

// clearsigned is plaintext clearsigned by signer.
func clearsigned(t *testing.T, signer *openpgp.Entity, plaintext string) []byte {
	t.Helper()
	var buf bytes.Buffer
	w, err := clearsign.Encode(&buf, signer.PrivateKey, nil)
	if err != nil {
		t.Fatal(err)
	}
	_, _ = w.Write([]byte(plaintext))
	_ = w.Close()
	return buf.Bytes()
}

// provPlaintext is a .prov body listing tgz as nginx-1.2.3.tgz.
func provPlaintext(tgz []byte) string {
	return chartYAML("1.2.3") + "\n...\nfiles:\n  nginx-1.2.3.tgz: sha256:" + sha256Hex(tgz) + "\n"
}

// helmRepo serves URLs from bodies ([]byte) or failures (error); any
// other URL is not found.
type helmRepo map[string]any

func (h helmRepo) fetch(_ context.Context, u string, _ int64) ([]byte, error) {
	switch v := h[u].(type) {
	case []byte:
		return v, nil
	case error:
		return nil, v
	}
	return nil, errHelmNotFound
}

// signedRepo is a repository serving the nginx 1.2.3 chart, its index
// and its .prov signed by signer.
func signedRepo(t *testing.T, signer *openpgp.Entity) (helmRepo, []byte) {
	t.Helper()
	tgz := chartTgz(t, "1.2.3", chartYAML("1.2.3"))
	index := "entries:\n  nginx:\n  - version: 1.2.3\n    urls: [nginx-1.2.3.tgz]\n    digest: " + sha256Hex(tgz) + "\n"
	return helmRepo{helmRepoURL + "/index.yaml": []byte(index), helmChartURL: tgz, helmChartURL + ".prov": clearsigned(t, signer, provPlaintext(tgz))}, tgz
}

// helmKernel is a producer kernel reading charts from repo and trusting
// keys, read or not.
func helmKernel(repo helmRepo, keys openpgp.EntityList, read bool) *block.Kernel {
	pl := producerPlanner{reg: producerReg{}, members: func(context.Context) ([]delivery.ClusterJoinState, bool) { return joined(), true },
		fetch: repo.fetch, publisherKeys: func(context.Context) (openpgp.EntityList, bool) { return keys, read }}
	return block.NewKernel(block.Options{Planners: map[block.Kind]block.Planner{block.KindProducer: pl}, Registry: producerReg{}})
}

// importNginx is the change importing nginx 1.2.3 onto eu-dev.
func importNginx(registry, start string) block.Change {
	r := block.ParseRef(start)
	return block.Change{Kind: block.KindProducer, Name: "nginx", Registry: registry, Start: &block.Start{Import: &r},
		Edit: &block.Edit{Values: map[string]any{"install": []any{map[string]any{"member": "eu-dev"}}}}}
}

// provenanceGate is p's provenance gate.
func provenanceGate(p block.Plan) block.GateResult {
	for _, g := range p.Gates {
		if g.Gate == "provenance" {
			return g
		}
	}
	return block.GateResult{}
}

// held is whether p's provenance gate holds it for a person with code.
func held(p block.Plan, code refusal.Code) bool {
	g := provenanceGate(p)
	return g.Code == code && strings.HasPrefix(g.Verdict, "held for a person") &&
		len(p.NeedsPerson) == 1 && p.NeedsPerson[0] == code
}

func TestHelmHTTPSIsImportedByDigest(t *testing.T) {
	t.Parallel()
	key := pgpKey(t, "bitnami")
	repo, tgz := signedRepo(t, key)
	p, err := helmKernel(repo, openpgp.EntityList{key}, true).PlanChange(t.Context(), importNginx("reg.io/acme", helmRepoURL+"/nginx@1.2.3"))
	img, _ := publish.ChartArtifact(tgz, nil)
	digest, _ := img.Digest()
	d, _ := producer.Parse(p.Declarations)
	if err != nil || d.Spec.Type != producer.TypeChart || d.Spec.Package != "oci://reg.io/acme/platform/charts/nginx@"+digest.String() || d.Version != "1.2.3" ||
		strings.Contains(string(p.Declarations), "https://") || len(p.NeedsPerson) != 0 {
		t.Fatal(err, string(p.Declarations), p.NeedsPerson)
	}

	// Publishing pushes the chart by digest, tagged at its version, then
	// the declaration that pins it.
	e := newDeclareEnv(t)
	e.login(personToken("ana@acme.com"))
	ctx := WithBlockCaller(t.Context(), BlockCaller{Declare: DeclareRequest{Signing: e.req().Signing}})
	reg := blockRegistry{e.svc}
	pl := producerPlanner{reg: reg, members: func(context.Context) ([]delivery.ClusterJoinState, bool) { return joined(), true }, publish: e.svc.publishProducer,
		fetch: repo.fetch, publisherKeys: func(context.Context) (openpgp.EntityList, bool) { return openpgp.EntityList{key}, true }, pushChart: e.svc.pushProducerChart}
	k := block.NewKernel(block.Options{Planners: map[block.Kind]block.Planner{block.KindProducer: pl}, Registry: reg})
	if p, err = k.PlanChange(ctx, importNginx(e.host+"/acme", helmRepoURL+"/nginx@1.2.3")); err != nil {
		t.Fatal(err)
	}
	if _, err = k.Publish(ctx, p, block.Approval{}); err != nil {
		t.Fatal(err)
	}
	if head, _ := e.reg.Head(ctx, e.host+"/acme/platform/charts/nginx:1.2.3"); head == nil || head.Digest != digest.String() {
		t.Fatal(head)
	}
	// A chart push that fails publishes no declaration.
	pl.pushChart = func(context.Context, helmChart) error { return errors.New("push refused") }
	k = block.NewKernel(block.Options{Planners: map[block.Kind]block.Planner{block.KindProducer: pl}, Registry: reg})
	c := importNginx(e.host+"/acme", helmRepoURL+"/nginx@1.2.3")
	c.Version = "1.2.4"
	if p, err = k.PlanChange(ctx, c); err != nil {
		t.Fatal(err)
	}
	if _, err = k.Publish(ctx, p, block.Approval{}); err == nil || err.Error() != "push refused" {
		t.Fatal(err)
	}
}

func TestPushProducerChartNeverOverwrites(t *testing.T) {
	t.Parallel()
	e := newDeclareEnv(t)
	e.login(personToken("ana@acme.com"))
	ctx := WithBlockCaller(t.Context(), BlockCaller{Declare: DeclareRequest{Signing: e.req().Signing}})
	img, _ := publish.ChartArtifact(chartTgz(t, "1.2.3", chartYAML("1.2.3")), nil)
	if err := e.svc.pushProducerChart(ctx, helmChart{repo: e.host + "/acme/platform/charts/nginx", version: "1.2.3", image: img}); err != nil {
		t.Fatal(err)
	}
	// The same chart again keeps the tag; another chart at the version is
	// a conflict, never an overwrite.
	ch := helmChart{repo: e.host + "/acme/platform/charts/nginx", version: "1.2.3", image: img}
	if err := e.svc.pushProducerChart(ctx, ch); err != nil {
		t.Fatal(err)
	}
	ch.image, _ = publish.ChartArtifact(chartTgz(t, "1.2.3", chartYAML("1.2.3")+"description: other\n"), nil)
	if err := e.svc.pushProducerChart(ctx, ch); !isCodeErr(err, refusal.VersionConflict) {
		t.Fatal(err)
	}
	for fail, want := range map[string]string{"write": "write refused", "tag": "tag refused"} {
		failing := WithBlockCaller(t.Context(), BlockCaller{Declare: DeclareRequest{Signing: e.req().Signing, Store: producerStoreFails{e.reg, fail}}})
		if err := e.svc.pushProducerChart(failing, helmChart{repo: ch.repo + "-" + fail, version: "1.0.0", image: img}); err == nil || !strings.Contains(err.Error(), want) {
			t.Error(fail, err)
		}
	}
	if err := e.svc.pushProducerChart(ctx, helmChart{repo: "BAD REF", version: "1.0.0", image: img}); !isCodeErr(err, refusal.RegistryUnreadable) {
		t.Fatal(err)
	}
}

func TestHelmProvVerifiedWhenPresent(t *testing.T) {
	t.Parallel()
	key := pgpKey(t, "bitnami")
	repo, tgz := signedRepo(t, key)
	p, err := helmKernel(repo, openpgp.EntityList{key}, true).PlanChange(t.Context(), importNginx("reg.io/acme", helmRepoURL+"/nginx@1.2.3"))
	if g := provenanceGate(p); err != nil || g.Code != "" || g.Verdict != "verified: signed by bitnami <bitnami@charts.example.com>" {
		t.Fatal(err, g)
	}
	// A body changed after signing, its files entry still right, does not verify.
	signed := string(clearsigned(t, key, provPlaintext(tgz)))
	repo[helmChartURL+".prov"] = []byte(strings.Replace(signed, "name: nginx", "name: evil", 1))
	if _, err = helmKernel(repo, openpgp.EntityList{key}, true).PlanChange(t.Context(), importNginx("reg.io/acme", helmRepoURL+"/nginx@1.2.3")); !isCodeErr(err, refusal.BlockSignatureUnverified) || !strings.Contains(err.Error(), "does not verify") {
		t.Fatal(err)
	}
}

func TestHelmUnsignedHeld(t *testing.T) {
	t.Parallel()
	key := pgpKey(t, "bitnami")
	repo, _ := signedRepo(t, key)
	delete(repo, helmChartURL+".prov")
	p, err := helmKernel(repo, openpgp.EntityList{key}, true).PlanChange(t.Context(), importNginx("reg.io/acme", helmRepoURL+"/nginx@1.2.3"))
	if err != nil || !held(p, refusal.BlockSignatureUnverified) || !strings.Contains(provenanceGate(p).Verdict, "ships no .prov") {
		t.Fatal(err, p.Gates, p.NeedsPerson)
	}
	// Signed, but the trusted publishers were not read: held, never verified.
	repo, _ = signedRepo(t, key)
	p, err = helmKernel(repo, nil, false).PlanChange(t.Context(), importNginx("reg.io/acme", helmRepoURL+"/nginx@1.2.3"))
	if err != nil || !held(p, refusal.BlockPublisherNotTrusted) || !strings.Contains(provenanceGate(p).Verdict, "were not read") {
		t.Fatal(err, p.Gates)
	}
	// The planner Pacto wires reads none yet.
	if keys, read := producerPublisherKeys(t.Context()); keys != nil || read {
		t.Fatal(keys, read)
	}
}

func TestHelmProvDigestMismatchRefused(t *testing.T) {
	t.Parallel()
	key := pgpKey(t, "bitnami")
	other := chartTgz(t, "1.2.3", chartYAML("1.2.3")+"description: other\n")
	repo, _ := signedRepo(t, key)
	repo[helmChartURL+".prov"] = clearsigned(t, key, provPlaintext(other))
	_, err := helmKernel(repo, openpgp.EntityList{key}, true).PlanChange(t.Context(), importNginx("reg.io/acme", helmRepoURL+"/nginx@1.2.3"))
	if !isCodeErr(err, refusal.BlockSignatureUnverified) || !strings.Contains(err.Error(), "not the sha256:") {
		t.Fatal(err)
	}
	// The chart is not the one its index lists.
	repo, _ = signedRepo(t, key)
	repo[helmChartURL] = other
	if _, err = helmKernel(repo, openpgp.EntityList{key}, true).PlanChange(t.Context(), importNginx("reg.io/acme", helmRepoURL+"/nginx@1.2.3")); !isCodeErr(err, refusal.BlockSignatureUnverified) || !strings.Contains(err.Error(), "its index lists") {
		t.Fatal(err)
	}
}

func TestProducerUntrustedPublisherHeld(t *testing.T) {
	t.Parallel()
	repo, _ := signedRepo(t, pgpKey(t, "stranger"))
	p, err := helmKernel(repo, openpgp.EntityList{pgpKey(t, "bitnami")}, true).PlanChange(t.Context(), importNginx("reg.io/acme", helmRepoURL+"/nginx@1.2.3"))
	if err != nil || !held(p, refusal.BlockPublisherNotTrusted) || !strings.Contains(provenanceGate(p).Verdict, "no publisher trusted for producer") {
		t.Fatal(err, p.Gates)
	}
	// No publisher trusted at all holds it the same way.
	if p, err = helmKernel(repo, nil, true).PlanChange(t.Context(), importNginx("reg.io/acme", helmRepoURL+"/nginx@1.2.3")); err != nil || !held(p, refusal.BlockPublisherNotTrusted) {
		t.Fatal(err, p.Gates)
	}
}

func TestHelmImportRefusals(t *testing.T) {
	t.Parallel()
	key := pgpKey(t, "bitnami")
	start := helmRepoURL + "/nginx@1.2.3"
	cases := map[string]struct {
		start string
		edit  func(helmRepo)
		code  refusal.Code
		want  string
	}{
		"plain http":       {start: "http://charts.example.com/stable/nginx@1.2.3", code: refusal.ArgumentInvalid},
		"no version":       {start: helmRepoURL + "/nginx", code: refusal.ArgumentInvalid},
		"no chart":         {start: "https://charts.example.com@1.2.3", code: refusal.ArgumentInvalid},
		"bad url":          {start: "https://%zz/nginx@1.2.3", code: refusal.ArgumentInvalid},
		"index unreadable": {edit: func(r helmRepo) { r[helmRepoURL+"/index.yaml"] = errors.New("timeout") }, code: refusal.RegistryUnreadable},
		"index malformed":  {edit: func(r helmRepo) { r[helmRepoURL+"/index.yaml"] = []byte("entries: [") }, code: refusal.ContractInvalid},
		"version missing":  {start: helmRepoURL + "/nginx@9.9.9", code: refusal.ProducerVersionMissing},
		"chart over http": {edit: func(r helmRepo) {
			r[helmRepoURL+"/index.yaml"] = []byte("entries:\n  nginx:\n  - version: 1.2.3\n    urls: [\"http://evil/nginx-1.2.3.tgz\"]\n")
		}, code: refusal.ArgumentInvalid},
		"chart url bad": {edit: func(r helmRepo) {
			r[helmRepoURL+"/index.yaml"] = []byte("entries:\n  nginx:\n  - version: 1.2.3\n    urls: [\"%zz\"]\n")
		}, code: refusal.ArgumentInvalid},
		"chart unreadable": {edit: func(r helmRepo) { r[helmChartURL] = errors.New("reset") }, code: refusal.RegistryUnreadable},
		"prov unreadable":  {edit: func(r helmRepo) { r[helmChartURL+".prov"] = errors.New("reset") }, code: refusal.RegistryUnreadable},
		"prov unsigned":    {edit: func(r helmRepo) { r[helmChartURL+".prov"] = []byte("files: {}") }, code: refusal.BlockSignatureUnverified, want: "no clearsigned"},
		"prov no files":    {edit: func(r helmRepo) { r[helmChartURL+".prov"] = clearsigned(t, key, chartYAML("1.2.3")) }, code: refusal.BlockSignatureUnverified, want: "no files section"},
		"no chart inside": {edit: func(r helmRepo) {
			var buf bytes.Buffer
			zw := gzip.NewWriter(&buf)
			_, _ = zw.Write([]byte("not a tar"))
			_ = zw.Close()
			r[helmRepoURL+"/index.yaml"] = []byte("entries:\n  nginx:\n  - version: 1.2.3\n    urls: [nginx-1.2.3.tgz]\n")
			r[helmChartURL] = buf.Bytes()
			delete(r, helmChartURL+".prov")
		}, code: refusal.ContractInvalid},
	}
	for name, tc := range cases {
		repo, _ := signedRepo(t, key)
		if tc.edit != nil {
			tc.edit(repo)
		}
		_, err := helmKernel(repo, openpgp.EntityList{key}, true).PlanChange(t.Context(), importNginx("reg.io/acme", cmp.Or(tc.start, start)))
		if !isCodeErr(err, tc.code) || !strings.Contains(fmt.Sprint(err), tc.want) {
			t.Error(name, err)
		}
	}
	// An import with no other values still plans the chart; the install is required.
	repo, _ := signedRepo(t, key)
	c := importNginx("reg.io/acme", start)
	c.Edit = nil
	if _, err := helmKernel(repo, openpgp.EntityList{key}, true).PlanChange(t.Context(), c); !isCodeErr(err, refusal.ParameterRequired) {
		t.Fatal(err)
	}
}

func TestHelmFetch(t *testing.T) {
	t.Parallel()
	srv := testutil.NewServer(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/ok":
			_, _ = w.Write([]byte("12345"))
		case "/boom":
			w.WriteHeader(http.StatusBadGateway)
		default:
			http.NotFound(w, r)
		}
	}))
	helmFetch := helmFetcher(srv.Client())
	if b, err := helmFetch(t.Context(), srv.URL+"/ok", 5); err != nil || string(b) != "12345" {
		t.Fatal(b, err)
	}
	if _, err := helmFetch(t.Context(), srv.URL+"/ok", 4); err == nil || !strings.Contains(err.Error(), "over the 4 bytes") {
		t.Fatal(err)
	}
	if _, err := helmFetch(t.Context(), srv.URL+"/none", 5); !errors.Is(err, errHelmNotFound) {
		t.Fatal(err)
	}
	if _, err := helmFetch(t.Context(), srv.URL+"/boom", 5); err == nil || !strings.Contains(err.Error(), "502") {
		t.Fatal(err)
	}
	if _, err := helmFetch(t.Context(), "://bad", 5); err == nil {
		t.Fatal("a bad URL fetched")
	}
	if _, err := helmFetch(t.Context(), "http://127.0.0.1:1/x", 5); err == nil {
		t.Fatal("a closed port fetched")
	}
}

func TestSignerNameFallsBackToKeyID(t *testing.T) {
	t.Parallel()
	key := pgpKey(t, "bitnami")
	key.Identities = nil
	if got := signerName(key); got != key.PrimaryKey.KeyIdString() {
		t.Fatal(got)
	}
}

// TestHelmFetchRefusesInternalAddresses: the chart fetch a producer plan
// runs refuses a repository that resolves to a loopback address, and a
// redirect to one, at dial time (sec-c p12 F19).
func TestHelmFetchRefusesInternalAddresses(t *testing.T) {
	t.Parallel()
	internal := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { _, _ = w.Write([]byte("secret")) }))
	defer internal.Close()
	if _, err := helmFetch(t.Context(), internal.URL+"/index.yaml", 1<<10); !errors.Is(err, errInternalHelmRepo) {
		t.Fatalf("loopback repository: err = %v, want the internal-address refusal", err)
	}
	// The transport is guarded, so a redirect from a public repository is
	// dialed through the same check.
	if helmClient.Transport == nil || helmClient.Transport == http.DefaultTransport {
		t.Fatal("helmClient dials unguarded")
	}
}

// TestHelmFetchDialsAListedPrivateRepository: an internal Helm repository
// is dialed only when the installation's blocks.helmRepositories lists its
// host and port with allowPrivate; an entry without it, or another port,
// keeps the refusal (sec-c p12 F19).
func TestHelmFetchDialsAListedPrivateRepository(t *testing.T) {
	t.Parallel()
	internal := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { _, _ = w.Write([]byte("index")) }))
	defer internal.Close()
	u, _ := url.Parse(internal.URL)
	with := func(repos ...block.HelmRepository) context.Context {
		return WithBlockCaller(t.Context(), BlockCaller{Facts: block.Facts{Trust: &block.Trust{HelmRepositories: repos}}})
	}
	for name, ctx := range map[string]context.Context{
		"listed without allowPrivate":      with(block.HelmRepository{URL: internal.URL}),
		"another port listed":              with(block.HelmRepository{URL: "https://127.0.0.1:1", AllowPrivate: true}),
		"listed by a caller with no trust": t.Context(),
	} {
		if _, err := helmFetch(ctx, internal.URL+"/index.yaml", 1<<10); !errors.Is(err, errInternalHelmRepo) {
			t.Errorf("%s: err = %v, want the internal-address refusal", name, err)
		}
	}
	// Listed with allowPrivate, the dial goes through: the default
	// transport then stops at the test server's certificate, not the guard.
	if _, err := helmFetch(with(block.HelmRepository{URL: "https://" + u.Host + "/charts", AllowPrivate: true}), internal.URL+"/index.yaml", 1<<10); err == nil || errors.Is(err, errInternalHelmRepo) {
		t.Fatalf("listed with allowPrivate: err = %v, want the dial to pass the guard", err)
	}
	client := helmClientFor(internal.Client().Transport.(*http.Transport), (&block.Trust{HelmRepositories: []block.HelmRepository{{URL: internal.URL, AllowPrivate: true}}}).PrivateHelmAddrs())
	if b, err := helmFetcher(client)(t.Context(), internal.URL+"/index.yaml", 1<<10); err != nil || string(b) != "index" {
		t.Fatalf("listed with allowPrivate over the server's transport: %q, %v", b, err)
	}
}

// TestHelmClientRedirectPolicy: a chart import that starts on https follows
// a redirect only to another https address.
func TestHelmClientRedirectPolicy(t *testing.T) {
	t.Parallel()
	to := func(u string) *http.Request { r, _ := http.NewRequest(http.MethodGet, u, nil); return r }
	if err := helmClient.CheckRedirect(to("http://example.invalid/c.tgz"), nil); err == nil || !strings.Contains(err.Error(), "https only") {
		t.Fatalf("plain http redirect: err = %v, want the https-only refusal", err)
	}
	if err := helmClient.CheckRedirect(to("https://example.invalid/c.tgz"), nil); err != nil {
		t.Fatalf("https redirect refused: %v", err)
	}
	if err := helmClientFor(nil, nil).CheckRedirect(to("https://example.invalid/c.tgz"), make([]*http.Request, 10)); err == nil || !strings.Contains(err.Error(), "10 redirects") {
		t.Fatalf("eleventh hop: err = %v, want the redirect bound", err)
	}
}
