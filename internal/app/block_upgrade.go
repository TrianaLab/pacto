package app

import (
	"bytes"
	"cmp"
	"context"
	"errors"
	"fmt"
	"io/fs"
	"maps"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"

	"github.com/trianalab/pacto/v5/internal/pactify"
	"github.com/trianalab/pacto/v5/pkg/block"
	"github.com/trianalab/pacto/v5/pkg/contract"
	"github.com/trianalab/pacto/v5/pkg/delivery"
	"github.com/trianalab/pacto/v5/pkg/digest"
	"github.com/trianalab/pacto/v5/pkg/fleet"
	"github.com/trianalab/pacto/v5/pkg/refusal"
	"github.com/trianalab/pacto/v5/pkg/semver"
)

// pinnedFields are the contract fields a created service never takes from
// its golden path (pactify sets or drops them): an upgrade leaves them as
// the service holds them.
var pinnedFields = []string{"service.name", "service.version", "service.owner", "service.domain", "service.origin", "service.template",
	"service.summary", "service.lifecycle", "service.offering", "metadata.repo", "metadata.summary", "publish", "readiness"}

// originUpgrade is a planned upgrade of the service in Dir to the golden
// path revision To: the files it writes, its contract and the conflicts.
type originUpgrade struct {
	dir      string
	service  string
	to       string
	contract []byte
	files    map[string][]byte
	notes    []block.Note
}

// planUpgradeOrigin plans moving the service in the working tree dir to
// the golden path revision to (the newest version of the path its origin
// names when to names none): the path's change between the revision
// service.origin records and to, three-way merged over the service's files
// and contract, with service.origin moved to to. Nothing is written. A
// revision whose signature no template key verified is refused
// BlockSignatureUnverified, as a create from it is.
func (s *Service) planUpgradeOrigin(ctx context.Context, dir, name string, to block.Ref, trust *delivery.TrustConfig) (*originUpgrade, error) {
	abs, err := s.env().absPath(cmp.Or(dir, "."))
	if err != nil {
		return nil, err
	}
	raw, err := os.ReadFile(filepath.Join(abs, DefaultContractPath))
	if err != nil {
		return nil, refusal.New(refusal.ArgumentInvalid, "--dir", "reading the service's contract: "+err.Error())
	}
	c, err := contract.Parse(strings.NewReader(string(raw)))
	if err != nil {
		return nil, refusal.New(refusal.ContractInvalid, DefaultContractPath, err.Error())
	}
	o := c.Service.Origin
	switch {
	case o == nil:
		return nil, refusal.New(refusal.ArgumentInvalid, "service.origin", "The service "+c.Service.Name+" declares no service.origin: it was not created from a golden path")
	case name != "" && name != c.Service.Name:
		return nil, refusal.New(refusal.ArgumentInvalid, "name", "the folder holds "+c.Service.Name+", not "+name)
	case !strings.HasPrefix(o.Ref, contract.OCIScheme):
		return nil, refusal.New(refusal.ArgumentInvalid, "service.origin", localOrigin)
	}
	repo := contract.OCIRepository(o.Ref)
	to, err = s.upgradeTarget(ctx, repo, to)
	if err != nil {
		return nil, err
	}
	base, err := s.ociTemplate(ctx, o.Ref, nil)
	if err != nil {
		return nil, err
	}
	if base.Digest != o.Digest {
		return nil, refusal.New(refusal.OriginUpgradeConflict, o.Ref, "The repository "+o.Ref+" now holds "+base.Digest+", not the revision "+o.Digest+" service.origin records: the base of the merge is unknown, so nothing is merged")
	}
	theirs, err := s.ociTemplate(ctx, contract.OCIScheme+to.String(), trust)
	if err != nil {
		return nil, err
	}
	if theirs.Signature.Status != fleet.StepStatusDone {
		return nil, refusal.New(refusal.BlockSignatureUnverified, to.String(), fmt.Sprintf(heldPathText, to.String(), theirs.Signature.Detail)+"; "+whoSigns).WithCLI(templateKeyNext)
	}
	u := &originUpgrade{dir: abs, service: c.Service.Name, to: theirs.Ref}
	var trees [2]map[string][]byte // the base's files, then theirs
	for i, fsys := range []fs.FS{base.FS, theirs.FS} {
		if trees[i], err = s.skeletonFiles(ctx, fsys, o.Skeleton, trust, true); err != nil {
			return nil, err
		}
	}
	baseFiles, theirFiles := trees[0], trees[1]
	u.files, u.notes = block.UpgradeFiles(baseFiles, theirFiles, ourFiles(abs, baseFiles, theirFiles))
	var notes []block.Note
	u.contract, notes, err = upgradeContract(raw, base.FS, theirs.FS, contract.Origin{Ref: theirs.Ref, Digest: theirs.Digest, Skeleton: o.Skeleton})
	u.notes = append(u.notes, notes...)
	return u, err
}

