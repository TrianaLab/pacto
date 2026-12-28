package registry

import (
	"cmp"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"slices"
	"time"

	"github.com/opencontainers/go-digest"
	ocispec "github.com/opencontainers/image-spec/specs-go/v1"
	"oras.land/oras-go/v2/registry/remote"

	"github.com/trianalab/pacto/v5/pkg/ociindex"
	"github.com/trianalab/pacto/v5/pkg/ocireferrer"
	"github.com/trianalab/pacto/v5/pkg/publish"
	"github.com/trianalab/pacto/v5/pkg/words"
)

// The checkpoint artifact: one gzip JSON layer, named by a tag that sorts by
// the time it was written.
const (
	CheckpointArtifactType = "application/vnd.pacto.ociindex.checkpoint.v1"
	CheckpointLayerType    = "application/vnd.pacto.ociindex.checkpoint.v1+gzip"
	CheckpointTagPrefix    = "pacto-index-checkpoint-"
	// MaxCheckpointLayer bounds the compressed checkpoint read back.
	MaxCheckpointLayer = 512 << 20
	maxManifest        = 4 << 20
	// AnnWriter names the index that wrote a checkpoint.
	AnnWriter = "io.pacto.index.writer"
	// DefaultKeep is how many verified checkpoints of its own Save leaves.
	DefaultKeep = 5
	// DefaultWriter is the writer name of a store that sets none.
	DefaultWriter = "pacto"
)

// Checkpoints is an [ociindex.CheckpointStore] in one repository: each
// checkpoint is an OCI artifact signed the way Pacto signs every artifact (a
// Sigstore bundle referrer, pkg/publish.SignDigest) and read back only once
// that signature verifies (pkg/publish.VerifyDigest).
//
// After each Save it keeps the newest Keep checkpoints it wrote (signed so
// they verify, and carrying its Writer name) and deletes the older ones by
// digest. A checkpoint that does not verify or names another writer is never
// deleted nor counted.
//
// ponytail: the signature referrers of a deleted checkpoint are left to the
// registry's garbage collection, and every Save verifies every checkpoint tag
// (about Keep plus the foreign ones); page it if foreign tags pile up.
type Checkpoints struct {
	// Keep is how many of its own verified checkpoints Save leaves; zero is
	// DefaultKeep, a negative value keeps every one.
	Keep int
	// Writer is stamped on every checkpoint this store writes (AnnWriter);
	// zero is DefaultWriter. Give installations sharing a repository
	// distinct names.
	Writer string

	reg    *Registry
	pub    publish.Registry
	path   string
	sign   publish.Signer
	verify publish.BundleVerifier
	now    func() time.Time
}

// Checkpoints returns the checkpoint store at path ("<registry>/<repository>"),
// signing with sign and trusting what verify accepts.
func (r *Registry) Checkpoints(path string, sign publish.Signer, verify publish.BundleVerifier) *Checkpoints {
	pub := publish.NewClient(r.opts.Keychain, r.opts.Insecure...)
	if r.opts.Scope != nil {
		pub = publish.NewScopedClient(r.opts.Keychain, r.opts.Scope, nil, r.opts.Insecure...)
	}
	return &Checkpoints{reg: r, pub: pub, path: path, sign: sign, verify: verify, now: time.Now}
}

// Save pushes payload, signs it, then tags it: a checkpoint is listed only
// once its signature exists. It then deletes its own checkpoints past Keep;
// an error from that leaves the new checkpoint saved.
func (c *Checkpoints) Save(ctx context.Context, payload []byte) error {
	repo, err := c.reg.repo(c.path)
	if err != nil {
		return err
	}
	now := c.now().UTC()
	art := ocireferrer.Build(CheckpointArtifactType, CheckpointLayerType, payload, nil,
		map[string]string{ociindex.AnnCreated: now.Format(time.RFC3339), AnnWriter: c.writer()})
	if err := ocireferrer.Push(ctx, repo, art); err != nil {
		return err
	}
	if err := publish.SignDigest(ctx, c.pub, c.sign, c.path, art.ManifestDesc.Digest.String()); err != nil {
		return fmt.Errorf("signing the checkpoint: %w", err)
	}
	if err := repo.Tag(ctx, art.ManifestDesc, fmt.Sprintf("%s%020d", CheckpointTagPrefix, now.UnixNano())); err != nil {
		return err
	}
	if err := c.prune(ctx, repo); err != nil {
		return fmt.Errorf("the checkpoint is saved; deleting old ones: %w", err)
	}
	return nil
}

