package block

import (
	"cmp"
	"context"
	"encoding/json"
	"fmt"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/trianalab/pacto/v5/pkg/contract"
	"github.com/trianalab/pacto/v5/pkg/producer"
	"github.com/trianalab/pacto/v5/pkg/refusal"
	"github.com/trianalab/pacto/v5/pkg/words"
)

// TrustTrusted is the Provenance.Trust of a catalog entry whose publisher
// the installation trusts; any other value is the code that would hold its
// import.
const TrustTrusted = "trusted"

// MaxCatalogEntries is the most entries one catalog lists
// (catalogpack.MaxEntries), charged before any entry is judged.
const MaxCatalogEntries = 128

// Catalogs reads the catalogs an installation lists. Entries are c's
// entries, each with its kind, name and pinned reference, origin catalog
// and Provenance.Catalog set, read only once c's signature verified against
// c's identity and issuer: an error (BlockSignatureUnverified for a
// signature that does not verify) leaves c out. Judge fills one entry's
// publisher, its Trust under the installation's publishers and the
// publisher's suite verdict: a catalog is a list, never an authority.
type Catalogs interface {
	Entries(ctx context.Context, c Catalog) ([]Block, error)
	Judge(ctx context.Context, b *Block)
}

// List is one page of blocks, at most MaxListPage: the registry's
// organization index, or the catalogs the installation reads. A consumable
// listing lists offerings only.
func (k *Kernel) List(ctx context.Context, q ListQuery) (ListPage, error) {
	if r := listRefusal(q); r != nil {
		return ListPage{}, r
	}
	if q.Consumable {
		q.Kind = KindOffering
	}
	if q.Limit <= 0 || q.Limit > MaxListPage {
		q.Limit = MaxListPage
	}
	if q.Source == SourceCatalogs {
		return k.listCatalogs(ctx, q)
	}
	return k.listRegistry(ctx, q)
}

// listRefusal refuses a listing q names wrongly: a filter of the touched
// objects, a kind, state or source Pacto does not know, or a consumable
// listing of another kind than offering.
func listRefusal(q ListQuery) *refusal.Refusal {
	if r := touchedOnly(q); r != nil {
		return r
	}
	switch {
	case q.Kind != "" && !slices.ContainsFunc(Kinds(), func(s KindSpec) bool { return s.Kind == q.Kind }):
		return unknownKind(q.Kind)
	case q.State != "" && !slices.Contains(States, q.State):
		return refusal.New(refusal.ArgumentInvalid, "state", "no state "+string(q.State)+": use built, draft or inferred")
	case q.Source != "" && q.Source != SourceInstallation && q.Source != SourceCatalogs:
		return refusal.New(refusal.ArgumentInvalid, "source", "no source "+string(q.Source)+": use installation or catalogs")
	case q.Consumable && q.Kind != "" && q.Kind != KindOffering:
		return refusal.New(refusal.ArgumentInvalid, "consumable", "only offerings are consumed: list --kind offering --consumable")
	}
	return nil
}

// KindNames are the kinds Pacto knows, in Kinds order: what a listing's
// kind takes on the CLI and over MCP alike (cold test 5, M17).
func KindNames() []string {
	var names []string
	for _, s := range Kinds() {
		names = append(names, string(s.Kind))
	}
	return names
}

// ListPaging is how a listing pages, the one sentence pacto block list and
// pacto_block_list state (cold test 5, M17).
var ListPaging = fmt.Sprintf("A page holds at most %s, in the index's order: pass the cursor a page answers, with the same "+
	"arguments, for the next. A page reads the registry live, so it is never pinned and can shift when the index changes.", words.Count(MaxListPage, "block", "blocks"))

// unknownKind refuses a listing of a kind Pacto does not know, naming the
// kinds it does and the one kind spelled with dashes for underscores.
func unknownKind(kind Kind) *refusal.Refusal {
	names := KindNames()
	closest := strings.ReplaceAll(string(kind), "_", "-")
	if !slices.Contains(names, closest) {
		closest = ""
	}
	return refusal.New(refusal.ArgumentInvalid, "kind", "no kind "+string(kind)+": the kinds are "+strings.Join(names, ", ")).WithClosest(closest)
}

