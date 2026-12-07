package vuln

import (
	"errors"
	"fmt"
	"strings"

	"github.com/trianalab/pacto/v4/pkg/semver"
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

// ParseQuery reads CVE-..., GHSA-... or any id holding no @ as a
// vulnerability query, and name@range or pkg:<type>/<ns>/<name>@range as a
// package query.
func ParseQuery(s string) (Query, error) {
	s = strings.TrimSpace(s)
	at := strings.LastIndex(s, "@")
	if at < 0 {
		if s == "" {
			return Query{}, errors.New("empty query: name a vulnerability id or package@range")
		}
		return Query{Kind: KindVulnerability, ID: s}, nil
	}
	name, rng := strings.TrimSpace(s[:at]), strings.TrimSpace(s[at+1:])
	if name == "" || rng == "" {
		return Query{}, fmt.Errorf("query %q: write package@range", s)
	}
	q := Query{Kind: KindPackage, Name: name}
	if strings.HasPrefix(name, "pkg:") {
		q.PURL, q.Name = purlBase(name), ""
	}
	if exact, ok := strings.CutPrefix(rng, "="); ok {
		q.Exact = strings.TrimSpace(exact)
	}
	c, err := semver.NewConstraint(rng)
	if err != nil && q.Exact == "" {
		return Query{}, fmt.Errorf("query %q: invalid range: %w", s, err)
	}
	q.Range = c
	return q, nil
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
	v, err := semver.Parse(version, semver.Lenient)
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
