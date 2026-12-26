package block

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/trianalab/pacto/v5/pkg/refusal"
)

// fakeCatalogs serves catalogs by name, or the error a name maps to, and
// trusts the entries whose publisher it names.
type fakeCatalogs struct {
	entries map[string][]Block
	errs    map[string]error
	trusted map[string]bool
	judged  int
}

func (f *fakeCatalogs) Entries(_ context.Context, c Catalog) ([]Block, error) {
	return f.entries[c.Name], f.errs[c.Name]
}

func (f *fakeCatalogs) Judge(_ context.Context, b *Block) {
	f.judged++
	b.Provenance.Publisher = "pub-" + b.Name
	b.Provenance.Trust = string(refusal.BlockPublisherNotTrusted)
	if f.trusted[b.Name] {
		b.Provenance.Trust = TrustTrusted
	}
}

// catalogBlocks are n offerings listed in catalog name.
func catalogBlocks(name string, n int) []Block {
	out := make([]Block, n)
	for i := range out {
		e := fmt.Sprintf("%s-e%d", name, i)
		out[i] = Block{Kind: KindOffering, Name: e, Ref: pinned("reg.io/" + name + "/" + e), Provenance: Provenance{Origin: OriginCatalog, Catalog: name}}
	}
	return out
}

func catalogRow(name string) Catalog {
	return Catalog{Name: name, Ref: "reg.io/catalogs/" + name + ":1.0.0", Identity: "a@x", Issuer: "https://issuer"}
}

// catalogKernel is a kernel whose installation reads the catalogs names.
func catalogKernel(f *fakeCatalogs, names ...string) *Kernel {
	t := &Trust{}
	for _, n := range names {
		t.Catalogs = append(t.Catalogs, catalogRow(n))
	}
	return NewKernel(Options{Catalogs: f, Facts: func(context.Context) Facts { return Facts{Read: true, Trust: t} }})
}

func TestCatalogListsEntries(t *testing.T) {
	f := &fakeCatalogs{entries: map[string][]Block{"a": catalogBlocks("a", 3), "b": catalogBlocks("b", 2)}, trusted: map[string]bool{"a-e0": true}}
	k := catalogKernel(f, "a", "b")
	page, err := k.List(t.Context(), ListQuery{Source: SourceCatalogs, Limit: 4})
	if err != nil || len(page.Blocks) != 4 || page.Next != "4" || page.Partial != "" || page.AsOf == "" || f.judged != 4 {
		t.Fatalf("%+v %v", page, err)
	}
	if b := page.Blocks[0]; b.Provenance.Catalog != "a" || b.Provenance.Origin != OriginCatalog || b.Provenance.Trust != TrustTrusted || b.Provenance.Publisher != "pub-a-e0" {
		t.Fatalf("%+v", b.Provenance)
	}
	next, err := k.List(t.Context(), ListQuery{Source: SourceCatalogs, Cursor: page.Next})
	if err != nil || len(next.Blocks) != 1 || next.Blocks[0].Name != "b-e1" || next.Next != "" {
		t.Fatalf("%+v %v", next, err)
	}
}

func TestCatalogListCursorAndKind(t *testing.T) {
	k := catalogKernel(&fakeCatalogs{entries: map[string][]Block{"a": catalogBlocks("a", 3), "b": catalogBlocks("b", 2)}}, "a", "b")
	if only, _ := k.List(t.Context(), ListQuery{Source: SourceCatalogs, Kind: KindGoldenPath}); len(only.Blocks) != 0 {
		t.Fatalf("kind filter: %+v", only)
	}
	for _, c := range []string{"x", "-1", "6"} {
		if _, err := k.List(t.Context(), ListQuery{Source: SourceCatalogs, Cursor: c}); !isCode(err, refusal.ArgumentInvalid) {
			t.Errorf("cursor %q: %v", c, err)
		}
	}
	if _, err := k.List(t.Context(), ListQuery{Source: "helm"}); !isCode(err, refusal.ArgumentInvalid) {
		t.Errorf("unknown source: %v", err)
	}
}

func TestCatalogUnverifiedHidden(t *testing.T) {
	f := &fakeCatalogs{entries: map[string][]Block{"a": catalogBlocks("a", 1), "b": catalogBlocks("b", 2)},
		errs: map[string]error{"b": refusal.New(refusal.BlockSignatureUnverified, "catalog:b", "no signature by a@x verifies")}}
	page, err := catalogKernel(f, "a", "b").List(t.Context(), ListQuery{Source: SourceCatalogs})
	if err != nil || len(page.Blocks) != 1 || page.Blocks[0].Provenance.Catalog != "a" {
		t.Fatalf("%+v %v", page, err)
	}
	if len(page.Limitations) != 1 || !strings.Contains(page.Limitations[0], "catalog b: BlockSignatureUnverified") || !strings.Contains(page.Partial, "b") {
		t.Fatalf("%+v", page)
	}
}

