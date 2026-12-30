package block

import (
	"encoding/json"
	"fmt"
	"math/rand/v2"
	"slices"
	"strings"
	"testing"

	"github.com/trianalab/pacto/v5/pkg/refusal"
)

// TestSourceSchemasAreClosed (KB-S14-2, A5, DM-18): one closed schema per
// source type, its type a const of its own name; a static token only ever
// a secretKeyRef.
func TestSourceSchemasAreClosed(t *testing.T) {
	want := []string{"argocd", "backstage", "ci", "cloud-inventory", "cost", "crossplane", "flux", "grafana", "kubernetes", "pacto-installation", "registry", "terraform-state"}
	if got := SourceTypes(); !slices.Equal(got, want) {
		t.Fatalf("types %v", got)
	}
	for _, typ := range want {
		raw, _ := SourceSchema(typ)
		var doc struct {
			AdditionalProperties *bool                     `json:"additionalProperties"`
			Required             []string                  `json:"required"`
			Properties           map[string]map[string]any `json:"properties"`
		}
		if err := json.Unmarshal(raw, &doc); err != nil {
			t.Fatal(err)
		}
		if doc.AdditionalProperties == nil || *doc.AdditionalProperties || doc.Required[0] != "type" || doc.Properties["type"]["const"] != typ {
			t.Errorf("%s: not closed on its type", typ)
		}
		if tok, ok := doc.Properties["token"]; ok && tok["required"].([]any)[0] != "secretKeyRef" {
			t.Errorf("%s: token is not a secretKeyRef", typ)
		}
	}
	if _, ok := SourceSchema("nope"); ok {
		t.Error("an unknown type has a schema")
	}
	var kind struct{ OneOf []any }
	if err := json.Unmarshal(sourceDocument(), &kind); err != nil || len(kind.OneOf) != len(want) {
		t.Fatalf("document %v %v", len(kind.OneOf), err)
	}
}

func src(name string, doc string) Source {
	s := Source{Name: name}
	_ = json.Unmarshal([]byte(doc), &s.Doc)
	return s
}

