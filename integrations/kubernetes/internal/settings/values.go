/*
Copyright 2026.

Licensed under the MIT License.
See LICENSE file in the project root for full license text.
*/

package settings

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"context"
	"time"

	"oras.land/oras-go/v2/registry/remote"

	core "github.com/trianalab/pacto/v5/pkg/delivery"
	"github.com/trianalab/pacto/v5/pkg/ocireferrer"
)

// The values artifact: one gzipped tar layer holding values.yaml, the layer
// Argo CD and Flux extract from a plain OCI artifact.
const (
	ValuesArtifactType   = "application/vnd.trianalab.pacto.settings-values.v1"
	ValuesLayerMediaType = "application/vnd.oci.image.layer.v1.tar+gzip"
)

// ValuesArtifact is values packed as the values artifact: the same values
// always build the same digest.
func ValuesArtifact(values []byte) ocireferrer.Artifact {
	var buf bytes.Buffer
	gz := gzip.NewWriter(&buf)
	tw := tar.NewWriter(gz)
	// Writes to a bytes.Buffer cannot fail.
	_ = tw.WriteHeader(&tar.Header{Name: ValuesKey, Mode: 0o644, Size: int64(len(values)), ModTime: time.Unix(0, 0), Typeflag: tar.TypeReg})
	_, _ = tw.Write(values)
	_ = tw.Close()
	_ = gz.Close()
	return ocireferrer.Build(ValuesArtifactType, ValuesLayerMediaType, buf.Bytes(), nil, nil)
}

// PushValues pushes an applied values document to repo as the values
// artifact tagged core.SettingsValuesTag, and answers its digest.
func PushValues(repo *remote.Repository) func(context.Context, []byte) (string, error) {
	return func(ctx context.Context, values []byte) (string, error) {
		art := ValuesArtifact(values)
		if err := ocireferrer.Push(ctx, repo, art); err != nil {
			return "", err
		}
		if err := repo.Tag(ctx, art.ManifestDesc, core.SettingsValuesTag); err != nil {
			return "", err
		}
		return art.ManifestDesc.Digest.String(), nil
	}
}