// listRegistry is one page of the registry's organization index, within
// the caller's view.
func (k *Kernel) listRegistry(ctx context.Context, q ListQuery) (ListPage, error) {
	if k.o.Registry == nil {
		return ListPage{}, noRegistry()
	}
	if !holdsVisible(q) {
		return ListPage{}, refusal.New(refusal.NotFound, "registry", "no block of your view is published under "+q.Registry).
			WithCLI("pacto block list --registry <host/path>").WithMCP(`pacto_block_list {"registry":"<host/path>"}`)
	}
	page, err := k.o.Registry.List(ctx, q)
	page.Blocks = slices.DeleteFunc(page.Blocks, func(b Block) bool { return !q.named(b.Name) })
	return keepVisible(q, page), err
}

// listCatalogs is one page of the entries of every catalog the
// installation's trust list names, in its order, each judged by the
// publishers it trusts. An unread trust list, or a catalog that cannot be
// read or whose signature does not verify, makes the page partial and is
// named in its limitations: unknown, never empty and fine. A catalog the
// caller's view hides is a limitation, never listed. No catalog listed
// lists nothing and says why.
func (k *Kernel) listCatalogs(ctx context.Context, q ListQuery) (ListPage, error) {
	page := ListPage{AsOf: time.Now().UTC().Format(time.RFC3339)}
	f := k.facts(ctx)
	if why := k.catalogsUnread(f); why != "" {
		page.Partial = why
		if !f.Read || f.Trust == nil {
			page.Limitations = append(page.Limitations, "Next: "+TrustUnreadNext)
		}
		return page, nil
	}
	catalogs, why := k.importedCatalogs(ctx, q, f.Trust.Catalogs)
	if why != "" {
		page.Limitations = append(page.Limitations, why)
	}
	if len(catalogs) == 0 {
		page.Limitations = append(page.Limitations, "blocks.catalogs lists no catalog and none is imported, so there is nothing to list: import one with pacto block plan catalog/<name>")
		return page, nil
	}
	var all []Block
	var unread []string
	for _, c := range catalogs {
		entries, why, hidden := k.catalogEntries(ctx, q, c)
		if why != "" {
			page.Limitations = append(page.Limitations, why)
		}
		if why != "" && !hidden {
			unread = append(unread, c.Name)
		}
		all = append(all, entries...)
	}
	if len(unread) > 0 {
		page.Partial = "not read whole: the catalogs " + strings.Join(unread, ", ") + ", whose entries are unknown"
	}
	if err := k.catalogPage(ctx, q, all, &page); err != nil {
		return ListPage{}, err
	}
	return page, nil
}

// catalogPage fills page with the entries of all from the position
// q.Cursor names, each judged, and the cursor of the next page.
func (k *Kernel) catalogPage(ctx context.Context, q ListQuery, all []Block, page *ListPage) error {
	start, err := strconv.Atoi(cmp.Or(q.Cursor, "0"))
	if err != nil || start < 0 || start > len(all) {
		return refusal.New(refusal.ArgumentInvalid, "cursor",
			fmt.Sprintf("The argument cursor %q is no position in these catalogs' %s: pass the next a page answered", q.Cursor, words.Count(len(all), "entry", "entries")))
	}
	end := min(start+q.Limit, len(all))
	page.Blocks = all[start:end]
	for i := range page.Blocks {
		k.o.Catalogs.Judge(ctx, &page.Blocks[i])
	}
	if end < len(all) {
		page.Next = strconv.Itoa(end)
	}
	return nil
}

// importedCatalogs are listed, the trust list's catalogs, then those the
// installation imported as catalog blocks under a name the list does not
// hold, at most MaxCatalogs; why is the limitation when the imported ones
// could not be read or were cut, so their entries are unknown. With no
// registry named only the trust list's are read.
func (k *Kernel) importedCatalogs(ctx context.Context, q ListQuery, listed []Catalog) (out []Catalog, why string) {
	out = slices.Clone(listed)
	if k.o.Registry == nil {
		return out, ""
	}
	page, err := k.listRegistry(ctx, ListQuery{Kind: KindCatalog, Registry: q.Registry, Visible: q.Visible, Limit: MaxCatalogs})
	if r, ok := refusal.As(err); ok && r.Code == refusal.NoRegistry {
		// ponytail: catalogs are imported under the installation's registry; with none named only the trust list's are read
		return out, ""
	}
	if err != nil {
		return out, "the imported catalogs could not be read, so their entries are unknown: " + err.Error()
	}
	for _, b := range page.Blocks {
		c, err := ParseCatalog(b.Values())
		if err != nil || slices.ContainsFunc(out, func(x Catalog) bool { return x.Name == c.Name }) {
			continue
		}
		if len(out) == MaxCatalogs {
			return out, fmt.Sprintf("more than %s listed and imported, so %s and the rest were not read", words.Count(MaxCatalogs, "catalog", "catalogs", "is", "are"), c.Name)
		}
		out = append(out, c)
	}
	return out, page.Partial
}