// TestCheckSource: one code per mistake on a source instance.
func TestCheckSource(t *testing.T) {
	read := Facts{Read: true, Trust: &Trust{Sources: SourceSettings{AllowedHosts: []string{"*.acme.io", "argo.tools.net:8443"}}}}
	others := []Source{src("argo-prod", `{"type":"argocd","url":"https://argo.acme.io","project":"p","cluster":"eu-prod","namespace":"payments"}`),
		src("flux-all", `{"type":"flux","cluster":"us-west","namespace":"*"}`)}
	for _, tc := range []struct {
		name, doc string
		facts     Facts
		want      string
	}{
		{"unknown type", `{"type":"jenkins"}`, read, "ArgumentInvalid@values.type"},
		{"inline token", `{"type":"grafana","url":"https://g.acme.io","datasource":"prom","token":"s3cr3t"}`, read, "ArgumentInvalid@values.token"},
		{"unknown field", `{"type":"kubernetes","member":"eu-prod","endpoint":"https://1.2.3.4"}`, read, "ArgumentInvalid@values"},
		{"missing field", `{"type":"flux","cluster":"eu-prod"}`, read, "ParameterRequired@values.namespace"},
		{"bad currency", `{"type":"cost","url":"https://opencost.acme.io","clusters":["eu-prod"],"currency":"euro"}`, read, "ArgumentInvalid@values.currency"},
		{"plain http", `{"type":"backstage","url":"http://bs.acme.io"}`, read, "ArgumentInvalid@values.url"},
		{"allowed wildcard", `{"type":"cost","url":"https://opencost.acme.io","clusters":["eu-prod"],"currency":"EUR","token":{"secretKeyRef":{"name":"oc","key":"t"}}}`, read, ""},
		{"allowed port", `{"type":"backstage","url":"https://argo.tools.net:8443/x"}`, read, ""},
		{"port mismatch", `{"type":"backstage","url":"https://argo.tools.net/x"}`, read, "HostNotAllowed@values.url"},
		{"host outside", `{"type":"backstage","url":"https://evil.example"}`, read, "HostNotAllowed@values.url"},
		{"settings unread", `{"type":"backstage","url":"https://bs.acme.io"}`, Facts{}, "HostNotAllowed@values.url"},
		{"url that does not parse", `{"type":"backstage","url":"https://%zz"}`, read, "ArgumentInvalid@values.url"},
		{"url with no host", `{"type":"backstage","url":"bs.acme.io"}`, read, "ArgumentInvalid@values.url"},
		{"applier overlap", `{"type":"flux","cluster":"eu-prod","namespace":"payments"}`, read, "ApplierOverlap@values.namespace"},
		{"wildcard overlap", `{"type":"argocd","url":"https://argo2.acme.io","project":"p","cluster":"us-west","namespace":"web"}`, read, "ApplierOverlap@values.namespace"},
		{"own namespace", `{"type":"flux","cluster":"eu-prod","namespace":"orders"}`, read, ""},
		{"same name replaces itself", `{"type":"flux","cluster":"us-west","namespace":"*"}`, read, ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			name := "new"
			if tc.name == "same name replaces itself" {
				name = "flux-all"
			}
			got, person := CheckSource(src(name, tc.doc), others, tc.facts)
			first := ""
			if len(got) > 0 {
				first = string(got[0].Code) + "@" + got[0].Path
			}
			if !strings.HasPrefix(first, tc.want) || (tc.want == "") != (first == "") || person != nil {
				t.Fatalf("got %v %v, want %s", got, person, tc.want)
			}
		})
	}
	many := `{"type":"cost","url":"https://o.acme.io","clusters":[` + strings.TrimSuffix(strings.Repeat(`"A_",`, 20), ",") + `]}`
	if r, _ := CheckSource(src("new", many), others, read); len(r) != maxSourceFindings {
		t.Fatalf("schema refusals are capped: %d", len(r))
	}
	// a form filled in order is told about the host before the fields under it
	if r, _ := CheckSource(src("new", `{"type":"argocd","url":"https://evil.example","cluster":"eu-prod","namespace":"*"}`), others, read); len(r) != 2 || r[0].Code != refusal.HostNotAllowed {
		t.Fatalf("an incomplete document still names the host: %v", r)
	}
	if r, _ := CheckSource(src("new", `{"type":"argocd","url":"https://a.acme.io","project":"p","cluster":"eu-prod","namespace":"*"}`), others, read); len(r) != 1 ||
		!strings.Contains(r[0].Message, "namespace payments") {
		t.Fatalf("a wildcard names the namespace it shares: %v", r)
	}
	s, _, _ := Kinds()[slices.IndexFunc(Kinds(), func(k KindSpec) bool { return k.Kind == KindSource })].Schema(t.Context(), nil, Target{})
	if string(s) != string(sourceDocument()) {
		t.Fatal("the source kind's schema of truth is its document")
	}
	r, _ := CheckSource(src("new", `{"type":"flux","cluster":"eu-prod","namespace":"payments"}`), others, read)
	if !strings.Contains(r[0].Message, "The flux source new and the argocd source argo-prod both claim namespace payments of cluster eu-prod") {
		t.Fatalf("overlap names both instances and the scope: %s", r[0].Message)
	}
	if _, person := CheckSource(src("new", `{"type":"flux","cluster":"eu-prod","namespace":"x"}`), nil, read); !slices.Equal(person, []refusal.Code{refusal.ApplierOverlap}) {
		t.Fatalf("unread instances leave the overlap to a person: %v", person)
	}
}

// TestOverlaps (A5): an overlap already published is one finding per pair,
// whichever applier is listed first; a non-applier and a disjoint
// namespace give none.
func TestOverlaps(t *testing.T) {
	all := []Source{src("crossplane", `{"type":"crossplane","member":"eu-prod"}`),
		src("argo", `{"type":"argocd","url":"https://argo.acme.io","project":"p","cluster":"eu-prod","namespace":"payments"}`),
		src("flux-all", `{"type":"flux","cluster":"eu-prod","namespace":"*"}`),
		src("flux-web", `{"type":"flux","cluster":"us-west","namespace":"web"}`)}
	got := Overlaps(all)
	if len(got) != 2 || len(got["argo"]) != 1 || len(got["flux-all"]) != 1 || got["argo"][0].Code != refusal.ApplierOverlap ||
		!strings.Contains(got["flux-all"][0].Message, "The argocd source argo and the flux source flux-all both claim namespace payments of cluster eu-prod") {
		t.Fatalf("%+v", got)
	}
	if len(Overlaps(all[3:])) != 0 {
		t.Fatal("one applier overlaps nothing")
	}
}

