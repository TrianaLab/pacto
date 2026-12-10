package app

import (
	"bytes"
	"context"
	"fmt"
	"io/fs"
	"os"
	"os/exec"
	"slices"
	"strings"

	"github.com/trianalab/pacto/v4/pkg/block"
	"github.com/trianalab/pacto/v4/pkg/contract"
	"github.com/trianalab/pacto/v4/pkg/delivery"
	"github.com/trianalab/pacto/v4/pkg/fleet"
	"github.com/trianalab/pacto/v4/pkg/oci"
	"github.com/trianalab/pacto/v4/pkg/refusal"
)

// trustedSkeletonNext is what clears an external skeleton no trusted
// publisher stands behind.
const trustedSkeletonNext = "add a role: template key to the trust config (--trust or PACTO_DELIVERY_TRUST) whose streams name the skeleton's repository"

// fetchSkeleton places the files of the external skeleton id picks among
// the skeletons of the golden path whose contract is raw (27o) in files under skeletons/<id>/, where
// block.ApplySkeleton reads them. A skeleton the bundle ships, or an id
// the path does not offer, is left to ApplySkeleton. With verify, the
// skeleton must come from a trusted publisher: an oci:// one signed by a
// template key of the trust config for its repository, a git one from a
// repository a template key's streams name explicitly (a git commit
// carries no signature Pacto reads, so the pinned commit and the named
// publisher are the trust). Anything short of that is
// BlockSignatureUnverified, a code only a person clears. Without verify
// (a read that writes nothing) the pin alone is checked.
func (s *Service) fetchSkeleton(ctx context.Context, files map[string][]byte, raw []byte, id string, trust *delivery.TrustConfig, verify bool) error {
	path, err := contract.Parse(bytes.NewReader(raw))
	if err != nil || path.Service.Template == nil {
		return nil //nolint:nilerr // ponytail: the caller reports a path it cannot read
	}
	sk, err := block.PickSkeleton(path.Service.Template.Skeletons, id)
	if err != nil || sk == nil {
		return nil //nolint:nilerr // ponytail: ApplySkeleton's caller reports the pick
	}
	kind, location, pin, ok := block.ExternalSkeleton(sk.Ref)
	if !ok {
		return nil
	}
	folder := block.SkeletonsDir + sk.ID + "/"
	for name := range files {
		if strings.HasPrefix(name, folder) {
			return fmt.Errorf("skeleton %s names %s and the golden path also ships %s: keep one", sk.ID, sk.Ref, strings.TrimSuffix(folder, "/"))
		}
	}
	var got fs.FS
	if kind == block.SkeletonOCI {
		got, err = s.ociSkeleton(ctx, location, pin, trust, verify)
	} else {
		got, err = gitSkeleton(ctx, location, pin, trust, verify)
	}
	if err != nil {
		return err
	}
	return fs.WalkDir(got, ".", func(name string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() || name == "pacto.yaml" {
			return err
		}
		files[folder+name], err = fs.ReadFile(got, name)
		return err
	})
}

// ociSkeleton pulls the skeleton bundle repo@digest, its signature first
// verified by a template key for repo when verify is set. The bundle's
// pacto.yaml is the skeleton's own and is left out by the caller.
func (s *Service) ociSkeleton(ctx context.Context, repo, digest string, trust *delivery.TrustConfig, verify bool) (fs.FS, error) {
	if err := s.requireBundleStore(); err != nil {
		return nil, err
	}
	if verify {
		step, err := s.verifyTemplate(ctx, repo, digest, trust)
		if err != nil {
			return nil, err
		}
		if step.Status != fleet.StepStatusDone {
			return nil, refusal.New(refusal.BlockSignatureUnverified, repo+"@"+digest, "the skeleton "+repo+"@"+digest+" is copied only from a trusted publisher: "+step.Detail).WithCLI(trustedSkeletonNext)
		}
	}
	b, err := s.pullTemplate(ctx, repo, digest, verify)
	if err != nil {
		return nil, fmt.Errorf("pulling the skeleton %s@%s: %w", repo, digest, err)
	}
	return b.FS, nil
}

// gitSkeleton reads the tree of commit in the https git repository url
// with the git binary: one shallow fetch of that commit into a scratch
// repository, its tree read back as a tar within the limits a bundle is
// read with. A link, or any entry that is not a file or folder, is
// refused. With verify, a template key's streams must name the repository
// (host and path, without .git); a key for every repository does not.
func gitSkeleton(ctx context.Context, url, commit string, trust *delivery.TrustConfig, verify bool) (fs.FS, error) {
	repo := strings.TrimSuffix(strings.TrimPrefix(url, "https://"), ".git")
	if verify && (trust == nil || !slices.ContainsFunc(trust.TemplateKeys(repo), func(k delivery.TrustedKey) bool { return len(k.Streams) > 0 })) {
		return nil, refusal.New(refusal.BlockSignatureUnverified, url+"#"+commit, "the skeleton "+url+"#"+commit+" is copied only from a trusted publisher: no template key in the trust config names "+repo).WithCLI(trustedSkeletonNext)
	}
	dir, err := os.MkdirTemp("", "pacto-skeleton-")
	if err != nil {
		return nil, err
	}
	defer func() { _ = os.RemoveAll(dir) }()
	git := func(args ...string) *exec.Cmd {
		cmd := exec.CommandContext(ctx, "git", append([]string{"-C", dir}, args...)...)
		cmd.Env = append(os.Environ(), "GIT_TERMINAL_PROMPT=0")
		return cmd
	}
	fail := func(step string, err error, out []byte) error {
		return fmt.Errorf("reading the skeleton %s#%s: git %s: %w: %s", url, commit, step, err, strings.TrimSpace(string(out)))
	}
	if out, err := git("init", "-q", "--bare").CombinedOutput(); err != nil {
		return nil, fail("init", err, out)
	}
	if out, err := git("fetch", "-q", "--depth=1", "--no-tags", url, commit).CombinedOutput(); err != nil {
		return nil, fail("fetch", err, out)
	}
	if out, err := git("rev-parse", "--verify", "FETCH_HEAD^{commit}").Output(); err != nil || strings.TrimSpace(string(out)) != commit {
		return nil, fmt.Errorf("reading the skeleton %s#%s: the repository answered %q (%v)", url, commit, strings.TrimSpace(string(out)), err)
	}
	// A tree carries no pax header naming the commit, and the stream is
	// read as it comes, so ExtractTar's limits bound the memory.
	archive := git("archive", "--format=tar", commit+"^{tree}")
	var stderr bytes.Buffer
	archive.Stderr = &stderr
	stdout, err := archive.StdoutPipe()
	if err == nil {
		err = archive.Start()
	}
	if err != nil {
		return nil, fail("archive", err, nil)
	}
	fsys, err := oci.ExtractTar(stdout)
	if err != nil {
		_ = archive.Process.Kill()
	}
	if werr := archive.Wait(); err == nil && werr != nil {
		return nil, fail("archive", werr, stderr.Bytes())
	}
	if err != nil {
		return nil, fmt.Errorf("reading the skeleton %s#%s: %w", url, commit, err)
	}
	return fsys, nil
}
