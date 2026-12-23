package main

import (
	"flag"
	"io"
	iofs "io/fs"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"
	"time"

	"k8s.io/apimachinery/pkg/runtime/schema"

	dv1 "github.com/trianalab/pacto/integrations/kubernetes/v7/api/delivery/v1"
	"github.com/trianalab/pacto/integrations/kubernetes/v7/internal/dashboard"
	"github.com/trianalab/pacto/v5/pkg/detect"
)

// chartlessFlags are the operator flags the chart deliberately never renders, each with the reason.
// An entry ending in "*" matches every flag with that prefix.
var chartlessFlags = map[string]string{
	"version":                      "prints version information and exits",
	"enable-http2":                 "kept off on purpose: HTTP/2 rapid-reset hardening",
	"watch-namespace":              "deprecated alias of --watch-namespaces",
	"node-agent-image-pull-secret": "deprecated alias of --image-pull-secret",
	"metrics-cert-path": "the chart serves controller-runtime's self-signed metrics certificate; " +
		"mounting one needs a Secret volume the chart does not render",
	"metrics-cert-name": "only meaningful with --metrics-cert-path, which the chart does not render",
	"metrics-cert-key":  "only meaningful with --metrics-cert-path, which the chart does not render",
	"zap-*":             "logging flags; production JSON logging is fixed in main",
}

// chartlessKey returns the chartlessFlags entry covering name, or "" when none does.
func chartlessKey(name string) string {
	if _, ok := chartlessFlags[name]; ok {
		return name
	}
	for k := range chartlessFlags {
		if p, ok := strings.CutSuffix(k, "*"); ok && strings.HasPrefix(name, p) {
			return k
		}
	}
	return ""
}

// controllerArgs returns the body of the pacto-operator.controllerArgs define, cut the same way
// release/scripts/gen_integration_docs.py cuts it.
func controllerArgs(t *testing.T) string {
	t.Helper()
	raw, err := os.ReadFile("../charts/pacto-operator/templates/_helpers.tpl")
	if err != nil {
		t.Fatal(err)
	}
	_, body, ok := strings.Cut(string(raw), `{{- define "pacto-operator.controllerArgs" -}}`)
	if !ok {
		t.Fatal(`_helpers.tpl has no define "pacto-operator.controllerArgs"`)
	}
	body, _, _ = strings.Cut(body, "{{- define ")
	// A flag group controllerArgs includes (one level) counts as its own lines.
	for _, m := range regexp.MustCompile(`include "(pacto-operator\.[A-Za-z]+Args)"`).FindAllStringSubmatch(body, -1) {
		_, inc, _ := strings.Cut(string(raw), `{{- define "`+m[1]+`" -}}`)
		inc, _, _ = strings.Cut(inc, "{{- define ")
		body += inc
	}
	return body
}

func rendered(body, name string) bool {
	return regexp.MustCompile(`--` + regexp.QuoteMeta(name) + `(=|\s|$|")`).MatchString(body)
}

func TestEveryOperatorFlagHasAChartValue(t *testing.T) {
	fs := flag.NewFlagSet("t", flag.ContinueOnError)
	bindFlags(fs, &options{})
	body := controllerArgs(t)

	used := map[string]bool{}
	fs.VisitAll(func(f *flag.Flag) {
		inChart := rendered(body, f.Name)
		key := chartlessKey(f.Name)
		switch {
		case key != "" && inChart:
			t.Errorf("flag --%s is rendered by pacto-operator.controllerArgs: drop %q from chartlessFlags", f.Name, key)
		case key != "":
			used[key] = true
		case !inChart:
			t.Errorf("flag --%s has no line in pacto-operator.controllerArgs: add a chart value in the same commit, "+
				"or add it to chartlessFlags with the reason", f.Name)
		}
	})
	for k := range chartlessFlags {
		if !used[k] {
			t.Errorf("chartlessFlags entry %q matches no operator flag: remove it", k)
		}
	}
}

func TestChartlessFlagsHaveReasons(t *testing.T) {
	for k, r := range chartlessFlags {
		if strings.TrimSpace(r) == "" {
			t.Errorf("chartlessFlags entry %q has no reason", k)
		}
	}
}