// TestOverlapsOn: a Stage's namespace names the pairs that claim it, or
// every namespace; another namespace names none.
func TestOverlapsOn(t *testing.T) {
	all := []Source{src("crossplane", `{"type":"crossplane","member":"eu-prod"}`),
		src("argo", `{"type":"argocd","url":"https://argo.acme.io","project":"p","cluster":"eu-prod","namespace":"payments"}`),
		src("flux", `{"type":"flux","cluster":"eu-prod","namespace":"payments"}`),
		src("a-all", `{"type":"argocd","url":"https://argo.acme.io","project":"p","cluster":"us","namespace":"*"}`),
		src("f-all", `{"type":"flux","cluster":"us","namespace":"*"}`)}
	if got := OverlapsOn(all, "payments"); len(got) != 2 || got[0].Code != refusal.ApplierOverlap ||
		!strings.Contains(got[0].Message, "The argocd source argo and the flux source flux both claim namespace payments") || !strings.Contains(got[1].Message, "namespace *") {
		t.Fatalf("%+v", got)
	}
	if got := OverlapsOn(all[:3], "web"); len(got) != 0 {
		t.Fatalf("web: %+v", got)
	}
}

// TestSourceUses: BlockInUse for the registry the installation publishes
// to, the only CI identity a Stage trusts, a source a gate reads and the
// applier Pacto delivers through; an unread fact is never "not in use".
func TestSourceUses(t *testing.T) {
	reg := src("oci", `{"type":"registry","ref":"ghcr.io/acme"}`)
	ci := src("gha", `{"type":"ci","issuer":"https://token.actions.githubusercontent.com","identity":"repo:acme/*"}`)
	ci2 := src("gha2", `{"type":"ci","issuer":"https://token.actions.githubusercontent.com","identity":"repo:acme/*"}`)
	graf := src("prom", `{"type":"grafana","url":"https://g.acme.io","datasource":"p"}`)
	flux := src("flux", `{"type":"flux","cluster":"eu-prod","namespace":"*"}`)
	full := SourceUseFacts{Registry: "ghcr.io/acme/platform", TrustedCI: []string{"repo:acme/*"}, GateSources: []string{"prom"}, DeliveryClusters: []string{"eu-prod"}, Sources: []Source{ci}}
	for _, s := range []Source{reg, ci, graf, flux} {
		if u, err := SourceUses(s, full); err != nil || len(u) != 1 {
			t.Errorf("%s: %v %v", s.Name, u, err)
		}
		if _, err := SourceUses(s, SourceUseFacts{}); err == nil {
			t.Errorf("%s: unread facts read as not in use", s.Name)
		}
	}
	full.Sources = []Source{ci, ci2}
	if u, err := SourceUses(ci, full); err != nil || u != nil {
		t.Errorf("a second CI source with the same identity frees the first: %v %v", u, err)
	}
	none := SourceUseFacts{Registry: "quay.io/x", TrustedCI: []string{}, GateSources: []string{}, DeliveryClusters: []string{}}
	for _, s := range []Source{reg, ci, graf, flux, src("k", `{"type":"kubernetes","member":"c"}`)} {
		if u, err := SourceUses(s, none); err != nil || u != nil {
			t.Errorf("%s: %v %v", s.Name, u, err)
		}
	}
}

// TestSourceSettingsBounds: sources.allowedHosts is bounded and closed.
func TestSourceSettingsBounds(t *testing.T) {
	if _, err := ParseTrust([]byte("sources:\n  allowedHosts: [\"*.acme.io\", \"g.tools.net:8443\"]\n")); err != nil {
		t.Fatal(err)
	}
	for _, raw := range []string{"sources:\n  allowedHosts: [\"https://acme.io\"]\n", "sources:\n  other: 1\n",
		"sources:\n  allowedHosts: [" + strings.Repeat("\"a.io\",", MaxAllowedHosts) + "\"a.io\"]\n"} {
		if _, err := ParseTrust([]byte(raw)); err == nil {
			t.Errorf("accepted %q", raw)
		}
	}
}

// TestSourcePerson (A5): deleting a federation credential or the only
// applier needs a person; another applier or a plain source does not.
func TestSourcePerson(t *testing.T) {
	argo := src("argo", `{"type":"argocd","url":"https://argo.acme.io","project":"p","cluster":"eu-prod","namespace":"payments"}`)
	flux := src("flux", `{"type":"flux","cluster":"us-west","namespace":"web"}`)
	child := src("child", `{"type":"pacto-installation","url":"https://child.acme.io","token":{"secretKeyRef":{"name":"c","key":"t"}}}`)
	k8s := src("k8s", `{"type":"kubernetes","member":"eu-prod"}`)
	person := []refusal.Code{refusal.DestructiveNeedsPerson}
	for _, c := range []struct {
		s    Source
		all  []Source
		want []refusal.Code
	}{{argo, []Source{argo}, person}, {argo, []Source{argo, flux}, nil}, {child, []Source{child, argo, flux}, person}, {k8s, []Source{k8s}, nil}} {
		if got := SourcePerson(c.s, c.all); !slices.Equal(got, c.want) {
			t.Errorf("%s in %d: %v", c.s.Name, len(c.all), got)
		}
	}
	if plannerDecides(Change{Action: ActionDelete}) != nil {
		t.Fatal("the source planner decides")
	}
}

