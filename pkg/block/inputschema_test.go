package block

import (
	"context"
	"encoding/json"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/trianalab/pacto/v5/pkg/predicate"
	"github.com/trianalab/pacto/v5/pkg/refusal"
	"github.com/trianalab/pacto/v5/pkg/schemax"
	"github.com/trianalab/pacto/v5/pkg/validation"
)

// TestInputSchemaMirrorsParams: the input schema stays closed with its
// tiers, enums and bounds, a writeOnly parameter becomes a Secret
// reference and a default outside its node's bounds is dropped.
func TestInputSchemaMirrorsParams(t *testing.T) {
	var params schemax.Doc
	_ = json.Unmarshal([]byte(`{"type":"object","additionalProperties":false,"properties":{
	  "class":{"type":"string","enum":["small","large"],"default":"small","x-pacto-tier":"tunable"},
	  "storageGi":{"type":"integer","minimum":10,"maximum":500,"default":900},
	  "zones":{"type":"array","items":[{"type":"string","default":"a"}]},
	  "password":{"type":"string","writeOnly":true,"default":"hunter2"}}}`), &params)
	var got map[string]any
	if err := json.Unmarshal(InputSchema(Block{Params: params}), &got); err != nil {
		t.Fatal(err)
	}
	props := got["properties"].(map[string]any)
	class, storage := props["class"].(map[string]any), props["storageGi"].(map[string]any)
	for name, ok := range map[string]bool{
		"closed":          got["additionalProperties"] == false,
		"enum and tier":   reflect.DeepEqual(class["enum"], []any{"small", "large"}) && class["x-pacto-tier"] == "tunable",
		"valid default":   class["default"] == "small",
		"bounds":          storage["minimum"] == float64(10) && storage["maximum"] == float64(500),
		"default dropped": storage["default"] == nil,
		"items kept":      props["zones"].(map[string]any)["items"].([]any)[0].(map[string]any)["default"] == "a",
		"secret ref":      jsonEqual(props["password"], secretRef()),
	} {
		if !ok {
			t.Errorf("%s: %v", name, got)
		}
	}
	if params["properties"].(map[string]any)["password"].(map[string]any)["writeOnly"] != true {
		t.Error("InputSchema changed the block's parameters")
	}
}

func jsonEqual(a, b any) bool {
	x, _ := json.Marshal(a)
	y, _ := json.Marshal(b)
	return string(x) == string(y)
}

// TestKindsRegisterSeventeen: every kind the domain model names is a row,
// in the order stories added them; a planned row carries its document and
// adapter, a pending one names the story that fills it.
func TestKindsRegisterSeventeen(t *testing.T) {
	var kinds []Kind
	for _, k := range Kinds() {
		if k.Pending == "" && (len(k.Document) == 0 || k.Adapter == "") || k.Person == nil || k.SchemaSource == "" {
			t.Errorf("%s: %+v", k.Kind, k)
		}
		kinds = append(kinds, k.Kind)
	}
	want := []Kind{KindService, KindOffering, KindGoldenPath, KindEnvironmentOffering, KindLadder, KindPolicy, KindAgentAccess,
		KindSettings, KindAdoption, KindSource, KindProducer, KindClusterMember, KindCatalog, KindPlacement, KindInterface, KindAdapter, KindStage}
	if !reflect.DeepEqual(kinds, want) {
		t.Fatalf("kinds %v", kinds)
	}
}

// TestEnvironmentKindSpecRow: the environment-offering row is filled: its
// document is the contract schema, Crossplane applies it, a delete or
// retire needs a person with EnvironmentDeleteNeedsPerson and an edit
// none (its plan decides), and its publish records the provision intent.
func TestEnvironmentKindSpecRow(t *testing.T) {
	i := slices.IndexFunc(Kinds(), func(s KindSpec) bool { return s.Kind == KindEnvironmentOffering })
	s := Kinds()[i]
	if s.Pending != "" || s.Adapter != "crossplane" || !s.Consumed || len(s.Document) == 0 || s.AuditPredicate != predicate.ProvisionIntent || s.InUseCode != refusal.EnvironmentInUse {
		t.Fatalf("%+v", s)
	}
	for action, want := range map[Action][]refusal.Code{ActionDelete: {refusal.EnvironmentDeleteNeedsPerson}, ActionRetire: {refusal.EnvironmentDeleteNeedsPerson}, ActionEdit: nil} {
		if got := s.Person(Change{Action: action}); !slices.Equal(got, want) {
			t.Errorf("%s: %v", action, got)
		}
	}
}

// TestClusterMemberKindSchemaIsItsDocument: the cluster-member row's schema
// is its own document at revision 1.
func TestClusterMemberKindSchemaIsItsDocument(t *testing.T) {
	i := slices.IndexFunc(Kinds(), func(s KindSpec) bool { return s.Kind == KindClusterMember })
	doc, rev, err := Kinds()[i].Schema(t.Context(), nil, Target{})
	if err != nil || rev != "1" || string(doc) != string(memberDocument) {
		t.Fatalf("%q %v", rev, err)
	}
}