// ParseCatalog reads a catalog block's values: the trust list's entry it
// adds, refused as the trust list refuses one nobody could judge by.
func ParseCatalog(v map[string]any) (Catalog, error) {
	raw, _ := json.Marshal(v) // decoded values always marshal
	var c Catalog
	if err := json.Unmarshal(raw, &c); err != nil {
		return Catalog{}, err
	}
	return c, c.validate()
}

// TrustUnread is why a read found no trust list, and TrustUnreadNext how
// to give it one (cold test r12 M16): every surface that needs the list
// says both.
const (
	TrustUnread     = "the trust list could not be read: no --trust-file was passed and no cluster that serves it was reached"
	TrustUnreadNext = "pass --trust-file <file> (the chart's blocks values) to a pacto block command, or --detected k8s:<namespace>/<name> (the installation's detection) to pacto mcp, or run where the current kubeconfig context reaches the installation"
)

// catalogsUnread is why no catalog of f can be read, "" when they can: an
// unread trust list, more catalogs than MaxCatalogs or no reader.
func (k *Kernel) catalogsUnread(f Facts) string {
	switch {
	case !f.Read || f.Trust == nil:
		return TrustUnread + ", so which catalogs this installation reads is unknown"
	case len(f.Trust.Catalogs) > MaxCatalogs:
		return fmt.Sprintf("blocks.catalogs lists %s, more than %d, so none was read", words.Count(len(f.Trust.Catalogs), "catalog", "catalogs"), MaxCatalogs)
	case k.o.Catalogs == nil:
		return "no catalog reader is configured, so no catalog was read"
	}
	return ""
}

// catalogEntries are c's entries of q's kind, or why none are listed and
// whether that is because the caller's view hides c: else c cannot be
// read, does not verify or lists more than MaxCatalogEntries.
func (k *Kernel) catalogEntries(ctx context.Context, q ListQuery, c Catalog) ([]Block, string, bool) {
	at := "catalog " + c.Name + ": "
	if repo := contract.OCIRepository(c.Ref); !q.Sees(repo) {
		return nil, at + "outside your view, so its entries are not listed", true
	}
	entries, err := k.o.Catalogs.Entries(ctx, c)
	if err == nil && len(entries) > MaxCatalogEntries {
		err = fmt.Errorf("it lists %s, more than %d", words.Count(len(entries), "entry", "entries"), MaxCatalogEntries)
	}
	if re, ok := refusal.As(err); ok {
		return nil, at + string(re.Code) + ": " + re.Message, false
	}
	if err != nil {
		return nil, at + err.Error(), false
	}
	var out []Block
	for _, e := range entries {
		if q.Kind == "" || e.Kind == q.Kind {
			out = append(out, e)
		}
	}
	return out, "", false
}

// RefOf is the block arg names: <kind>/<name> is looked up in the
// organization index of registry (the configured one when empty), any
// other arg is a reference as written. pacto block get and pacto_block_get
// address a block the same way (cold test r2 M15).
func (k *Kernel) RefOf(ctx context.Context, registry, arg string) (Ref, error) {
	kind, name, ok := strings.Cut(arg, "/")
	if !ok || !slices.ContainsFunc(Kinds(), func(s KindSpec) bool { return string(s.Kind) == kind }) {
		r := ParseRef(arg)
		if !ok && r.Digest == "" && KindSchemaRef(r) == nil && registry != "" && k.o.Registry != nil {
			return Ref{}, k.bareName(ctx, registry, r)
		}
		return r, nil
	}
	if Kind(kind) == KindProducer && registry != "" && k.o.Registry != nil {
		// A producer lives at a known repository and no index lists it, so
		// producer/<name> reads that repository's newest version (unified
		// audit W24, level 5), as the offering's producers.yaml names it.
		repo := producer.Repository(contract.TrimOCIScheme(registry), name)
		if d, err := k.o.Registry.Head(ctx, repo); err == nil && d != "" {
			return Ref{Repo: repo, Digest: d}, nil
		}
	}
	return k.indexedRef(ctx, registry, kind, name, arg)
}

