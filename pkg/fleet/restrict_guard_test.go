package fleet

import (
	"os"
	"reflect"
	"regexp"
	"slices"
	"strings"
	"testing"
)

// restrictDisposition says, for every FleetSnapshot field, what Restrict does
// with it. "restricted" fields are rewritten by Restrict or a helper it calls
// and must be named in one of restrictFiles; "carried" fields are copied as
// they are, with the reason that is safe. A new field fails
// TestRestrictCoversEveryField until it is classified here, so nothing new
// reaches a restricted viewer by default (452-R1, go-pkg-14).
var restrictDisposition = map[string]string{
	"SchemaVersion":             "carried: the format version, names nothing",
	"SnapshotID":                "restricted",
	"GeneratedAt":               "carried: when the snapshot was built, names nothing",
	"Services":                  "restricted",
	"Revisions":                 "restricted",
	"Targets":                   "restricted",
	"Relationships":             "restricted",
	"InferredRelationships":     "restricted",
	"Replacements":              "restricted",
	"Sources":                   "restricted",
	"Completeness":              "restricted",
	"Limitations":               "restricted",
	"Clusters":                  "restricted",
	"UnreadClusters":            "carried: a count that never names a cluster",
	"clusterKeyed":              "restricted",
	"inferredProviders":         "carried: Build stages and clears it before any Query exists",
	"offeringProviders":         "carried: Build stages and clears it before any Query exists",
	"supersededBy":              "restricted",
	"contributedHeads":          "restricted",
	"offeringObs":               "restricted",
	"providerConfigs":           "restricted",
	"providerConfigsHidden":     "restricted",
	"offeringResources":         "restricted",
	"hiddenOfferingResources":   "restricted",
	"offeringResourcesCapped":   "carried: whether a reader capped the managed resources it kept, names nothing",
	"stageTies":                 "restricted",
	"declarationSigners":        "carried: the signer policy Build verifies declarations with, never answered",
	"signersByRepo":             "carried: the signer policy read per repository offerings are judged with, never answered",
	"marks":                     "carried: the reader's accepted marks its judgements raise, never answered",
	"inferredLinkNotes":         "restricted",
	"hiddenLinkNotes":           "restricted",
	"hiddenReplacements":        "restricted",
	"hiddenHandovers":           "restricted",
	"secretReaders":             "carried: looked up only by a service key the view keeps (wired)",
	"secretRefsCapped":          "carried: a flag that names nothing",
	"UncontractedCallers":       "restricted",
	"Provisioning":              "restricted",
	"Usage":                     "restricted",
	"Spend":                     "restricted",
	"Installations":             "restricted",
	"Externals":                 "restricted",
	"ExternalCatalogs":          "carried: the catalogs this installation reads, configuration every reader shares",
	"Providers":                 "restricted",
	"InferredTemplates":         "carried: golden paths outside every registry, in no cluster or namespace",
	"templateSources":           "carried: the sources of the inferred templates, in no cluster or namespace",
	"templatesValid":            "carried: the inferred templates, in no cluster or namespace",
	"templatesSkipped":          "carried: counts of inferred templates skipped, in no cluster or namespace",
	"templateNotes":             "carried: limitations of the inferred templates, in no cluster or namespace",
	"templateEdges":             "restricted",
	"catalog":                   "carried: the external catalog, configuration every reader shares",
	"provisioningWindow":        "carried: a duration",
	"provisioningDropped":       "restricted",
	"adapterSilence":            "carried: a duration",
	"adapterSeen":               "carried: one time per adapter key, naming no service; a view prints only when the adapter of a report it shows last reported",
	"serviceFactAmbiguous":      "carried: read only to build Limitations, which Restrict filters by hidden names",
	"extensionRecords":          "restricted",
	"usageDropped":              "restricted",
	"evidenceDocs":              "carried: shared SBOM and VEX documents reached only through a revision the view keeps",
	"targetsHidden":             "restricted",
	"hiddenEnvironmentTargets":  "restricted",
	"hiddenEnvironmentServices": "restricted",
	"reportsPlaced":             "restricted",
	"knownClusters":             "restricted",
	"revisionsHidden":           "restricted",
	"hiddenServices":            "restricted",
	"hiddenConsumers":           "restricted",
	"hiddenDependents":          "restricted",
	"hiddenReferrers":           "restricted",
	"hiddenProviders":           "restricted",
	"hiddenExternals":           "restricted",
	"hiddenRepositoryServices":  "restricted",
	"hiddenRepositoryCount":     "restricted",
	"hiddenUnresolvedRefs":      "restricted",
	"hiddenProviderMatch":       "restricted",
	"reverseDeps":               "restricted",
	"forwardDeps":               "restricted",
	"forwardDepsByRevision":     "restricted",
	"observedReverse":           "restricted",
	"observedForward":           "restricted",
	"cautionPairs":              "carried: looked up only by a pair of service keys the view keeps",
	"inferredReverse":           "restricted",
	"inferredForward":           "restricted",
	"replacedNames":             "restricted",
	"observingSources":          "carried: source ids, which Restrict keeps as Sources does",
	"workloadOnlyPartial":       "restricted",
	"PlatformMap":               "carried: the installation's published platform map, configuration every reader shares, as the ladder document it is read from",
	"Brownfield":                "restricted",
}

// restrictFiles are the files Restrict and its helpers live in.
var restrictFiles = []string{"restrict.go", "replace.go", "externals_view.go", "managed_resources.go", "providers.go",
	"scope.go", "declaration.go", "external_inferred.go", "producers.go", "offering_resources.go"}

func TestRestrictCoversEveryField(t *testing.T) {
	var src strings.Builder
	for _, f := range restrictFiles {
		b, err := os.ReadFile(f)
		if err != nil {
			t.Fatal(err)
		}
		src.Write(b)
	}
	ty := reflect.TypeFor[FleetSnapshot]()
	var fields []string
	for i := range ty.NumField() {
		name := ty.Field(i).Name
		fields = append(fields, name)
		d, ok := restrictDisposition[name]
		switch {
		case !ok:
			t.Errorf("FleetSnapshot.%s has no restrictDisposition: say whether Restrict rewrites it or why it is safe to carry", name)
		case d == "restricted" && !regexp.MustCompile(`\.`+name+`\b`).MatchString(src.String()):
			t.Errorf("FleetSnapshot.%s is marked restricted but no Restrict helper names it", name)
		case d != "restricted" && !strings.HasPrefix(d, "carried: "):
			t.Errorf("FleetSnapshot.%s: disposition %q is neither restricted nor carried: <reason>", name, d)
		}
	}
	for name := range restrictDisposition {
		if !slices.Contains(fields, name) {
			t.Errorf("restrictDisposition names %s, which FleetSnapshot no longer has", name)
		}
	}
}
