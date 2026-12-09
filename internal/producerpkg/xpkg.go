package producerpkg

import (
	"context"

	"github.com/google/go-containerregistry/pkg/name"

	"github.com/trianalab/pacto/v4/pkg/producer"
	"github.com/trianalab/pacto/v4/pkg/xpkg"
)

// packageSchema is the schema of the Crossplane package ref pins: the
// definitions in package.yaml of its base layer (its only layer when
// none is annotated).
func (r *Reader) packageSchema(ctx context.Context, ref name.Digest, version string) (producer.Schema, error) {
	stream, err := xpkg.PackageStream(ctx, ref, r.remote(ctx)...)
	if err != nil {
		return producer.Schema{}, err
	}
	s, err := producer.FromPackage(stream, version)
	s.Source = producer.ReadPackage
	return s, err
}
