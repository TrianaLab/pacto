package app

import (
	"bytes"
	"cmp"
	"context"
	"io/fs"
	"maps"
	"slices"
	"strings"

	"github.com/Masterminds/semver/v3"

	"github.com/trianalab/pacto/v4/internal/ci"
	"github.com/trianalab/pacto/v4/pkg/block"
	"github.com/trianalab/pacto/v4/pkg/contract"
	"github.com/trianalab/pacto/v4/pkg/diff"
	"github.com/trianalab/pacto/v4/pkg/fleet"
	"github.com/trianalab/pacto/v4/pkg/refusal"
)

// maxUpgradeSample bounds the services behind a golden path whose upgrade
// a plan merges: each costs two registry pulls.
const maxUpgradeSample = 20

// ciGoldenPaths adds a GoldenPathChange for every changed folder whose
// contract declares service.template: the revisions it moves between, the
// template variable changes and sensitive template files since the base
// revision, the services created from each of its revisions in snap with
// the upgrade sampled over those behind (both unknown when no impact ran)
// and the files a new service gets.
func (s *Service) ciGoldenPaths(ctx context.Context, p *ci.Plan, folders []*ciFolder, snap *fleet.FleetSnapshot) {
	for _, f := range folders {
		if f.row.Changed != "yes" || f.b == nil || f.b.Contract.Service.Template == nil {
			continue
		}
		c := f.b.Contract
		g := ci.GoldenPathChange{Name: c.Service.Name, To: c.Service.Version}
		var baseFS fs.FS
		if f.base != nil {
			g.From, baseFS = f.base.Contract.Service.Version, f.base.FS
			g.Variables = variableChanges(ctx, f.base, f.b)
		}
		g.Sensitive = sensitiveFiles(baseFS, f.b.FS)
		if snap == nil {
			g.Unchecked = append(g.Unchecked, ci.UncheckedUsage, ci.UncheckedUpgrade)
		} else {
			path := fleet.NewServiceKeyDomain(contract.OCIDomain(f.row.Repository), c.Service.Name)
			g.Usage = goldenPathUsage(snap, path)
			s.sampleUpgrade(ctx, &g, snap, path, f.b.FS)
		}
		g.NewServiceFiles = newServiceFiles(f.b.FS)
		p.GoldenPaths = append(p.GoldenPaths, g)
	}
}

// variablesPrefix is the diff path of a template variable.
const variablesPrefix = "service.template.variables."

// variableChanges is the template variables schema diff from base to b,
// grouped as the row's changes are; nil when no variable changed.
func variableChanges(ctx context.Context, base, b *contract.Bundle) *ci.Changes {
	groups := map[diff.Classification][]diff.Change{}
	for _, ch := range diff.Compare(ctx, base.Contract, b.Contract, base.FS, b.FS).Changes {
		if strings.HasPrefix(ch.Path, variablesPrefix) {
			groups[ch.Classification] = append(groups[ch.Classification], ch)
		}
	}
	if len(groups) == 0 {
		return nil
	}
	out := &ci.Changes{}
	out.Breaking, out.BreakingTotal = changeGroup(groups[diff.Breaking])
	out.Compatible, out.CompatibleTotal = changeGroup(groups[diff.NonBreaking])
	out.Unknown, out.UnknownTotal = changeGroup(groups[diff.PotentialBreaking])
	return out
}

// sensitiveFiles is one TemplateFileSensitive refusal per file a created
// service gets that the revision adds, changes or removes since base (nil
// for a first revision, where every file is new) and that only a person
// approves, bounded to ci.MaxRefusals.
func sensitiveFiles(base, next fs.FS) []refusal.Refusal {
	old, cur := map[string][]byte{}, map[string][]byte{}
	if base != nil {
		old = copiedFiles(base)
	}
	if next != nil {
		cur = copiedFiles(next)
	}
	names := slices.Sorted(maps.Keys(cur))
	for n := range old {
		if _, ok := cur[n]; !ok {
			names = append(names, n)
		}
	}
	slices.Sort(names)
	var out []refusal.Refusal
	for _, n := range names {
		o, had := old[n]
		c, has := cur[n]
		if had == has && bytes.Equal(o, c) || !block.SensitiveTemplateFile(n, c) && !block.SensitiveTemplateFile(n, o) {
			continue
		}
		if len(out) < ci.MaxRefusals {
			r := refusal.New(refusal.TemplateFileSensitive, n, "this revision changes a sensitive file (CI, code owners, a Dockerfile or a secret reference): a person reviews it, and an upgrade leaves it to each team")
			r.Subject = n
			out = append(out, *r)
		}
	}
	return out
}