func TestStrayArgumentIsRefused(t *testing.T) {
	fs := flag.NewFlagSet("t", flag.ContinueOnError)
	o := &options{}
	bindFlags(fs, o)
	if err := fs.Parse([]string{"--enable-probing", "off", "--leader-elect"}); err != nil {
		t.Fatal(err)
	}
	if err := noStrayArgs(fs); err == nil || !strings.Contains(err.Error(), `"off"`) {
		t.Fatalf("noStrayArgs = %v; want the stray off refused", err)
	}
	fs = flag.NewFlagSet("t", flag.ContinueOnError)
	bindFlags(fs, &options{})
	if err := fs.Parse([]string{"--enable-probing=off", "--leader-elect"}); err != nil || noStrayArgs(fs) != nil {
		t.Fatalf("the equals form must parse cleanly: %v", err)
	}
}

// TestAdapterSilenceFlag: --adapter-silence defaults to three hours, takes a
// positive duration and refuses zero or a negative one by name.
func TestAdapterSilenceFlag(t *testing.T) {
	fs := flag.NewFlagSet("t", flag.ContinueOnError)
	fs.SetOutput(io.Discard)
	o := &options{}
	bindFlags(fs, o)
	if time.Duration(o.adapterSilence) != 3*time.Hour {
		t.Fatalf("default %s, want 3h", o.adapterSilence.String())
	}
	if err := fs.Parse([]string{"--adapter-silence=6h"}); err != nil || time.Duration(o.adapterSilence) != 6*time.Hour {
		t.Fatalf("6h: %v, %s", err, o.adapterSilence.String())
	}
	for _, bad := range []string{"0s", "-1h"} {
		fs := flag.NewFlagSet("t", flag.ContinueOnError)
		fs.SetOutput(io.Discard)
		bindFlags(fs, &options{})
		err := fs.Parse([]string{"--adapter-silence=" + bad})
		if err == nil || !strings.Contains(err.Error(), "adapter-silence") ||
			!strings.Contains(err.Error(), "must be positive") {
			t.Errorf("%s: %v", bad, err)
		}
	}
}

func TestDashboardExternalCatalogFlag(t *testing.T) {
	ref := "oci://ghcr.io/acme/catalog@sha256:" + strings.Repeat("a", 64)
	fs := flag.NewFlagSet("t", flag.ContinueOnError)
	o := &options{}
	bindFlags(fs, o)
	if err := fs.Parse([]string{"--dashboard-external-catalog=" + ref}); err != nil {
		t.Fatal(err)
	}
	if o.dashboardExternalCatalog != ref {
		t.Errorf("dashboardExternalCatalog = %q, want %q", o.dashboardExternalCatalog, ref)
	}
}

// registryFlags classifies every chart-rendered flag whose name holds "registry" or "repository": push (the
// component writes there, so its repository must sit in the push scope and the push prefixes) or read (with
// the reason).
var registryFlags = map[string]string{
	"registry":             "read: names the installation registry; the scope is derived from it",
	"registry-pull-secret": "read: names the Secret that authenticates to the installation registry",
	"registry-push-prefix": "read: describes the push scope; it writes nothing",
	"streams-repository":   "push",
	"approvals-repository": "push",
	"stats-repository":     "push",
	"publishers-registry": "read: the promoter only reads publisher signatures there; " +
		"the pins it confirms go to the streams repository",
	"records-repository":        "read: the promoter reads the recorder's pins from the streams repository",
	"dashboard-stats-registry":  "read: the dashboard only reads run records",
	"ladder-repository":         "read: the promoter only reads ladder records from the approvals repository",
	"member-streams-repository": "read: names the repository the join block advertises",
	"targets-repository":        "read: the promoter reads peer join records and snapshots",
	"dashboard-registry":        "push",
	"crossplane-adapter-records-repository": "read: the operator hands it to the provider adapter, " +
		"which only reads provision intents there",
	"dashboard-declare-registry-secret": "push",
}

var registryFlagPattern = regexp.MustCompile(`--([a-z-]*(?:registry|repository)[a-z-]*)=`)

