package catalogsrc

import (
	"context"
	"fmt"

	"github.com/google/go-containerregistry/pkg/name"
	"github.com/google/go-containerregistry/pkg/v1/remote"
	"github.com/google/go-containerregistry/pkg/v1/static"
	"github.com/google/go-containerregistry/pkg/v1/tarball"
	"github.com/google/go-containerregistry/pkg/v1/types"

	"github.com/trianalab/pacto/v5/pkg/catalogpack"
	"github.com/trianalab/pacto/v5/pkg/oci"
	"github.com/trianalab/pacto/v5/pkg/ocireferrer"
	"github.com/trianalab/pacto/v5/pkg/publish"
)

// PutArtifact writes art's config, layer and manifest to at.
func PutArtifact(ctx context.Context, c *oci.Client, at string, art ocireferrer.Artifact) error {
	return c.Do(ctx, at, func(r name.Reference, opts []remote.Option) error {
		for _, l := range []struct {
			data []byte
			mt   string
		}{{art.Config, art.ConfigDesc.MediaType}, {art.Payload, art.PayloadDesc.MediaType}} {
			if err := remote.WriteLayer(r.Context(), static.NewLayer(l.data, types.MediaType(l.mt)), opts...); err != nil {
				return err
			}
		}
		return remote.Put(r, rawManifest(art.Manifest), opts...)
	})
}

// PushEntry pushes the built entry e by digest and tags its version.
func (b *Built) PushEntry(ctx context.Context, c *oci.Client, reg publish.Registry, e catalogpack.Entry) error {
	if catalogpack.Declaration(e.Kind) {
		return PutArtifact(ctx, c, e.Repo()+":"+e.Version, catalogpack.DeclarationArtifact(b.Declarations[e.Path()]))
	}
	if e.Kind != catalogpack.KindPackage {
		d, err := c.Push(ctx, e.Repo()+":"+e.Version, b.Bundles[e.Path()])
		if err == nil && d != e.Digest() {
			err = fmt.Errorf("pushed as %s, built as %s", d, e.Digest())
		}
		return err
	}
	img, err := tarball.ImageFromPath(b.Packages[e.Path()], nil)
	if err == nil {
		_, err = reg.Write(ctx, e.Repo(), img)
	}
	if err == nil {
		err = reg.Tag(ctx, e.Repo(), e.Digest(), e.Version)
	}
	return err
}

// rawManifest is an OCI image manifest to put as is.
type rawManifest []byte

func (m rawManifest) RawManifest() ([]byte, error)      { return m, nil }
func (rawManifest) MediaType() (types.MediaType, error) { return types.OCIManifestSchema1, nil }