// TestInputSchemaForReadsTheInstallationLists (cold test r2 C4): with the
// installation's allowed lists, a field closed against one reads them as
// its schema: an issuer as an enum, a host with the allowed domains in its
// description. An empty or unread list leaves the field as published.
func TestInputSchemaForReadsTheInstallationLists(t *testing.T) {
	var params schemax.Doc
	_ = json.Unmarshal([]byte(`{"type":"object","properties":{
	  "host":{"type":"string","description":"The host.","x-pacto-allowed":"domains"},
	  "issuer":{"type":"string","x-pacto-allowed":"issuers"},
	  "provider":{"type":"string","x-pacto-allowed":"identity-providers"}}}`), &params)
	lists := &validation.AllowedLists{Domains: []string{"apps.acme.io", "shop.acme.io"}, Issuers: []string{"internal-ca"}}
	var got struct {
		Properties map[string]map[string]any `json:"properties"`
	}
	if err := json.Unmarshal(InputSchemaFor(Block{Params: params}, lists), &got); err != nil {
		t.Fatal(err)
	}
	p := got.Properties
	if !reflect.DeepEqual(p["issuer"]["enum"], []any{"internal-ca"}) || p["host"]["description"] != "The host. The installation allows hosts under apps.acme.io, shop.acme.io." ||
		p["provider"]["enum"] != nil || p["host"]["enum"] != nil {
		t.Errorf("got %v", p)
	}
	if string(InputSchemaFor(Block{Params: params}, nil)) != string(InputSchema(Block{Params: params})) {
		t.Error("with no lists read the schema is as published")
	}
}

// TestRefOfLooksUpKindName (cold test r2 M15): <kind>/<name> is found in
// the organization index, page after page; any other arg is a reference.
func TestRefOfLooksUpKindName(t *testing.T) {
	pg := Block{Ref: Ref{Repo: "r/acme/postgresql", Version: "1.0.0", Digest: "sha256:pg"}, Kind: KindOffering, Name: "postgresql"}
	other := Block{Ref: Ref{Repo: "r/acme/cache", Version: "1.0.0", Digest: "sha256:c"}, Kind: KindOffering, Name: "cache"}
	k := NewKernel(Options{Registry: &pagedRegistry{pages: [][]Block{{other}, {pg}}}})
	if r, err := k.RefOf(t.Context(), "r/acme", "offering/postgresql"); err != nil || r != pg.Ref {
		t.Errorf("found %v %v", r, err)
	}
	if r, _ := k.RefOf(t.Context(), "", "oci://r/acme/x:1.0.0@sha256:x"); r.Digest != "sha256:x" {
		t.Errorf("a reference: %v", r)
	}
	_, err := k.RefOf(t.Context(), "", "offering/mysql")
	if rf, ok := refusal.As(err); !ok || rf.Code != refusal.NotFound || !strings.Contains(rf.Message, "the configured registry") || !strings.Contains(rf.Message, "read in part") {
		t.Errorf("unknown: %v", err)
	}
	k = NewKernel(Options{Registry: &pagedRegistry{err: refusal.New(refusal.RegistryUnreadable, "r", "down")}})
	if _, err := k.RefOf(t.Context(), "r", "offering/postgresql"); err == nil {
		t.Error("an unreadable index")
	}
}

// TestRefOfLadderReadsTheMap (unified audit W23): the platform map is one
// document, so ladder/<name> resolves to the map that holds that ladder;
// a ladder no map holds is NotFound.
func TestRefOfLadderReadsTheMap(t *testing.T) {
	m := Block{Ref: Ref{Repo: "r/acme/ladder", Digest: "sha256:m"}, Kind: KindLadder, Name: "platform",
		Files: map[string][]byte{string(KindLadder) + ".yaml": []byte("ladders: [{name: default, path: [dev, prod]}]\n")}}
	k := NewKernel(Options{Registry: (&fakeRegistry{}).add(m)})
	if r, err := k.RefOf(t.Context(), "r/acme", "ladder/default"); err != nil || r != m.Ref {
		t.Errorf("ladder/default = %v %v", r, err)
	}
	if _, err := k.RefOf(t.Context(), "r/acme", "ladder/web"); err == nil {
		t.Error("a ladder no map holds resolved")
	}
}

// pagedRegistry lists pages one per cursor, the last one partial.
type pagedRegistry struct {
	pages [][]Block
	err   error
}

func (p *pagedRegistry) Resolve(context.Context, Ref) (Block, error)  { return Block{}, nil }
func (p *pagedRegistry) Head(context.Context, string) (string, error) { return "", nil }
func (p *pagedRegistry) Previous(context.Context, Ref) (Ref, error)   { return Ref{}, nil }
func (p *pagedRegistry) List(_ context.Context, q ListQuery) (ListPage, error) {
	if p.err != nil {
		return ListPage{}, p.err
	}
	i := 0
	if q.Cursor != "" {
		i = 1
	}
	page := ListPage{Blocks: p.pages[i]}
	if i == 0 {
		page.Next = "1"
	} else {
		page.Partial = "one repository unread"
	}
	return page, nil
}