// sampleUpgrade three-way merges the golden path's change (each service's
// recorded revision → theirs) over the published bundle of at most
// maxUpgradeSample services behind path, by name: the files each merges
// cleanly or leaves as a conflict. A service whose bundles cannot be read is
// not sampled; with none sampled the upgrade stays unknown. ponytail: the
// contract merge (pacto.yaml) is not sampled, only the files.
func (s *Service) sampleUpgrade(ctx context.Context, g *ci.GoldenPathChange, snap *fleet.FleetSnapshot, path fleet.ServiceKey, theirs fs.FS) {
	behind := servicesBehind(snap, path, g.To)
	g.Total = len(behind)
	files := map[string]*ci.UpgradeFile{}
	for _, svc := range behind[:min(len(behind), maxUpgradeSample)] {
		notes, changed, ok := s.upgradeOne(ctx, snap, svc, theirs)
		if !ok {
			continue
		}
		g.Sampled++
		if len(notes) > 0 {
			g.Conflicted++
		}
		for _, n := range changed {
			uf := files[n]
			if uf == nil {
				uf = &ci.UpgradeFile{Path: n}
				files[n] = uf
			}
			if notes[n] {
				uf.Conflict++
				if len(uf.ConflictNames) < ci.MaxConsumers {
					uf.ConflictNames = append(uf.ConflictNames, svc.Name)
				}
			} else {
				uf.Clean++
			}
		}
	}
	for _, n := range slices.Sorted(maps.Keys(files)) {
		g.Files = append(g.Files, *files[n])
	}
	if g.Total > 0 && g.Sampled == 0 {
		g.Unchecked = append(g.Unchecked, ci.UncheckedUpgrade)
	}
}

// servicesBehind are the services in snap created from a revision of path
// other than version, sorted by name.
func servicesBehind(snap *fleet.FleetSnapshot, path fleet.ServiceKey, version string) []*fleet.ServiceRecord {
	var out []*fleet.ServiceRecord
	for _, svc := range snap.Services {
		if o := svc.Origin; o != nil && o.GoldenPath == path {
			if r := snap.Revisions[o.Revision]; r != nil && r.Version != version {
				out = append(out, svc)
			}
		}
	}
	slices.SortFunc(out, func(a, b *fleet.ServiceRecord) int { return cmp.Compare(a.Name, b.Name) })
	return out
}

// upgradeOne merges theirs over svc: the conflicts by file, the files the
// revision changes for it and false when a bundle cannot be read.
func (s *Service) upgradeOne(ctx context.Context, snap *fleet.FleetSnapshot, svc *fleet.ServiceRecord, theirs fs.FS) (map[string]bool, []string, bool) {
	b, t, ours, ok := s.upgradeSides(ctx, snap, svc, theirs)
	if !ok {
		return nil, nil, false
	}
	_, notes := block.UpgradeFiles(b, t, ours)
	conflicts := map[string]bool{}
	for _, n := range notes {
		conflicts[n.Path] = true
	}
	return conflicts, changedFiles(b, t), true
}

// upgradeSides are the three sides of svc's upgrade: the skeleton files of
// the revision it records and of theirs, and its own published files;
// false when a bundle cannot be read or no longer offers its skeleton.
func (s *Service) upgradeSides(ctx context.Context, snap *fleet.FleetSnapshot, svc *fleet.ServiceRecord, theirs fs.FS) (b, t, ours map[string][]byte, ok bool) {
	own, from := newestRevision(snap, svc), snap.Revisions[svc.Origin.Revision]
	if own == nil || own.ResolvedRef == "" || from.ResolvedRef == "" || s.BundleStore == nil {
		return nil, nil, nil, false
	}
	var skeleton string
	if c := own.Contract; c != nil && c.Service.Origin != nil {
		skeleton = c.Service.Origin.Skeleton
	}
	mine, err := s.BundleStore.Pull(ctx, contract.TrimOCIScheme(own.ResolvedRef))
	if err != nil {
		return nil, nil, nil, false
	}
	base, err := s.BundleStore.Pull(ctx, contract.TrimOCIScheme(from.ResolvedRef))
	if err != nil {
		return nil, nil, nil, false
	}
	b, errB := skeletonFiles(base.FS, skeleton)
	t, errT := skeletonFiles(theirs, skeleton)
	return b, t, copiedFiles(mine.FS), errB == nil && errT == nil
}

// changedFiles are the files theirs adds, changes or removes against b.
func changedFiles(b, t map[string][]byte) []string {
	var out []string
	for n, data := range t {
		if old, ok := b[n]; !ok || !bytes.Equal(old, data) {
			out = append(out, n)
		}
	}
	for n := range b {
		if _, ok := t[n]; !ok {
			out = append(out, n)
		}
	}
	return out
}

// newestRevision is svc's revision with the highest version in snap, nil
// when it has none.
func newestRevision(snap *fleet.FleetSnapshot, svc *fleet.ServiceRecord) *fleet.ContractRevision {
	var out *fleet.ContractRevision
	for _, k := range svc.Revisions {
		if r := snap.Revisions[k]; r != nil && (out == nil || compareVersions(r.Version, out.Version) > 0) {
			out = r
		}
	}
	return out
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
