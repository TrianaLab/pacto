package app

import (
	"bytes"
	"cmp"
	"context"
	"os"
	"path"
	"path/filepath"
	"strings"

	"github.com/trianalab/pacto/v4/pkg/adapterkit"
	"github.com/trianalab/pacto/v4/pkg/block"
	"github.com/trianalab/pacto/v4/pkg/contract"
	"github.com/trianalab/pacto/v4/pkg/diff"
	"github.com/trianalab/pacto/v4/pkg/fleet"
	"github.com/trianalab/pacto/v4/pkg/refusal"
)

// ContractEditor edits, in place, the bundle folder dir of a published
// service revision with pacto_edit's arguments set (block.ServiceEditPaths,
// each its typed JSON value), checked as pacto_edit checks an edit, and
// answers the edit's own result: its changes, warnings and impact, read
// from snap when one is set. The command layer sets it (internal/mcp holds
// the engine).
type ContractEditor func(ctx context.Context, dir string, set map[string]any, snap *fleet.FleetSnapshot) (any, error)

// editsRevision says c edits a published service revision: it sets
// fields, accepts nothing and has no start or a revision start that pins
// the one edited.
func editsRevision(c block.Change) bool {
	return c.Edit != nil && len(c.Edit.Set) > 0 && !accepts(c) && (c.Start == nil || c.Start.Revision != nil)
}

// revisionDraft is a planned edit of a published revision: its repository,
// the version it publishes, every file of the edited bundle and the edit's
// own result.
type revisionDraft struct {
	repo, version string
	files         map[string][]byte
	diff          diff.Result
	detail        any
}

// planRevisionEdit plans c, an edit of a published service revision, with
// pacto_edit's engine: the edited bundle, graded against the revision it
// edits, at the version the grade needs. Nothing is written.
func planRevisionEdit(ctx context.Context, s *Service, c block.Change) (block.Plan, error) {
	d, err := s.revisionDraft(ctx, c)
	if err != nil {
		return block.Plan{}, err
	}
	return block.Plan{Name: path.Base(d.repo), Declarations: d.files[DefaultContractPath], Files: d.files, Diff: d.diff,
		Detail: d.detail, IntentDigest: filesDigest(d.files)}, nil
}

// publishRevisionEdit publishes the edited revision p planned, signed by
// the caller, while its files still have p's intent digest; a version the
// repository already holds is VersionConflict.
func publishRevisionEdit(ctx context.Context, s *Service, p block.Plan, a block.Approval) (block.Ref, error) {
	d, err := s.revisionDraft(ctx, p.Change)
	if err != nil {
		return block.Ref{}, err
	}
	if filesDigest(d.files) != p.IntentDigest {
		return block.Ref{}, refusal.New(refusal.PlanStale, "plan", "the edited revision changed since it was reviewed: plan again")
	}
	caller := BlockCallerOf(ctx)
	sc, err := s.declareSigner(ctx, caller.Declare.Signing, a.Agent)
	if err != nil {
		return block.Ref{}, err
	}
	if sc.Source == signerNone {
		return block.Ref{}, refusal.New(refusal.BlockSignatureUnverified, "--sign-key", "nothing was published: an edited revision is signed by you, and "+sc.Why).
			WithCLI(signCatalogCLI)
	}
	reg := s.store(caller.Declare)
	switch head, err := reg.Head(ctx, d.repo+":"+d.version); {
	case err != nil:
		return block.Ref{}, refusal.New(refusal.RegistryUnreadable, d.repo, "reading "+d.repo+":"+d.version+": "+err.Error())
	case head != nil:
		return block.Ref{}, refusal.New(refusal.VersionConflict, "edit.version", d.repo+" already holds version "+d.version+": set the next version")
	}
	digest, err := pushSignedBundle(ctx, reg, d.repo, d.version, d.files, sc.Signer, nil)
	if err != nil {
		return block.Ref{}, err
	}
	return block.Ref{Repo: d.repo, Version: d.version, Digest: digest}, nil
}

