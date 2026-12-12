package fleet

import (
	"cmp"
	"slices"
	"strings"

	"github.com/trianalab/pacto/v5/pkg/semver"
)

// PreRelease is one pre-release revision of a service: a contract version
// with a pre-release part, such as 0.3.1-pr.482, which no Stage's registry
// watch offers as a candidate.
type PreRelease struct {
	Version  string      `json:"version"`
	Revision RevisionKey `json:"revision"`
	Ref      string      `json:"ref,omitempty" doc:"The reference the revision was read under, with its tag"`
}

// MaxPreReleases bounds the pre-releases one service names.
const MaxPreReleases = 5

// preReleasePart is v's pre-release part, "" for a release or a version
// that is no semver.
func preReleasePart(v string) string {
	p, err := semver.Parse(v, semver.Lenient)
	if err != nil {
		return ""
	}
	return p.Prerelease()
}

// squash is s in lower case without the separators . - _, so pr-482 and
// pr.482 read the same.
func squash(s string) string {
	return strings.NewReplacer(".", "", "-", "", "_", "").Replace(strings.ToLower(s))
}

// preReleases are the pre-release revisions of revs whose pre-release part
// holds text (squashed; every one for empty text), newest first, at most
// MaxPreReleases.
func preReleases(revs []*ContractRevision, text string) []PreRelease {
	var out []PreRelease
	for _, r := range revs {
		if pre := preReleasePart(r.Version); pre != "" && strings.Contains(squash(pre), squash(text)) {
			out = append(out, PreRelease{Version: r.Version, Revision: r.Key, Ref: cmp.Or(r.RequestedRef, r.ResolvedRef)})
		}
	}
	slices.SortFunc(out, func(a, b PreRelease) int {
		return cmp.Or(semver.Compare(b.Version, a.Version), cmp.Compare(a.Revision, b.Revision))
	})
	return out[:min(len(out), MaxPreReleases)]
}

// PreReleases are the pre-release revisions of the service named service in
// domain (any domain when empty) the snapshot holds, newest first, at most
// MaxPreReleases.
func (q *Query) PreReleases(service, domain string) []PreRelease {
	var revs []*ContractRevision
	for _, r := range q.snap.Revisions {
		if r.Service == service && (domain == "" || r.Domain == domain) {
			revs = append(revs, r)
		}
	}
	return preReleases(revs, "")
}
