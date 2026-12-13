package fleet

import (
	"cmp"
	"strings"

	"github.com/trianalab/pacto/v5/pkg/contract"
	"github.com/trianalab/pacto/v5/pkg/envoffering"
	"github.com/trianalab/pacto/v5/pkg/refusal"
	"github.com/trianalab/pacto/v5/pkg/semver"
)

// DefaultPreviewOffering is the environment offering a preview is built
// from when it names none: the starter catalog's vcluster.
const DefaultPreviewOffering = "vcluster"

// PreviewOffering is the environment offering named name
// (DefaultPreviewOffering when empty) in q's view as an environment names it:
// its newest revision that produces a cluster, pinned by digest, and the
// versions of that revision's major. NotFound when the view holds none.
func (q *Query) PreviewOffering(name string) (contract.EnvironmentOffering, error) {
	name = cmp.Or(name, DefaultPreviewOffering)
	var newest *ContractRevision
	for _, r := range q.snap.Revisions {
		if r.Service == name && r.Digest != "" && envoffering.Produces(r.Contract) && (newest == nil || semver.Compare(r.Version, newest.Version) > 0) {
			newest = r
		}
	}
	if newest == nil {
		return contract.EnvironmentOffering{}, refusal.New(refusal.NotFound, "offering", "your view of the fleet holds no environment offering "+name+
			" that produces a cluster: import the starter catalog (pacto block starter) or name another offering")
	}
	repo, _, _ := contract.SplitOCIRef(contract.TrimOCIScheme(cmp.Or(newest.ResolvedRef, newest.RequestedRef)))
	major, _, _ := strings.Cut(newest.Version, ".")
	return contract.EnvironmentOffering{Ref: contract.OCIScheme + repo + "@" + newest.Digest, Compatibility: "^" + major + ".0.0"}, nil
}
