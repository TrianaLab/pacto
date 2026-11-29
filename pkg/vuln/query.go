package vuln

import (
	"strings"

	"github.com/Masterminds/semver/v3"
)

// The kinds of query.
const (
	KindVulnerability = "vulnerability"
	KindPackage       = "package"
)

// Query is one affected question: a vulnerability id, or a package and a
// version range. A package named by a purl matches by purl, otherwise by
// name. Exact is set for a range written =<version>, so a version semver
// cannot read still matches exactly.
type Query struct {
	Kind  string
	ID    string
	Name  string
	PURL  string
	Range *semver.Constraints
	Exact string
}

// matchesPackage reports whether p is the queried package.
func (q Query) matchesPackage(p Package) bool {
	if q.PURL != "" {
		return strings.EqualFold(purlBase(p.PURL), q.PURL)
	}
	return p.Name == q.Name
}

// matchesVersion reports whether version is in the queried range, with an
// error when semver cannot read it and no exact match decides.
func (q Query) matchesVersion(version string) (bool, error) {
	if q.Exact != "" && version == q.Exact {
		return true, nil
	}
	v, err := semver.NewVersion(version)
	if err != nil {
		if q.Exact != "" {
			return false, nil
		}
		return false, err
	}
	return q.Range != nil && q.Range.Check(v), nil
}

// purlBase drops a package URL's version, qualifiers and subpath.
func purlBase(purl string) string {
	if i := strings.IndexAny(purl, "?#"); i >= 0 {
		purl = purl[:i]
	}
	slash := strings.LastIndex(purl, "/")
	if i := strings.LastIndex(purl, "@"); i > slash {
		purl = purl[:i]
	}
	return purl
}