// indexedRef looks <kind>/<name> up in the organization index of registry,
// page by page, and refuses NotFound with the listing as the next step when
// no page names it.
func (k *Kernel) indexedRef(ctx context.Context, registry, kind, name, arg string) (Ref, error) {
	q := ListQuery{Kind: Kind(kind), Registry: registry}
	for {
		page, err := k.List(ctx, q)
		if err != nil {
			return Ref{}, err
		}
		for _, b := range page.Blocks {
			if b.Name == name || namesLadder(b, name) {
				return b.Ref, nil
			}
		}
		if page.Next == "" {
			msg := "no " + kind + " named " + name + " is in the organization index of " + cmp.Or(registry, "the configured registry")
			if page.Partial != "" {
				msg += " (read in part: " + page.Partial + ")"
			}
			// The next step lists what this kind holds there, never the
			// delivery status a cluster answers (unified audit V20).
			reg := cmp.Or(registry, refusal.RegistryPlaceholder)
			return Ref{}, refusal.New(refusal.NotFound, arg, msg+": list the "+kind+" blocks it holds").
				WithCLI("pacto block list --kind " + kind + " --registry " + reg).WithMCP(`pacto_block_list {"kind":"` + kind + `"}`)
		}
		q.Cursor = page.Next
	}
}

// bareName is the refusal of r, a bare name with no kind and no digest,
// read under registry (unified audit R13-34, RC18): its next step names the
// block by kind, kind/<name> (an offering first), for each block of that
// name the organization index lists, with the registry filled on the CLI
// and over MCP alike; a name the index does not list keeps the listing.
func (k *Kernel) bareName(ctx context.Context, registry string, r Ref) *refusal.Refusal {
	var refs []string
	q := ListQuery{Registry: registry, Q: r.Repo, Limit: MaxListPage}
	for {
		page, err := k.List(ctx, q)
		if err != nil {
			break
		}
		for _, b := range page.Blocks {
			if ref := string(b.Kind) + "/" + b.Name; b.Name == r.Repo && !slices.Contains(refs, ref) {
				refs = append(refs, ref)
			}
		}
		if q.Cursor = page.Next; page.Next == "" {
			break
		}
	}
	slices.SortStableFunc(refs, func(a, b string) int { // an offering first: what a team means by a bare name
		return cmp.Compare(boolInt(!strings.HasPrefix(a, string(KindOffering)+"/")), boolInt(!strings.HasPrefix(b, string(KindOffering)+"/")))
	})
	reg := contract.TrimOCIScheme(registry)
	if len(refs) == 0 {
		cli, mcp := UnpinnedNext(r)
		return refusal.New(refusal.BlockRefNotPinned, r.String(), "The reference "+r.String()+" names no digest, so what it resolves to may change").
			WithCLI(cli).WithMCP(mcp).AtRegistry(reg)
	}
	return refusal.New(refusal.BlockRefNotPinned, r.String(), "The reference "+r.String()+" names no kind and no digest, so which block it means is unknown: name it "+strings.Join(refs, " or ")+
		", which reads the newest of it").WithClosest(refs[0]).
		Corrects("pacto block get "+refs[0]+" --registry "+refusal.ShellQuote(reg), "pacto_block_get "+encodeMCPArgs(map[string]string{"ref": refs[0], "registry": reg}))
}

// encodeMCPArgs is an MCP call's arguments as one JSON object, its keys
// sorted, so no value breaks out of its JSON string.
func encodeMCPArgs(args map[string]string) string {
	var b strings.Builder
	e := json.NewEncoder(&b)
	e.SetEscapeHTML(false) // a placeholder reads <host/path>, never \u003chost/path\u003e
	_ = e.Encode(args)     // a map of strings always encodes
	return strings.TrimSuffix(b.String(), "\n")
}

// boolInt is 1 for true, 0 for false.
func boolInt(b bool) int {
	if b {
		return 1
	}
	return 0
}

// namesLadder is whether b is the platform map and name one of its
// ladders: the map is one document, so ladder/default reads the map that
// holds ladder default (unified audit W23), as pacto block plan
// ladder/default plans it.
func namesLadder(b Block, name string) bool {
	if b.Kind != KindLadder {
		return false
	}
	m, err := ParsePlatformMap(b.Values())
	return err == nil && slices.ContainsFunc(m.Ladders, func(l MapLadder) bool { return l.Name == name })
}
