package ocireferrer

import (
	"context"
	"encoding/json"
	"fmt"

	ocispec "github.com/opencontainers/image-spec/specs-go/v1"
	"oras.land/oras-go/v2/content"
	"oras.land/oras-go/v2/registry/remote"

	"github.com/trianalab/pacto/v5/pkg/words"
)

// maxFetchManifest bounds the manifest Fetch reads. A var so a test can
// lower it.
var maxFetchManifest int64 = 64 << 10

// Fetch reads the one-layer artifact of artifactType that ref (a tag or a
// digest) names in repo and returns its payload, at most max bytes, and the
// manifest's descriptor. A manifest of another type or shape, or a payload
// past max, is an error; a missing ref wraps errdef.ErrNotFound.
func Fetch(ctx context.Context, repo *remote.Repository, ref, artifactType string, max int64) ([]byte, ocispec.Descriptor, error) {
	desc, err := repo.Resolve(ctx, ref)
	if err == nil && desc.Size > maxFetchManifest {
		err = fmt.Errorf("the manifest of %s is %s, more than %d", ref, words.Count(desc.Size, "byte", "bytes"), maxFetchManifest)
	}
	var raw []byte
	if err == nil {
		raw, err = content.FetchAll(ctx, repo, desc)
	}
	if err != nil {
		return nil, desc, err
	}
	var m ocispec.Manifest
	if err := json.Unmarshal(raw, &m); err != nil || m.ArtifactType != artifactType || len(m.Layers) != 1 || m.Layers[0].Size > max {
		return nil, desc, fmt.Errorf("%s is no %s artifact of at most %s", ref, artifactType, words.Count(max, "byte", "bytes"))
	}
	payload, err := content.FetchAll(ctx, repo, m.Layers[0])
	return payload, desc, err
}