func TestCatalogUnreadableIsPartial(t *testing.T) {
	f := &fakeCatalogs{errs: map[string]error{"a": errors.New("connection refused")}}
	page, err := catalogKernel(f, "a").List(t.Context(), ListQuery{Source: SourceCatalogs})
	if err != nil || len(page.Blocks) != 0 || page.Partial == "" || !strings.Contains(page.Limitations[0], "connection refused") {
		t.Fatalf("%+v %v", page, err)
	}
	unread := NewKernel(Options{Catalogs: f, Facts: func(context.Context) Facts { return Facts{} }})
	// the reason and how to give the list (cold test r12 M16)
	if page, err := unread.List(t.Context(), ListQuery{Source: SourceCatalogs}); err != nil || !strings.Contains(page.Partial, "trust list could not be read: no --trust-file") ||
		len(page.Limitations) != 1 || !strings.Contains(page.Limitations[0], "--trust-file <file>") {
		t.Fatalf("unread trust: %+v %v", page, err)
	}
	none := catalogKernel(f)
	if page, err := none.List(t.Context(), ListQuery{Source: SourceCatalogs}); err != nil || page.Partial != "" || len(page.Limitations) != 1 {
		t.Fatalf("no catalogs: %+v %v", page, err)
	}
	noReader := catalogKernel(nil, "a")
	noReader.o.Catalogs = nil
	if page, err := noReader.List(t.Context(), ListQuery{Source: SourceCatalogs}); err != nil || !strings.Contains(page.Partial, "no catalog reader") {
		t.Fatalf("no reader: %+v %v", page, err)
	}
}

func TestCatalogEntryJudgedByPublisherList(t *testing.T) {
	// The catalog verifies (it is listed), yet its entry is judged by the
	// publishers alone: a trusted catalog vouches for no block.
	f := &fakeCatalogs{entries: map[string][]Block{"a": catalogBlocks("a", 2)}, trusted: map[string]bool{"a-e1": true}}
	page, _ := catalogKernel(f, "a").List(t.Context(), ListQuery{Source: SourceCatalogs})
	if page.Blocks[0].Provenance.Trust != string(refusal.BlockPublisherNotTrusted) || page.Blocks[1].Provenance.Trust != TrustTrusted {
		t.Fatalf("%+v", page.Blocks)
	}
}

func TestCatalogBounds(t *testing.T) {
	f := &fakeCatalogs{entries: map[string][]Block{"a": catalogBlocks("a", MaxCatalogEntries+1), "b": catalogBlocks("b", MaxCatalogEntries)}}
	page, err := catalogKernel(f, "a", "b").List(t.Context(), ListQuery{Source: SourceCatalogs, Limit: 1000})
	if err != nil || len(page.Blocks) != MaxListPage || f.judged != MaxListPage || !strings.Contains(page.Limitations[0], "more than 128") {
		t.Fatalf("%d blocks, %d judged, %+v %v", len(page.Blocks), f.judged, page.Limitations, err)
	}
	var names []string
	for i := range MaxCatalogs + 1 {
		names = append(names, fmt.Sprintf("c%d", i))
	}
	many := &fakeCatalogs{}
	page, err = catalogKernel(many, names...).List(t.Context(), ListQuery{Source: SourceCatalogs})
	if err != nil || !strings.Contains(page.Partial, "more than 16") || many.judged != 0 {
		t.Fatalf("%+v %v", page, err)
	}
}

func TestCatalogRestrict(t *testing.T) {
	f := &fakeCatalogs{entries: map[string][]Block{"a": catalogBlocks("a", 1), "b": catalogBlocks("b", 1)}}
	visible := map[string]bool{"reg.io/catalogs/a": true}
	page, err := catalogKernel(f, "a", "b").List(t.Context(), ListQuery{Source: SourceCatalogs, Visible: visible})
	if err != nil || len(page.Blocks) != 1 || page.Blocks[0].Provenance.Catalog != "a" || page.Partial != "" {
		t.Fatalf("%+v %v", page, err)
	}
	if len(page.Limitations) != 1 || !strings.Contains(page.Limitations[0], "catalog b: outside your view") {
		t.Fatalf("%+v", page.Limitations)
	}
}

