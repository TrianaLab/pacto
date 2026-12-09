package app

import (
	"context"
	"strings"
	"testing"

	"github.com/trianalab/pacto/v4/pkg/block"
	"github.com/trianalab/pacto/v4/pkg/catalogpack"
	"github.com/trianalab/pacto/v4/pkg/publish"
	"github.com/trianalab/pacto/v4/pkg/refusal"
)

// catalogID is the keyless identity installation A signs its catalog as.
const catalogID = "https://github.com/platform-a/catalog/.github/workflows/release.yml@refs/heads/main"

// signedCatalog is B's row for e's starter pack, signed keyless as
// catalogID; its entries are signed by the vendor key.
func (e *importEnv) signedCatalog(t *testing.T) block.Catalog {
	t.Helper()
	e.keylessSign(t, catalogID, e.ref.Repo, e.head(t, e.ref.String()).Digest)
	return block.Catalog{Name: "starter", Ref: e.ref.String(), Identity: catalogID, Issuer: importCI}
}

// reading is B's caller trusting pubs and reading catalogs.
func (e *importEnv) reading(t *testing.T, catalogs []block.Catalog, pubs ...block.Publisher) context.Context {
	ctx := e.trusting(t, pubs...)
	c := BlockCallerOf(ctx)
	c.Facts.Trust.Catalogs = catalogs
	return WithBlockCaller(ctx, c)
}

func (e *importEnv) listCatalogs(t *testing.T, ctx context.Context) block.ListPage {
	t.Helper()
	page, err := e.svc.BlockKernel().List(ctx, block.ListQuery{Source: block.SourceCatalogs})
	if err != nil {
		t.Fatal(err)
	}
	return page
}

// TestCatalogSourceListsEntries: a verified catalog lists its offerings
// and golden paths (never its packages), each judged by the publishers B
// trusts, with the publisher's verdict shown.
func TestCatalogSourceListsEntries(t *testing.T) {
	e := newImportEnv(t)
	row := e.signedCatalog(t)
	e.verdictBy(t, e.host+"/vendor/catalog/postgresql", e.pg, block.VerdictPassed, "2026-11-01T00:00:00Z", e.vendor)
	page := e.listCatalogs(t, e.reading(t, []block.Catalog{row}, block.Publisher{Key: e.vendorPEM}))
	if len(page.Blocks) != 2 || page.Partial != "" || len(page.Limitations) != 0 {
		t.Fatalf("%+v", page)
	}
	pg, gp := page.Blocks[0], page.Blocks[1]
	if pg.Kind != block.KindOffering || pg.Ref.Digest != e.pg || pg.Provenance.Catalog != "starter" || pg.Provenance.Origin != block.OriginCatalog ||
		pg.Provenance.Trust != block.TrustTrusted || !strings.HasPrefix(pg.Provenance.Signer, "the key ") || pg.Provenance.Verdict != block.VerdictPassed {
		t.Fatalf("%+v", pg)
	}
	if gp.Kind != block.KindGoldenPath || gp.Provenance.Verdict != "none" {
		t.Fatalf("%+v", gp)
	}
}

// TestCatalogSourceTrustsNobody: trusting nobody, no entry signature
// verifies: each entry is listed, never trusted.
func TestCatalogSourceTrustsNobody(t *testing.T) {
	e := newImportEnv(t)
	page := e.listCatalogs(t, e.reading(t, []block.Catalog{e.signedCatalog(t)}))
	if page.Blocks[0].Provenance.Trust != string(refusal.BlockSignatureUnverified) || page.Blocks[0].Provenance.Signer != "" {
		t.Fatalf("%+v", page.Blocks[0])
	}
}

// TestCatalogSourceEntryJudgedByPublisherList: a catalog B trusts lists a
// block another identity signed: the entry names that publisher and is
// BlockPublisherNotTrusted, so importing it is held.
func TestCatalogSourceEntryJudgedByPublisherList(t *testing.T) {
	e := newImportEnv(t)
	repo := e.host + "/vendor/catalog/postgresql"
	mallory := "https://github.com/mallory/blocks/.github/workflows/release.yml@refs/heads/main"
	e.keylessSign(t, mallory, repo, e.pg)
	e.ref = e.pushPack(t, catalogpack.Pack{Name: "starter", Version: "1.3.0", Entries: []catalogpack.Entry{
		{Name: "postgresql", Kind: catalogpack.KindOffering, Ref: repo + "@" + e.pg, Version: "1.0.0"},
	}}, nil)
	ctx := e.reading(t, []block.Catalog{e.signedCatalog(t)}, block.Publisher{Identity: catalogID, Issuer: importCI})
	page := e.listCatalogs(t, ctx)
	if p := page.Blocks[0].Provenance; p.Trust != string(refusal.BlockPublisherNotTrusted) || p.Publisher != mallory+" from "+importCI || p.Signer != "" {
		t.Fatalf("%+v", p)
	}
	p, err := e.svc.BlockKernel().PlanChange(ctx, e.change(block.Ref{Repo: "starter/postgresql"}, ""))
	refusedWith(t, err, p, refusal.BlockPublisherNotTrusted)
}