// revisionDraft reads the revision c edits (the one its revision start
// pins, else the newest published version), edits it with the caller's
// contract editor in a folder of its own and raises its version to what
// the grade needs over the newest published version, or checks the version
// the edit sets.
func (s *Service) revisionDraft(ctx context.Context, c block.Change) (revisionDraft, error) {
	caller := BlockCallerOf(ctx)
	if caller.EditContract == nil {
		return revisionDraft{}, refusal.New(refusal.ArgumentInvalid, "edit", "this surface edits no published revision: edit the service's folder with pacto_edit")
	}
	d := revisionDraft{repo: subjectRepo(c, caller.Declare.Registry)}
	if d.repo == "" {
		return d, refusal.New(refusal.NoRegistry, "--registry", "an edited revision is published to your registry: pass --registry <host/path>")
	}
	reg := s.store(caller.Declare)
	newest, _, b, err := newestPublished(ctx, reg, d.repo, AcceptOptions{})
	if err != nil {
		return d, revisionUnread(d.repo, err)
	}
	if c.Start != nil {
		if b, err = reg.Pull(ctx, d.repo+"@"+c.Start.Revision.Digest); err != nil {
			return d, refusal.New(refusal.NotFound, "start.revision", "reading "+d.repo+"@"+c.Start.Revision.Digest+": "+err.Error())
		}
	}
	old := adapterkit.FilesOf(b.FS)
	if d.files, d.detail, err = editInFolder(ctx, caller, path.Base(d.repo), old, c.Edit.Set); err != nil {
		return d, err
	}
	nc, err := contract.Parse(bytes.NewReader(d.files[DefaultContractPath]))
	if err != nil {
		return d, refusal.New(refusal.ContractInvalid, DefaultContractPath, err.Error())
	}
	d.diff = *diff.Compare(ctx, b.Contract, nc, b.FS, mapFS(d.files))
	return d, d.raise(newest, c.Edit.Set["version"])
}

// raise sets d's version: the one the edit sets, checked against the bump
// d's grade needs over newest, else the smallest version that bump allows.
func (d *revisionDraft) raise(newest string, set any) error {
	need := diff.RequiredBump(d.diff.Classification, newest)
	if v, ok := set.(string); ok {
		if err := diff.CheckBump(newest, v, need); err != nil {
			return refusal.New(refusal.VersionBumpRequired, "edit.version", err.Error())
		}
		d.version = v
		return nil
	}
	d.version, _ = diff.Floor(newest, need) // newest passed semver.Filter, so it parses
	// The edited contract parsed, so its service is a mapping setYAML sets.
	d.files[DefaultContractPath], _ = setYAML(d.files[DefaultContractPath], []string{"service", "version"}, d.version)
	return nil
}

// revisionUnread is why the newest published revision of repo was not
// read: none published, or the registry unread.
func revisionUnread(repo string, err error) error {
	if r, ok := refusal.As(err); ok && r.Code == refusal.NotPublished {
		return refusal.New(refusal.NotPublished, "name", repo+" holds no published version to edit: a new service is published from its folder")
	}
	return refusal.New(refusal.RegistryUnreadable, repo, err.Error())
}

// subjectRepo is the repository of the service c names: an oci://
// reference's own, else the name under c's registry (or registry); "" with
// neither.
func subjectRepo(c block.Change, registry string) string {
	if name, ok := strings.CutPrefix(c.Name, contract.OCIScheme); ok {
		return block.ParseRef(name).Repo
	}
	registry = contract.TrimOCIScheme(cmp.Or(c.Registry, registry))
	if registry == "" || c.Name == "" {
		return ""
	}
	return path.Join(registry, c.Name)
}

// editInFolder writes files into a folder of their own named name, edits
// them there with the caller's contract editor and reads every file back.
// The folder is removed after.
func editInFolder(ctx context.Context, caller BlockCaller, name string, files map[string][]byte, set map[string]any) (map[string][]byte, any, error) {
	root, err := os.MkdirTemp("", "pacto-revision-*")
	if err != nil {
		return nil, nil, err
	}
	defer os.RemoveAll(root) //nolint:errcheck // best-effort cleanup of a temporary directory
	dir := filepath.Join(root, name)
	for rel, data := range files {
		p := filepath.Join(dir, filepath.FromSlash(rel))
		if err = os.MkdirAll(filepath.Dir(p), 0o755); err == nil {
			err = os.WriteFile(p, data, 0o600)
		}
		if err != nil {
			return nil, nil, err
		}
	}
	detail, err := caller.EditContract(ctx, dir, set, caller.Declare.Fleet)
	if err != nil {
		if _, ok := refusal.As(err); !ok {
			err = refusal.New(refusal.ContractInvalid, "edit", err.Error())
		}
		return nil, nil, err
	}
	return adapterkit.FilesOf(os.DirFS(dir)), detail, nil
}