// upgradeTarget is to pinned to a version of repo: the newest semver tag
// when to names none. An upgrade stays on its golden path.
func (s *Service) upgradeTarget(ctx context.Context, repo string, to block.Ref) (block.Ref, error) {
	to.Repo = cmp.Or(to.Repo, repo)
	switch {
	case to.Repo != repo:
		return to, refusal.New(refusal.ArgumentInvalid, "start", "an upgrade moves to a revision of the golden path the service came from, "+repo+", not "+to.Repo)
	case to.Version != "" || to.Digest != "":
		return to, nil
	}
	if err := s.requireBundleStore(); err != nil {
		return to, err
	}
	tags, err := s.BundleStore.ListTags(ctx, repo)
	if err != nil {
		return to, refusal.New(refusal.RegistryUnreadable, repo, "listing the versions of "+repo+": "+err.Error())
	}
	if to.Version = semver.Latest(tags); to.Version == "" {
		return to, refusal.New(refusal.RegistryUnreadable, repo, "The repository "+repo+" holds no version to upgrade to")
	}
	return to, nil
}

// copiedFiles is every file of fsys a created service gets, by path.
func copiedFiles(fsys fs.FS) map[string][]byte {
	out := map[string][]byte{}
	_ = fs.WalkDir(fsys, ".", func(name string, d fs.DirEntry, err error) error {
		if err == nil && !d.IsDir() && pactify.Copied(name) {
			out[name], _ = fs.ReadFile(fsys, name) // ponytail: a pulled bundle is read into memory whole
		}
		return nil
	})
	return out
}

// skeletonFiles is the files of the golden path revision fsys a created
// service gets with the skeleton id it started from: that skeleton's files
// at the root and no skeleton folder. A revision that no longer offers the
// skeleton is OriginUpgradeConflict: nothing of it is merged. An external
// skeleton is fetched first (fetchSkeleton, from a trusted publisher when
// verify is set).
func (s *Service) skeletonFiles(ctx context.Context, fsys fs.FS, id string, trust *delivery.TrustConfig, verify bool) (map[string][]byte, error) {
	files := copiedFiles(fsys)
	if id != "" {
		if err := s.fetchSkeleton(ctx, files, readFile(fsys), id, trust, verify); err != nil {
			return nil, err
		}
	}
	var offered []contract.TemplateSkeleton
	if c, err := contract.Parse(bytes.NewReader(readFile(fsys))); err == nil && c.Service.Template != nil {
		offered = c.Service.Template.Skeletons
	}
	if len(offered) == 0 && id == "" {
		return files, nil
	}
	var sk *contract.TemplateSkeleton
	if id != "" {
		i := slices.IndexFunc(offered, func(s contract.TemplateSkeleton) bool { return s.ID == id })
		if i < 0 {
			return nil, refusal.New(refusal.OriginUpgradeConflict, "service.origin.skeleton", "the golden path revision offers no skeleton "+id+", the one the service started from: nothing is merged")
		}
		sk = &offered[i]
	}
	out, err := block.ApplySkeleton(files, sk)
	if err != nil {
		return nil, refusal.New(refusal.OriginUpgradeConflict, "service.origin.skeleton", err.Error())
	}
	return out, nil
}

// ourFiles is the service's own file at every path either revision holds;
// a path that is no regular file reads as one the service wrote itself,
// so the upgrade never writes through a link.
func ourFiles(dir string, sides ...map[string][]byte) map[string][]byte {
	out := map[string][]byte{}
	for _, side := range sides {
		for name := range side {
			p := filepath.Join(dir, filepath.FromSlash(name))
			info, err := os.Lstat(p)
			switch {
			case err != nil:
			case !info.Mode().IsRegular():
				out[name] = []byte("\x00not a regular file\x00")
			default:
				out[name], _ = os.ReadFile(p) // ponytail: Lstat just read it
			}
		}
	}
	return out
}