func (c *Checkpoints) writer() string { return cmp.Or(c.Writer, DefaultWriter) }

// prune deletes this store's verified checkpoints past the newest Keep.
func (c *Checkpoints) prune(ctx context.Context, repo *remote.Repository) error {
	keep := cmp.Or(c.Keep, DefaultKeep)
	if keep < 0 {
		return nil
	}
	tags, err := c.List(ctx)
	if err != nil {
		return err
	}
	for _, tag := range tags {
		desc, m, err := c.manifest(ctx, repo, tag)
		if err != nil || m.Annotations[AnnWriter] != c.writer() {
			continue // not provably this store's: never deleted, never counted
		}
		if keep > 0 {
			keep--
			continue
		}
		if err := repo.Delete(ctx, desc); err != nil {
			return fmt.Errorf("%s: %w", tag, err)
		}
	}
	return nil
}

// List names the checkpoint tags, newest first.
func (c *Checkpoints) List(ctx context.Context) ([]string, error) {
	repo, err := c.reg.repo(c.path)
	if err != nil {
		return nil, err
	}
	tags, err := ocireferrer.Tags(ctx, repo, CheckpointTagPrefix)
	if ocireferrer.RepositoryNotFound(err) {
		return nil, nil
	}
	slices.Sort(tags)
	slices.Reverse(tags)
	return tags, err
}

// Load resolves tag, verifies the signature of the digest it names and only
// then reads that manifest and its layer, each checked against its digest.
func (c *Checkpoints) Load(ctx context.Context, tag string) ([]byte, error) {
	repo, err := c.reg.repo(c.path)
	if err != nil {
		return nil, err
	}
	_, m, err := c.manifest(ctx, repo, tag)
	if err != nil {
		return nil, err
	}
	return fetch(ctx, repo, m.Layers[0], MaxCheckpointLayer)
}

// manifest resolves tag, verifies its signature and only then reads its
// manifest, refused unless it is one checkpoint layer.
func (c *Checkpoints) manifest(ctx context.Context, repo *remote.Repository, tag string) (ocispec.Descriptor, ocispec.Manifest, error) {
	var m ocispec.Manifest
	desc, err := repo.Resolve(ctx, tag)
	if err != nil {
		return desc, m, err
	}
	if err := publish.VerifyDigest(ctx, c.pub, c.verify, c.path, desc.Digest.String()); err != nil {
		return desc, m, fmt.Errorf("the checkpoint %s: %w", tag, err)
	}
	body, err := fetch(ctx, repo, desc, maxManifest)
	if err != nil {
		return desc, m, err
	}
	_ = json.Unmarshal(body, &m) // what does not decode is no checkpoint manifest: refused below
	if m.ArtifactType != CheckpointArtifactType || len(m.Layers) != 1 || m.Layers[0].MediaType != CheckpointLayerType {
		return desc, m, fmt.Errorf("the checkpoint %s is not one %s layer", tag, CheckpointLayerType)
	}
	return desc, m, nil
}

// fetch reads desc, at most max bytes, and checks it against its digest.
func fetch(ctx context.Context, repo *remote.Repository, desc ocispec.Descriptor, max int64) ([]byte, error) {
	if desc.Size > max {
		return nil, fmt.Errorf("%s is %s, past its bound of %d", desc.Digest, words.Count(desc.Size, "byte", "bytes"), max)
	}
	rc, err := repo.Fetch(ctx, desc)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rc.Close() }() // a read-only body
	b, err := io.ReadAll(io.LimitReader(rc, max+1))
	switch {
	case err != nil:
		return nil, err
	case digest.FromBytes(b) != desc.Digest:
		return nil, fmt.Errorf("%s does not match its digest", desc.Digest)
	}
	return b, nil
}
