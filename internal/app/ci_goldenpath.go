package app

import (
	"cmp"
	"io/fs"
	"slices"

	"github.com/Masterminds/semver/v3"

	"github.com/trianalab/pacto/v4/internal/ci"
	"github.com/trianalab/pacto/v4/pkg/contract"
	"github.com/trianalab/pacto/v4/pkg/fleet"
)

// goldenPathPending is what a golden-path change does not check yet: the
// upgrade sample, the template variables schema diff and the sensitive
// template file predicate are the upgrade-origin planner's, and this CLI has
// none, so the comment reads each as unknown, never as clean.
// ponytail: fill these from the upgrade-origin planner once it ships.
var goldenPathPending = []string{ci.UncheckedUpgrade, ci.UncheckedVariables, ci.UncheckedTemplateFiles}

// ciGoldenPaths adds a GoldenPathChange for every changed folder whose
// contract declares service.template: the revisions it moves between, the
// services created from each of its revisions in snap (nil when no impact
// ran, so usage is unknown) and the files a new service gets.
func ciGoldenPaths(p *ci.Plan, folders []*ciFolder, snap *fleet.FleetSnapshot) {
	for _, f := range folders {
		if f.row.Changed != "yes" || f.b == nil || f.b.Contract.Service.Template == nil {
			continue
		}
		c := f.b.Contract
		g := ci.GoldenPathChange{Name: c.Service.Name, To: c.Service.Version, Unchecked: slices.Clone(goldenPathPending)}
		if f.base != nil {
			g.From = f.base.Contract.Service.Version
		}
		if snap == nil {
			g.Unchecked = append(g.Unchecked, ci.UncheckedUsage)
		} else {
			g.Usage = goldenPathUsage(snap, fleet.NewServiceKeyDomain(contract.OCIDomain(f.row.Repository), c.Service.Name))
		}
		g.NewServiceFiles = newServiceFiles(f.b.FS)
		p.GoldenPaths = append(p.GoldenPaths, g)
	}
}

// goldenPathUsage is, per revision of the golden path path, the services in
// snap whose declared service.origin resolves to it, newest revision first,
// names sorted and bounded to ci.MaxConsumers.
func goldenPathUsage(snap *fleet.FleetSnapshot, path fleet.ServiceKey) []ci.Usage {
	byRev := map[string][]string{}
	for _, s := range snap.Services {
		if o := s.Origin; o != nil && o.GoldenPath == path {
			if r := snap.Revisions[o.Revision]; r != nil {
				byRev[r.Version] = append(byRev[r.Version], s.Name)
			}
		}
	}
	out := make([]ci.Usage, 0, len(byRev))
	for v, names := range byRev {
		slices.Sort(names)
		out = append(out, ci.Usage{Revision: v, Services: len(names), Names: names[:min(len(names), ci.MaxConsumers)]})
	}
	slices.SortFunc(out, func(a, b ci.Usage) int { return compareVersions(b.Revision, a.Revision) })
	return out
}

// compareVersions orders two versions by semver, falling back to text when
// either does not parse.
func compareVersions(a, b string) int {
	va, ea := semver.NewVersion(a)
	vb, eb := semver.NewVersion(b)
	if ea != nil || eb != nil {
		return cmp.Compare(a, b)
	}
	return va.Compare(vb)
}

// newServiceFiles is every file of fsys, the files a service created from the
// golden path gets; nil when the bundle carries no filesystem.
func newServiceFiles(fsys fs.FS) []ci.FileNote {
	if fsys == nil {
		return nil
	}
	var out []ci.FileNote
	_ = fs.WalkDir(fsys, ".", func(path string, d fs.DirEntry, err error) error {
		if err == nil && !d.IsDir() {
			out = append(out, ci.FileNote{Path: path})
		}
		return nil
	})
	return out
}