// TestHostRefusalExported: the exported check refuses a host the
// installation does not allow, as CheckSource does.
func TestHostRefusalExported(t *testing.T) {
	if r := HostRefusal(src("x", `{"type":"backstage","url":"https://evil.example"}`), Facts{}); r == nil || r.Code != refusal.HostNotAllowed || strings.Contains(r.Message, "sources.allowedHosts") {
		t.Fatalf("%+v", r)
	}
	// a host outside the list names the allowed hosts in words and in closest, never a bare config key (unified audit U17)
	read := Facts{Read: true, Trust: &Trust{Sources: SourceSettings{AllowedHosts: []string{"*.acme.io", "argo.tools.net:8443"}}}}
	r := HostRefusal(src("x", `{"type":"argocd","url":"https://evil.example"}`), read)
	if r == nil || r.Closest != "*.acme.io, argo.tools.net:8443" || !strings.Contains(r.Message, "it allows *.acme.io, argo.tools.net:8443") || strings.Contains(r.Message, "sources.allowedHosts") {
		t.Fatalf("%+v", r)
	}
	if r = HostRefusal(src("x", `{"type":"argocd","url":"https://evil.example"}`), Facts{Read: true, Trust: &Trust{}}); r == nil || !strings.Contains(r.Message, "it allows none yet") {
		t.Fatalf("%+v", r)
	}
}

// TestCheckSourceSaysTheFieldByItsLabel (R15-forms): the source check judges
// the name too, refuses a new connection under a name another holds, and
// names each field by the label its schema declares, the label the form
// shows (SourceFields), so the dashboard keeps no copy of either.
func TestCheckSourceSaysTheFieldByItsLabel(t *testing.T) {
	f := Facts{Read: true, Trust: &Trust{Sources: SourceSettings{AllowedHosts: []string{"*.acme.io"}}}}
	held := []Source{{Name: "argocd", Doc: map[string]any{"type": "argocd", "url": "https://a.acme.io", "cluster": "hub", "namespace": "apps"}}}
	for _, c := range []struct {
		name, s string
		doc     map[string]any
		isNew   bool
		want    string
	}{
		{"a name that is no name", "Argo", map[string]any{"type": "registry", "ref": "ghcr.io/acme"}, false, `NameInvalid@name The name "Argo" is no source name: use lower-case letters, digits and dashes, starting and ending with a letter or digit.`},
		{"a new connection under a held name", "argocd", map[string]any{"type": "registry", "ref": "ghcr.io/acme"}, true, "NameTaken@name A source named argocd is already connected: name this one differently, or edit argocd from Data sources."},
		{"a missing endpoint", "bs", map[string]any{"type": "backstage"}, false, "ParameterRequired@values.url Endpoint is required: give an https:// URL."},
		{"a registry that is no registry", "reg", map[string]any{"type": "registry", "ref": "https://ghcr.io"}, false, "ArgumentInvalid@values.ref Registry takes a registry and path, such as ghcr.io/acme."},
		{"a field with no format", "ci", map[string]any{"type": "ci", "issuer": "https://t.acme.io", "identity": ""}, false, "ArgumentInvalid@values.identity Trusted publisher identity is refused: minLength: got 0, want 1."},
		{"a part of a field left out", "bs", map[string]any{"type": "backstage", "url": "https://b.acme.io", "token": map[string]any{"secretKeyRef": map[string]any{"name": "bs"}}}, false, "ParameterRequired@values.token.secretKeyRef.key The field key of Secret reference is required."},
		{"a whole field left out", "reg", map[string]any{"type": "registry"}, false, "ParameterRequired@values.ref Registry is required: give a registry and path, such as ghcr.io/acme."},
	} {
		got, _ := CheckSource(Source{Name: c.s, Doc: c.doc, New: c.isNew}, held, f)
		if len(got) == 0 || string(got[0].Code)+"@"+got[0].Path+" "+got[0].Message != c.want {
			t.Errorf("%s: got %+v, want %s", c.name, got, c.want)
		}
	}
	if SourceFields()["cloud-inventory"]["account"].Title != "Cloud account" {
		t.Fatal("a source field's label is its schema title")
	}
}

