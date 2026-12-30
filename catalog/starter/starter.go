// Package starter is the starter catalog Pacto ships (catalog.yaml), as the
// dashboard's Build and pacto fleet facts read it.
package starter

import (
	"embed"
	"regexp"
)

//go:embed catalog.yaml
var source string

// FS is the starter catalog as it ships: catalog.yaml and every directory
// its entries name but the packages (crossplane), so the demo seeds its
// fleet from the catalog itself. A reader that only lists entries reads
// Entries; the linker keeps FS only in a binary that reads it.
//
//go:embed catalog.yaml interfaces adapters offerings golden-paths gates ladders
var FS embed.FS

// Entry is one entry of the starter catalog, with the directory under
// catalog/starter that holds it and, for an adapter, the interface it
// implements and its adapter key. Its kind is as written: this tree names
// no kind by an older name (TestNoReaderOfARetiredCatalogKind), and this
// package stays free of the registry client catalogpack brings.
type Entry struct{ Name, Kind, Path, Version, Interface, Adapter string }

var entryLine = regexp.MustCompile(`\{name: ([a-z0-9-]+), kind: ([a-z-]+), path: ([^,}]+), version: ([0-9.]+)(?:, interface: ([a-z0-9-]+), adapter: ([a-zA-Z0-9]+))?`)

// Entries is every entry, in the catalog's order.
func Entries() []Entry {
	var out []Entry
	for _, m := range entryLine.FindAllStringSubmatch(source, -1) {
		out = append(out, Entry{Name: m[1], Kind: m[2], Path: m[3], Version: m[4], Interface: m[5], Adapter: m[6]})
	}
	return out
}

// OfferingNames is the name of every offering entry, in the catalog's order:
// what an installation's own offering of the same name replaces.
func OfferingNames() []string {
	var out []string
	for _, e := range Entries() {
		if e.Kind == "offering" {
			out = append(out, e.Name)
		}
	}
	return out
}

// Group is one group of starter offerings, by what they are for.
type Group struct {
	Key, Label string
	Names      []string
}

// Groups are the starter offering groups; an offering no group names lands
// in Other, so a new one shows up before this list learns it.
var Groups = []Group{
	{"network", "Network", []string{"gateway", "http-route", "grpc-route", "certificate", "dns-record"}},
	{"data", "Data", []string{"postgresql", "cache", "bucket", "queue"}},
	{"security", "Security", []string{"oidc-auth", "secrets-store"}},
	{"runtime", "Runtime", []string{"vcluster", "agent-sandbox", "model"}},
	{"operations", "Operations", []string{"observability", "lgtm", "backup", "pacto"}},
}