// TestCatalogSourceRefusals: a catalog whose signature names another
// identity, that the registry does not hold or cannot read, that is no
// pack, or whose trusted root cannot be read is left out, named in the
// page's limitations, and the page is partial.
func TestCatalogSourceRefusals(t *testing.T) {
	e := newImportEnv(t)
	row := e.signedCatalog(t)
	other := row
	other.Identity = "https://github.com/mallory/catalog/.github/workflows/release.yml@refs/heads/main"
	missing := row
	missing.Ref = e.ref.Repo + ":9.9.9"
	bundle := row
	bundle.Ref = e.host + "/vendor/catalog/postgresql:1.0.0"
	e.keylessSign(t, catalogID, e.host+"/vendor/catalog/postgresql", e.pg)
	for code, r := range map[refusal.Code]block.Catalog{refusal.BlockSignatureUnverified: other, refusal.NotFound: missing, refusal.ArgumentInvalid: bundle} {
		page := e.listCatalogs(t, e.reading(t, []block.Catalog{r}))
		if len(page.Blocks) != 0 || page.Partial == "" || !strings.Contains(page.Limitations[0], string(code)) {
			t.Errorf("%s: %+v", code, page)
		}
	}
	ctx := e.reading(t, []block.Catalog{row})
	c := BlockCallerOf(ctx)
	c.Declare.Store = catalogHeadFails{e.reg.(*publish.Client), "starter-catalog"}
	if page := e.listCatalogs(t, WithBlockCaller(ctx, c)); !strings.Contains(page.Limitations[0], string(refusal.RegistryUnreadable)) {
		t.Errorf("%+v", page)
	}
	c = BlockCallerOf(ctx)
	c.Declare.Signing.TrustedRoot += ".missing"
	if page := e.listCatalogs(t, WithBlockCaller(ctx, c)); !strings.Contains(page.Limitations[0], string(refusal.ArgumentInvalid)) {
		t.Errorf("%+v", page)
	}
	c = BlockCallerOf(ctx)
	c.Declare.RequirePostQuantum = true
	if page := e.listCatalogs(t, WithBlockCaller(ctx, c)); !strings.Contains(page.Limitations[0], string(refusal.PostQuantumSignatureRequired)) {
		t.Errorf("%+v", page)
	}
}

// TestImportByCatalogEntryName: import:<catalog>/<entry> imports the entry
// that catalog lists, pinned by the digest it names, and the acceptance
// names that catalog; an entry it does not
// list is NotFound and a catalog it cannot read refuses as the listing does.
func TestImportByCatalogEntryName(t *testing.T) {
	e := newImportEnv(t)
	row := e.signedCatalog(t)
	ctx := e.reading(t, []block.Catalog{row}, block.Publisher{Key: e.vendorPEM})
	acc := acceptanceOf(t, e.plan(t, ctx, e.change(block.Ref{Repo: "starter/postgresql"}, "")))
	if acc.Source != e.host+"/vendor/catalog/postgresql@"+e.pg || acc.Catalog != "starter" {
		t.Fatalf("%+v", acc)
	}
	if _, err := e.svc.BlockKernel().PlanChange(ctx, e.change(block.Ref{Repo: "starter/redis"}, "")); !isRefusal(err, refusal.NotFound) {
		t.Fatal(err)
	}
	bad := row
	bad.Identity = "https://github.com/mallory/catalog/.github/workflows/release.yml@refs/heads/main"
	if _, err := e.svc.BlockKernel().PlanChange(e.reading(t, []block.Catalog{bad}), e.change(block.Ref{Repo: "starter/postgresql"}, "")); !isRefusal(err, refusal.BlockSignatureUnverified) {
		t.Fatal(err)
	}
	// A name no catalog carries is a registry reference, named by no version.
	if _, err := e.svc.BlockKernel().PlanChange(ctx, e.change(block.Ref{Repo: "other/postgresql"}, "")); !isRefusal(err, refusal.ArgumentInvalid) {
		t.Fatal(err)
	}
}