// TestScopesOf (R15-forms): the scopes a source plan answers come from the
// overlap rule CheckSource refuses with: each offered scope another applier
// claims, and the first free one, the source's own scope first.
func TestScopesOf(t *testing.T) {
	argo := Source{Name: "argo", Doc: map[string]any{"type": "argocd", "cluster": "hub", "namespace": "payments"}}
	q := ScopeQuery{Clusters: []string{"hub", "eu"}, Namespaces: []string{"*", "payments", "shop"}}
	if ScopesOf(Source{Name: "r", Doc: map[string]any{"type": "registry"}}, []Source{argo}, q) != nil {
		t.Fatal("a source that is no applier holds no scope")
	}
	flux := Source{Name: "flux", Doc: map[string]any{"type": "flux", "cluster": "hub", "namespace": "shop"}}
	got := ScopesOf(flux, []Source{argo, flux}, q)
	if len(got.Held) != 2 || got.Held[0] != (SourceHold{Cluster: "hub", Namespace: "*", By: "argo", Type: "argocd"}) || got.Held[1].Namespace != "payments" {
		t.Fatalf("held: %+v", got.Held)
	}
	if *got.Free != (SourceScope{Cluster: "hub", Namespace: "shop"}) {
		t.Fatalf("the source's own free scope first: %+v", got.Free)
	}
	if got := ScopesOf(flux, []Source{argo}, ScopeQuery{Clusters: []string{"hub"}, Namespaces: []string{"payments"}}); got.Free != nil {
		t.Fatalf("every offered scope held: %+v", got.Free)
	}
	// R16-08: a free namespace of the cluster shown before another cluster
	if got := ScopesOf(Source{Name: "f", Doc: map[string]any{"type": "flux"}}, []Source{argo}, q); *got.Free != (SourceScope{Cluster: "hub", Namespace: "shop"}) {
		t.Fatalf("a free namespace on the first cluster: %+v", got.Free)
	}
	if got := ScopesOf(Source{Name: "f", Doc: map[string]any{"type": "flux"}}, []Source{argo}, ScopeQuery{Clusters: []string{"hub", "eu"}, Namespaces: []string{"*", "payments"}}); *got.Free != (SourceScope{Cluster: "eu", Namespace: "*"}) {
		t.Fatalf("every namespace on the next cluster once the first holds none free: %+v", got.Free)
	}
}

// TestScopesOfOffersAFreeScopeOnTheShownCluster (R16-08, RC05): the scope a
// connect form offers before the person chooses is one the overlap rule
// accepts, on the cluster the form shows whenever that cluster has a free
// namespace. Over generated appliers holding scopes, ScopesOf for a new
// applier shown on one cluster offers a free scope there when one is, and
// never a scope another applier claims (claimsSame, CheckSource's rule).
func TestScopesOfOffersAFreeScopeOnTheShownCluster(t *testing.T) {
	clusters, nss := []string{"hub", "eu", "us"}, []string{"*", "payments", "shop", "web"}
	at := func(name, cl, ns string) Source {
		return Source{Name: name, Doc: map[string]any{"type": "argocd", "cluster": cl, "namespace": ns}}
	}
	claimed := func(cl, ns string, others []Source) bool {
		return slices.ContainsFunc(others, func(o Source) bool { return claimsSame(at("new", cl, ns), o) })
	}
	r := rand.New(rand.NewPCG(16, 8))
	for i := range 2000 {
		var others []Source
		for j := range r.IntN(6) {
			others = append(others, at(fmt.Sprintf("a%d", j), clusters[r.IntN(len(clusters))], nss[r.IntN(len(nss))]))
		}
		shown := clusters[r.IntN(len(clusters))]
		got := ScopesOf(at("new", shown, "*"), others, ScopeQuery{Clusters: clusters, Namespaces: nss})
		freeThere := slices.ContainsFunc(nss, func(ns string) bool { return !claimed(shown, ns, others) })
		switch {
		case freeThere && (got.Free == nil || got.Free.Cluster != shown):
			t.Fatalf("case %d: %s has a free namespace, yet the form is offered %+v (holders %v)", i, shown, got.Free, others)
		case got.Free != nil && claimed(got.Free.Cluster, got.Free.Namespace, others):
			t.Fatalf("case %d: offered %+v, which the overlap rule refuses (holders %v)", i, *got.Free, others)
		}
	}
}
