// Package starter is the starter catalog Pacto ships (catalog.yaml), as the
// dashboard's Build and pacto fleet facts read it.
package starter

import (
	_ "embed"
	"regexp"
)

//go:embed catalog.yaml
var source string

// Entry is one entry of the starter catalog.
type Entry struct{ Name, Kind, Version string }

var entryLine = regexp.MustCompile(`\{name: ([a-z0-9-]+), kind: ([a-z-]+), path: [^,}]+, version: ([0-9.]+)`)

// Entries is every entry, in the catalog's order.
func Entries() []Entry {
	var out []Entry
	for _, m := range entryLine.FindAllStringSubmatch(source, -1) {
		out = append(out, Entry{Name: m[1], Kind: m[2], Version: m[3]})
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