// upgradeContract is the service's contract raw with the golden path's
// change from base to theirs merged in and service.origin moved to origin,
// and the fields left to a person. A contract that only moves its origin
// keeps the team's layout and comments.
func upgradeContract(raw []byte, base, theirs fs.FS, origin contract.Origin) ([]byte, []block.Note, error) {
	var b, o, t map[string]any
	for _, side := range []struct {
		data []byte
		into *map[string]any
	}{{raw, &o}, {readFile(base), &b}, {readFile(theirs), &t}} {
		_ = contract.DecodeYAML(side.data, side.into) // ponytail: each side parsed as a contract already
	}
	for _, f := range pinnedFields {
		pin(b, o, f)
		pin(t, o, f)
	}
	merged, notes := block.MergeContract(b, o, t)
	originValue := map[string]any{"ref": origin.Ref, "digest": origin.Digest}
	if origin.Skeleton != "" {
		originValue["skeleton"] = origin.Skeleton
	}
	if reflect.DeepEqual(merged, o) {
		files := map[string][]byte{DefaultContractPath: raw}
		err := block.SetField(files, DefaultContractPath+"#/service/origin", originValue)
		return files[DefaultContractPath], notes, err
	}
	merged["service"].(map[string]any)["origin"] = originValue
	text := pactify.MarshalContract(merged)
	if _, err := contract.Parse(strings.NewReader(text)); err != nil {
		return nil, nil, refusal.New(refusal.ContractInvalid, DefaultContractPath, "the merged contract is not valid: "+err.Error())
	}
	return []byte(text), notes, nil
}

// readFile is fsys's pacto.yaml.
func readFile(fsys fs.FS) []byte {
	data, _ := fs.ReadFile(fsys, DefaultContractPath) // ociTemplate read it already
	return data
}

// pin sets the dotted field of side to ours' value, or removes it when
// ours holds none.
func pin(side, ours map[string]any, dotted string) {
	keys := strings.Split(dotted, ".")
	sp, op := side, ours
	for _, k := range keys[:len(keys)-1] {
		sp, _ = sp[k].(map[string]any)
		op, _ = op[k].(map[string]any)
	}
	last := keys[len(keys)-1]
	if sp == nil {
		return
	}
	if v, ok := op[last]; ok {
		sp[last] = v
		return
	}
	delete(sp, last)
}

// plan is u as a block plan: its intent digest names the contract, every
// file and every conflict, so a working tree that moved plans another.
func (u *originUpgrade) plan() block.Plan {
	p := block.Plan{Name: u.service, Declarations: u.contract, Files: u.files, Notes: u.notes}
	if len(u.notes) > 0 {
		p.NeedsPerson = []refusal.Code{refusal.OriginUpgradeConflict}
	}
	var b strings.Builder
	b.WriteString("upgrade-origin\n" + u.to + "\n" + string(u.contract) + "\x00")
	for _, name := range slices.Sorted(maps.Keys(u.files)) {
		b.WriteString(name + "\x00" + string(u.files[name]) + "\x00")
	}
	for _, n := range u.notes {
		b.WriteString(n.Path + "\x00")
	}
	p.IntentDigest = digest.Of([]byte(b.String()))
	return p
}

// write writes the upgrade into the working tree: its files, then the
// contract. A path that is no regular file is refused, never followed.
func (u *originUpgrade) write() error {
	files := map[string][]byte{DefaultContractPath: u.contract}
	maps.Copy(files, u.files)
	for _, name := range append(slices.Sorted(maps.Keys(u.files)), DefaultContractPath) {
		p := filepath.Join(u.dir, filepath.FromSlash(name))
		if info, err := os.Lstat(p); err == nil && !info.Mode().IsRegular() {
			return refusal.New(refusal.OriginUpgradeConflict, name, "The path "+name+" is no regular file in the working tree: the upgrade never writes through it")
		}
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			return err
		}
		if err := os.WriteFile(p, files[name], 0o644); err != nil {
			return errors.Join(fmt.Errorf("writing %s", name), err)
		}
	}
	return nil
}