// chartRegistryFlags returns every --*registry*= or --*repository*= flag in the chart templates.
func chartRegistryFlags(t *testing.T) map[string]bool {
	t.Helper()
	found := map[string]bool{}
	err := filepath.WalkDir("../charts/pacto-operator/templates", func(path string, d iofs.DirEntry, err error) error {
		if err != nil || d.IsDir() || (!strings.HasSuffix(path, ".yaml") && !strings.HasSuffix(path, ".tpl")) {
			return err
		}
		raw, err := os.ReadFile(path)
		for _, m := range registryFlagPattern.FindAllStringSubmatch(string(raw), -1) {
			found[m[1]] = true
		}
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	return found
}

func TestEveryRegistryFlagIsClassified(t *testing.T) {
	found := chartRegistryFlags(t)
	for name := range found {
		if r := registryFlags[name]; r != "push" && !strings.HasPrefix(r, "read: ") {
			t.Errorf("chart flag --%s is not classified in registryFlags: push (it must render under the push "+
				"prefixes) or read: <reason>", name)
		}
	}
	for name := range registryFlags {
		if !found[name] {
			t.Errorf("registryFlags entry %q matches no chart flag: remove it", name)
		}
	}
}

func TestDashboardIndexFlag(t *testing.T) {
	parse := func(args ...string) (*options, error) {
		o := &options{}
		fs := flag.NewFlagSet("t", flag.ContinueOnError)
		fs.SetOutput(io.Discard)
		bindFlags(fs, o)
		return o, fs.Parse(args)
	}
	withRegistry := &detect.Installation{Index: "ghcr.io/acme/pacto-index"}
	noRegistry := &detect.Installation{}
	for _, tc := range []struct {
		args []string
		inst *detect.Installation
		want string
	}{
		{nil, withRegistry, "ghcr.io/acme/pacto-index"},
		{[]string{"--dashboard-index=auto"}, withRegistry, "ghcr.io/acme/pacto-index"},
		{[]string{"--dashboard-index=auto"}, noRegistry, ""},
		{[]string{"--dashboard-index=auto"}, nil, ""},
		{[]string{"--dashboard-index=none"}, withRegistry, ""},
	} {
		o, err := parse(tc.args...)
		if err != nil {
			t.Fatalf("%v: %v", tc.args, err)
		}
		if got := dashboardIndex(o.dashboardIndex, tc.inst); got != tc.want {
			t.Errorf("%v with %+v: index = %q, want %q", tc.args, tc.inst, got, tc.want)
		}
	}
	for _, bad := range []string{"ghcr.io/acme/pacto-index", "", "Auto"} {
		if _, err := parse("--dashboard-index=" + bad); err == nil || !strings.Contains(err.Error(), "want auto or none") {
			t.Errorf("%q: err = %v", bad, err)
		}
	}
}

func TestDashboardBackstageFlags(t *testing.T) {
	fs := flag.NewFlagSet("t", flag.ContinueOnError)
	o := &options{}
	bindFlags(fs, o)
	if o.dashboardBackstageToken.Key != "token" {
		t.Errorf("default token key = %q, want token", o.dashboardBackstageToken.Key)
	}
	if err := fs.Parse([]string{"--dashboard-backstage-url=https://b.example.com",
		"--dashboard-backstage-token-secret=reader", "--dashboard-backstage-token-key=t"}); err != nil {
		t.Fatal(err)
	}
	want := dashboard.KeyRef{Name: "reader", Key: "t"}
	if o.dashboardBackstageURL != "https://b.example.com" || o.dashboardBackstageToken != want {
		t.Errorf("backstage options = %q %+v", o.dashboardBackstageURL, o.dashboardBackstageToken)
	}
}

// TestDashboardDraftsTTLFlag: the chart's dashboard.declare.draftsTTL
// reaches the dashboard config as a duration; unset leaves zero, the
// dashboard's own default.
func TestDashboardDraftsTTLFlag(t *testing.T) {
	fs := flag.NewFlagSet("t", flag.ContinueOnError)
	o := &options{}
	bindFlags(fs, o)
	if o.dashboardDeclare.DraftsTTL != 0 {
		t.Fatalf("default = %v", o.dashboardDeclare.DraftsTTL)
	}
	err := fs.Parse([]string{"--dashboard-drafts-ttl=72h"})
	if err != nil || o.dashboardDeclare.DraftsTTL != 72*time.Hour {
		t.Fatalf("drafts ttl = %v %v", o.dashboardDeclare.DraftsTTL, err)
	}
}

// TestDashboardRepositoriesDeprecationNamesDiscoveryFlag: the deprecated
// flag points at --dashboard-registry, which turns discovery on; the
// operator's --registry does not reach the dashboard.
func TestDashboardRepositoriesDeprecationNamesDiscoveryFlag(t *testing.T) {
	fs := flag.NewFlagSet("t", flag.ContinueOnError)
	bindFlags(fs, &options{})
	if u := fs.Lookup("dashboard-repositories").Usage; !strings.HasPrefix(u, "Deprecated: set --dashboard-registry") {
		t.Errorf("usage %q", u)
	}
}

// TestDashboardAuditRepositoriesFlag: the Audit log's repositories accumulate
// across repeats and commas.
func TestDashboardAuditRepositoriesFlag(t *testing.T) {
	fs := flag.NewFlagSet("t", flag.ContinueOnError)
	o := &options{}
	bindFlags(fs, o)
	if err := fs.Parse([]string{"--dashboard-audit-repositories=ghcr.io/acme/catalogs,ghcr.io/acme/settings",
		"--dashboard-audit-repositories=eu.acme.io/offerings"}); err != nil {
		t.Fatal(err)
	}
	want := "ghcr.io/acme/catalogs ghcr.io/acme/settings eu.acme.io/offerings"
	if got := strings.Join(o.dashboardAuditRepos, " "); got != want {
		t.Errorf("audit repositories = %q", got)
	}
}

// TestSchemeKnowsOperation: the operator scheme knows the delivery group, so
// the member intake creates Operations through the typed client.
func TestSchemeKnowsOperation(t *testing.T) {
	if _, _, err := scheme.ObjectKinds(&dv1.Operation{}); err != nil {
		t.Fatal(err)
	}
}

// TestDetectorAdvertisesAllowed: the --allowed-* flags reach the installation
// block the detector advertises, names only; without them nothing is advertised.
func TestDetectorAdvertisesAllowed(t *testing.T) {
	fs := flag.NewFlagSet("t", flag.ContinueOnError)
	o := &options{}
	bindFlags(fs, o)
	if allowedAd(o.allowed) != nil {
		t.Fatal("advertised lists no flag set")
	}
	args := []string{"--allowed-domains=apps.acme.io", "--allowed-issuers=letsencrypt", "--allowed-identity-providers=",
		"--allowed-storage-locations=default"}
	if err := fs.Parse(args); err != nil {
		t.Fatal(err)
	}
	a := allowedAd(o.allowed)
	if a == nil || len(a.Domains) != 1 || a.Domains[0] != "apps.acme.io" || a.Issuers[0] != "letsencrypt" ||
		len(a.IdentityProviders) != 0 || len(a.StorageLocations) != 1 || a.StorageLocations[0] != "default" {
		t.Fatalf("advertised %+v", a)
	}
}

// TestProviderConfigFlags: --provider-config-resources takes
// <group>/<resource> pairs and refuses anything else;
// --allow-static-credentials takes names.
func TestProviderConfigFlags(t *testing.T) {
	fs := flag.NewFlagSet("t", flag.ContinueOnError)
	o := &options{}
	bindFlags(fs, o)
	args := []string{"--provider-config-resources=aws.upbound.io/providerconfigs, gcp.upbound.io/providerconfigs",
		"--allow-static-credentials=lab,,legacy"}
	if err := fs.Parse(args); err != nil {
		t.Fatal(err)
	}
	want := []schema.GroupResource{{Group: "aws.upbound.io", Resource: "providerconfigs"},
		{Group: "gcp.upbound.io", Resource: "providerconfigs"}}
	if !slices.Equal(o.providerConfigResources, want) ||
		!slices.Equal(o.allowStaticCredentials, []string{"lab", "legacy"}) {
		t.Errorf("resources %v, static %v", o.providerConfigResources, o.allowStaticCredentials)
	}
	for _, bad := range []string{"providerconfigs", "/providerconfigs", "aws.upbound.io/"} {
		fs := flag.NewFlagSet("t", flag.ContinueOnError)
		fs.SetOutput(io.Discard)
		bindFlags(fs, &options{})
		if err := fs.Parse([]string{"--provider-config-resources=" + bad}); err == nil {
			t.Errorf("%q parsed", bad)
		}
	}
}

// TestBlocksFileFlag: --blocks-file reads the trust list the chart mounts,
// refuses one that is missing or does not validate, and without it the
// list is empty: no publisher is trusted.
func TestBlocksFileFlag(t *testing.T) {
	dir := t.TempDir()
	good, bad := filepath.Join(dir, "blocks.yaml"), filepath.Join(dir, "bad.yaml")
	list := "publishers:\n  - {identity: ana@acme.com, issuer: https://accounts.google.com}\n"
	if err := os.WriteFile(good, []byte(list), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(bad, []byte("publishers:\n  - {issuer: x}\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	parse := func(args ...string) (*options, error) {
		fs := flag.NewFlagSet("t", flag.ContinueOnError)
		fs.SetOutput(io.Discard)
		o := &options{}
		bindFlags(fs, o)
		return o, fs.Parse(args)
	}
	if o, err := parse(); err != nil || len(o.blocks.Publishers) != 0 {
		t.Fatalf("no flag: %+v %v", o.blocks, err)
	}
	if o, err := parse("--blocks-file=" + good); err != nil || o.blocks.Publishers[0].Identity != "ana@acme.com" {
		t.Fatalf("good: %+v %v", o.blocks, err)
	}
	for _, p := range []string{bad, filepath.Join(dir, "missing.yaml")} {
		if _, err := parse("--blocks-file=" + p); err == nil {
			t.Fatalf("%s accepted", p)
		}
	}
}

// TestEveryCommaFlagSplitsTheSameWay (452-R1, operator-04): every
// comma-separated operator flag trims its items and drops blanks, so "a, b,"
// is a and b wherever it is given.
func TestEveryCommaFlagSplitsTheSameWay(t *testing.T) {
	fs := flag.NewFlagSet("t", flag.ContinueOnError)
	o := &options{}
	bindFlags(fs, o)
	lists := map[string]*[]string{
		"dashboard-repositories":                   &o.dashboardRepositories,
		"dashboard-oidc-extra-scopes":              &o.dashboardExtraScopes,
		"dashboard-badges":                         &o.dashboardBadges,
		"allow-static-credentials":                 &o.allowStaticCredentials,
		"member-allow-services":                    &o.memberAllowServices,
		"member-allow-namespaces":                  &o.memberAllowNamespaces,
		"member-allow-environments":                &o.memberAllowEnvironments,
		"crossplane-adapter-provider-repositories": &o.adapter.providerRepos,
		"cluster-inventory-namespaces":             &o.inventory.SecretNamespaces,
	}
	for name := range lists {
		if err := fs.Set(name, "a, b,"); err != nil {
			t.Fatalf("%s: %v", name, err)
		}
	}
	for name, got := range lists {
		if !slices.Equal(*got, []string{"a", "b"}) {
			t.Errorf("--%s=\"a, b,\" is %q", name, *got)
		}
	}
	if err := fs.Set("provider-config-resources", "g/r, h/s,"); err != nil || len(o.providerConfigResources) != 2 ||
		o.providerConfigResources[1] != (schema.GroupResource{Group: "h", Resource: "s"}) {
		t.Errorf("provider-config-resources %v %v", err, o.providerConfigResources)
	}
}

// TestManagerSettings (452-R1, operator-05) pins what the operator asks of
// its manager.
func TestManagerSettings(t *testing.T) {
	o := &options{probeAddr: ":8081", enableLeaderElection: true, namespaces: []string{"a", "b"}}
	o.metrics.Addr = ":8443"
	s := managerSettings(o)
	if s.Scheme != scheme || s.Metrics.Addr != ":8443" || s.ProbeAddr != ":8081" || !s.LeaderElect ||
		s.LeaderElectionID != "a4917283.pacto.io" || len(s.Cache.DefaultNamespaces) == 0 || s.QPS != 0 {
		t.Fatalf("settings %+v", s)
	}
}