// TestImportedCatalogListed: a catalog imported as a catalog block is read
// beside the trust list's; one under a name the list holds, or one that
// does not parse, is not read twice.
func TestImportedCatalogListed(t *testing.T) {
	doc := func(name string) Block {
		return Block{Kind: KindCatalog, Name: name, Ref: Ref{Repo: "reg.io/pacto-catalogs", Version: name + "-1", Digest: "sha256:" + name},
			Files: map[string][]byte{"catalog.yaml": []byte("name: " + name + "\nref: reg.io/catalogs/" + name + ":1.0.0\nidentity: a@x\nissuer: https://issuer\n")}}
	}
	reg := (&fakeRegistry{}).add(doc("b")).add(doc("a")).add(Block{Kind: KindCatalog, Name: "bad", Ref: Ref{Repo: "reg.io/pacto-catalogs", Digest: "sha256:bad"}, Files: map[string][]byte{"catalog.yaml": []byte("name: bad\n")}})
	f := &fakeCatalogs{entries: map[string][]Block{"a": catalogBlocks("a", 1), "b": catalogBlocks("b", 2)}}
	k := NewKernel(Options{Catalogs: f, Registry: reg, Facts: func(context.Context) Facts {
		return Facts{Read: true, Trust: &Trust{Catalogs: []Catalog{catalogRow("a")}}}
	}})
	page, err := k.List(t.Context(), ListQuery{Source: SourceCatalogs})
	if err != nil || len(page.Blocks) != 3 || page.Blocks[1].Provenance.Catalog != "b" || page.Partial != "" {
		t.Fatalf("%+v %v", page, err)
	}
	if _, err := ParseCatalog(map[string]any{"name": "bad"}); err == nil {
		t.Fatal("a catalog with no ref is refused")
	}
}

// errListRegistry is a registry whose List answers err.
type errListRegistry struct {
	*fakeRegistry
	err error
}

func (r errListRegistry) List(context.Context, ListQuery) (ListPage, error) { return ListPage{}, r.err }

// TestImportedCatalogsUnread: with no registry named only the trust list's
// catalogs are read; imported ones that cannot be read, or past
// MaxCatalogs, are a limitation naming why, never a silent page.
func TestImportedCatalogsUnread(t *testing.T) {
	f := &fakeCatalogs{entries: map[string][]Block{"a": catalogBlocks("a", 1)}}
	kernel := func(reg Resolver, names ...string) *Kernel {
		tr := &Trust{}
		for _, n := range names {
			tr.Catalogs = append(tr.Catalogs, catalogRow(n))
		}
		return NewKernel(Options{Catalogs: f, Registry: reg, Facts: func(context.Context) Facts { return Facts{Read: true, Trust: tr} }})
	}
	page, err := kernel(errListRegistry{&fakeRegistry{}, refusal.New(refusal.NoRegistry, "registry", "no registry named")}, "a").List(t.Context(), ListQuery{Source: SourceCatalogs})
	if err != nil || len(page.Blocks) != 1 || len(page.Limitations) != 0 {
		t.Fatalf("no registry named: %+v %v", page, err)
	}
	page, err = kernel(errListRegistry{&fakeRegistry{}, errors.New("registry down")}, "a").List(t.Context(), ListQuery{Source: SourceCatalogs})
	if err != nil || len(page.Blocks) != 1 || len(page.Limitations) != 1 || !strings.Contains(page.Limitations[0], "registry down") {
		t.Fatalf("registry down: %+v %v", page, err)
	}
	var names []string
	for i := range MaxCatalogs {
		names = append(names, "c"+strconv.Itoa(i))
	}
	reg := (&fakeRegistry{}).add(Block{Kind: KindCatalog, Name: "extra", Ref: Ref{Repo: "reg.io/pacto-catalogs", Digest: "sha256:extra"},
		Files: map[string][]byte{"catalog.yaml": []byte("name: extra\nref: reg.io/catalogs/extra:1.0.0\nidentity: a@x\nissuer: https://issuer\n")}})
	page, _ = kernel(reg, names...).List(t.Context(), ListQuery{Source: SourceCatalogs})
	if !slices.ContainsFunc(page.Limitations, func(l string) bool { return strings.Contains(l, "so extra and the rest were not read") }) {
		t.Fatalf("past MaxCatalogs: %+v", page.Limitations)
	}
	if _, err := ParseCatalog(map[string]any{"name": 3}); err == nil {
		t.Fatal("a catalog whose name is no string is refused")
	}
}

// TestListQueryNamed: a lister filters an entry by its name before it reads
// the block, ignoring case (unified audit U51).
func TestListQueryNamed(t *testing.T) {
	q := ListQuery{Q: "Pay"}
	if !q.Named("payments-api") || q.Named("orders") {
		t.Fatal("Named does not match the name by its text, ignoring case")
	}
}
