package publish

import (
	"context"
	"fmt"
	"maps"
	"slices"

	"github.com/google/go-containerregistry/pkg/name"
	v1 "github.com/google/go-containerregistry/pkg/v1"
	"github.com/google/go-containerregistry/pkg/v1/empty"
	"github.com/google/go-containerregistry/pkg/v1/mutate"
	"github.com/google/go-containerregistry/pkg/v1/remote"
	"github.com/google/go-containerregistry/pkg/v1/static"
	"github.com/google/go-containerregistry/pkg/v1/types"

	"github.com/trianalab/pacto/v5/pkg/boundio"
	"github.com/trianalab/pacto/v5/pkg/words"
)

// AnnotationTitle names the file a layer of a files artifact holds.
const AnnotationTitle = "org.opencontainers.image.title"

// FilesArtifact is files as one OCI image: one layer per file in path
// order, titled with its path and typed by layerType, under a config typed
// artifactType, so a registry that reports a type from the config lists it.
func FilesArtifact(artifactType string, files map[string][]byte, layerType func(path string) string) v1.Image {
	adds := make([]mutate.Addendum, 0, len(files))
	for _, p := range slices.Sorted(maps.Keys(files)) {
		adds = append(adds, mutate.Addendum{Layer: static.NewLayer(files[p], types.MediaType(layerType(p))), Annotations: map[string]string{AnnotationTitle: p}})
	}
	img, _ := mutate.Append(empty.Image, adds...) // static layers always describe themselves
	return mutate.ConfigMediaType(mutate.MediaType(img, types.OCIManifestSchema1), types.MediaType(artifactType))
}

// Files implements Registry: the config media type of repo@digest and its
// layers by title. More than limit bytes in all is refused before a layer
// is read, and so is a layer that names no file or one another names.
func (c *Client) Files(ctx context.Context, repo, digest string, limit int64) (string, map[string][]byte, error) {
	var img v1.Image
	if err := c.oci.Do(ctx, repo+"@"+digest, func(r name.Reference, opts []remote.Option) (err error) {
		img, err = remote.Image(r, opts...)
		return err
	}); err != nil {
		return "", nil, err
	}
	m, _ := img.Manifest() // remote.Image fetched and parsed it already
	var total int64
	for _, l := range m.Layers {
		total += l.Size
	}
	if total > limit {
		return "", nil, fmt.Errorf("%s@%s holds %s, over the %d Pacto reads", repo, digest, words.Count(total, "byte", "bytes"), limit)
	}
	files := map[string][]byte{}
	for _, l := range m.Layers {
		p := l.Annotations[AnnotationTitle]
		if _, taken := files[p]; p == "" || taken {
			return "", nil, fmt.Errorf("%s@%s holds a layer that names no file of its own", repo, digest)
		}
		layer, _ := img.LayerByDigest(l.Digest) // the manifest names it
		rc, err := layer.Compressed()
		if err == nil {
			files[p], err = boundio.ReadAll(rc, l.Size)
			_ = rc.Close()
		}
		if err != nil {
			return "", nil, err
		}
	}
	return string(m.Config.MediaType), files, nil
}
