package deliveryrecord

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"path"
	"slices"
	"strings"

	ocispec "github.com/opencontainers/image-spec/specs-go/v1"
	"oras.land/oras-go/v2/content"
	"oras.land/oras-go/v2/registry/remote"

	"github.com/trianalab/pacto/v5/pkg/delivery"
	"github.com/trianalab/pacto/v5/pkg/ocireferrer"
	"github.com/trianalab/pacto/v5/pkg/words"
)

// PushTargetSnapshot writes a signed target snapshot bundle
// (delivery.SignTargetSnapshot) to repo as a plain one-layer manifest and tags
// it cluster-<uid>. The tag is the one mutable pointer Pacto writes: one
// writer per cluster, and a reader refuses a stale asOf, so re-pointing it to
// an older snapshot reads stale. It writes only to a pacto-targets repository.
func PushTargetSnapshot(ctx context.Context, repo *remote.Repository, cluster string, bundle []byte) (ocispec.Descriptor, error) {
	tag, err := delivery.TargetSnapshotTag(cluster)
	if err != nil {
		return ocispec.Descriptor{}, err
	}
	return pushTargets(ctx, repo, tag, delivery.TargetSnapshotArtifactType, "target snapshot", bundle)
}

// PushTargetAdoptions writes a signed adoptions statement bundle
// (delivery.SignTargetAdoptions) beside the cluster's target snapshot, tagged
// adoptions-<uid>, under the same bounds and repository rule.
func PushTargetAdoptions(ctx context.Context, repo *remote.Repository, cluster string, bundle []byte) (ocispec.Descriptor, error) {
	tag, err := delivery.TargetAdoptionsTag(cluster)
	if err != nil {
		return ocispec.Descriptor{}, err
	}
	return pushTargets(ctx, repo, tag, delivery.TargetAdoptionsArtifactType, "adoptions statement", bundle)
}

// pushTargets writes bundle (what) to a pacto-targets repo as a plain
// one-layer manifest of artifactType and tags it.
func pushTargets(ctx context.Context, repo *remote.Repository, tag, artifactType, what string, bundle []byte) (ocispec.Descriptor, error) {
	if name := path.Base(repo.Reference.Repository); name != delivery.TargetSnapshotRepository {
		return ocispec.Descriptor{}, fmt.Errorf("repository %q: a %s is written only to %s", repo.Reference.Repository, what, delivery.TargetSnapshotRepository)
	}
	if len(bundle) > delivery.MaxTargetSnapshotBytes {
		return ocispec.Descriptor{}, fmt.Errorf("%s is %s, over the %d byte bound", what, words.Count(len(bundle), "byte", "bytes"), delivery.MaxTargetSnapshotBytes)
	}
	art := ocireferrer.Build(artifactType, delivery.BundleMediaType, bundle, nil, nil)
	if err := ocireferrer.Push(ctx, repo, art); err != nil {
		return ocispec.Descriptor{}, err
	}
	if err := repo.Tag(ctx, art.ManifestDesc, tag); err != nil {
		return ocispec.Descriptor{}, err
	}
	return art.ManifestDesc, nil
}

// ErrTargetSnapshotBound wraps every target snapshot read that hit a bound: a
// manifest or a layer too large.
var ErrTargetSnapshotBound = errors.New("target snapshot over its bound")

const (
	// maxTargetSnapshotManifest bounds a snapshot manifest: one layer, no more.
	maxTargetSnapshotManifest = 64 << 10
	// maxTargetSnapshotTagPages bounds one tag listing of a pacto-targets
	// repository.
	maxTargetSnapshotTagPages = 10
)

// errTagPages stops a tag listing past its page bound.
var errTagPages = errors.New("tag pages bound")

// ListTargetSnapshotTags lists the cluster-* tags of repo, sorted: at most
// delivery.MaxTargetSnapshots of them over at most 10 pages. truncated says
// it stopped at either bound, so some clusters were not listed.
func ListTargetSnapshotTags(ctx context.Context, repo *remote.Repository) (tags []string, truncated bool, err error) {
	tags, truncated, err = ListClusterTags(ctx, repo)
	if len(tags) > delivery.MaxTargetSnapshots {
		tags, truncated = tags[:delivery.MaxTargetSnapshots], true
	}
	return tags, truncated, err
}

// ListClusterTags lists every cluster-* tag of repo over at most 10 pages,
// sorted. truncated says it stopped at the page bound.
func ListClusterTags(ctx context.Context, repo *remote.Repository) (tags []string, truncated bool, err error) {
	pages := 0
	err = repo.Tags(ctx, "", func(page []string) error {
		if pages++; pages > maxTargetSnapshotTagPages {
			return errTagPages
		}
		for _, t := range page {
			if strings.HasPrefix(t, delivery.TargetSnapshotTagPrefix) {
				tags = append(tags, t)
			}
		}
		return nil
	})
	if errors.Is(err, errTagPages) {
		err, truncated = nil, true
	}
	if err != nil {
		return nil, false, err
	}
	slices.Sort(tags)
	return tags, truncated, nil
}

// FetchTargetSnapshot resolves reference (a cluster-<uid> tag or a digest) in
// repo and returns the bundle its manifest carries, digest-verified, and the
// manifest's descriptor. The manifest must be at most 64 KiB, of the target
// snapshot artifact type, with one bundle layer of at most
// delivery.MaxTargetSnapshotBytes; a bound it breaks wraps
// ErrTargetSnapshotBound. The bundle is unverified: the caller opens it.
func FetchTargetSnapshot(ctx context.Context, repo *remote.Repository, reference string) ([]byte, ocispec.Descriptor, error) {
	return fetchTargets(ctx, repo, reference, delivery.TargetSnapshotArtifactType)
}

// FetchTargetAdoptions is FetchTargetSnapshot for the adoptions statement at
// reference (an adoptions-<uid> tag or a digest), under the same bounds.
func FetchTargetAdoptions(ctx context.Context, repo *remote.Repository, reference string) ([]byte, ocispec.Descriptor, error) {
	return fetchTargets(ctx, repo, reference, delivery.TargetAdoptionsArtifactType)
}

// fetchTargets reads the one bundle layer of the artifactType manifest at
// reference.
func fetchTargets(ctx context.Context, repo *remote.Repository, reference, artifactType string) ([]byte, ocispec.Descriptor, error) {
	desc, err := repo.Resolve(ctx, reference)
	if err != nil {
		return nil, ocispec.Descriptor{}, err
	}
	if desc.Size > maxTargetSnapshotManifest {
		return nil, desc, fmt.Errorf("%w: manifest of %s", ErrTargetSnapshotBound, words.Count(desc.Size, "byte", "bytes"))
	}
	raw, err := content.FetchAll(ctx, repo, desc)
	if err != nil {
		return nil, desc, err
	}
	var m ocispec.Manifest
	if err := json.Unmarshal(raw, &m); err != nil {
		return nil, desc, fmt.Errorf("manifest: %w", err)
	}
	switch {
	case m.ArtifactType != artifactType:
		return nil, desc, fmt.Errorf("artifact type %q, want %s", m.ArtifactType, artifactType)
	case len(m.Layers) != 1 || m.Layers[0].MediaType != delivery.BundleMediaType:
		return nil, desc, errors.New("not one bundle layer")
	case m.Layers[0].Size > delivery.MaxTargetSnapshotBytes:
		return nil, desc, fmt.Errorf("%w: layer of %s", ErrTargetSnapshotBound, words.Count(m.Layers[0].Size, "byte", "bytes"))
	}
	bundle, err := content.FetchAll(ctx, repo, m.Layers[0])
	return bundle, desc, err
}
