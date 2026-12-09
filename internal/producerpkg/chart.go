package producerpkg

import (
	"compress/gzip"
	"context"
	"fmt"
	"strings"

	"github.com/google/go-containerregistry/pkg/name"
	"github.com/google/go-containerregistry/pkg/v1/remote"

	"github.com/trianalab/pacto/v4/pkg/producer"
	"github.com/trianalab/pacto/v4/pkg/xpkg"
)

// chartLayer is the media type of an OCI Helm chart's content layer.
const chartLayer = "application/vnd.cncf.helm.chart.content.v1.tar+gzip"

// chartSchema is the schema of the OCI chart ref pins: the
// values.schema.json at the root of its chart. A chart that ships none
// has no schema to author against, which is an error.
func (r *Reader) chartSchema(ctx context.Context, ref name.Digest, version string) (producer.Schema, error) {
	img, err := remote.Image(ref, r.remote(ctx)...)
	if err != nil {
		return producer.Schema{}, fmt.Errorf("pulling %s: %w", ref, err)
	}
	m, _ := img.Manifest() // remote.Image read and parsed it
	for _, l := range m.Layers {
		if string(l.MediaType) != chartLayer {
			continue
		}
		layer, _ := img.LayerByDigest(l.Digest) // listed in the manifest just read
		rc, err := layer.Compressed()
		if err != nil {
			return producer.Schema{}, fmt.Errorf("%s: %w", ref, err)
		}
		defer func() { _ = rc.Close() }()
		zr, err := gzip.NewReader(rc)
		if err != nil {
			return producer.Schema{}, fmt.Errorf("%s: %w", ref, err)
		}
		b, err := xpkg.TarEntry(zr, func(p string) bool { _, rest, _ := strings.Cut(p, "/"); return rest == "values.schema.json" })
		if err != nil {
			return producer.Schema{}, fmt.Errorf("%s values.schema.json: %w", ref, err)
		}
		s, err := producer.FromValuesSchema(b, version)
		s.Source = producer.ReadChart
		return s, err
	}
	return producer.Schema{}, fmt.Errorf("%s holds no chart layer", ref)
}
