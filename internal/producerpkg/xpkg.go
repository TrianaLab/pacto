package producerpkg

import (
	"archive/tar"
	"context"
	"errors"
	"fmt"
	"io"
	"path"

	"github.com/google/go-containerregistry/pkg/name"
	v1 "github.com/google/go-containerregistry/pkg/v1"
	"github.com/google/go-containerregistry/pkg/v1/remote"

	"github.com/trianalab/pacto/v4/pkg/producer"
)

// baseAnnotation marks the layer of a Crossplane package that holds its
// package.yaml stream.
const baseAnnotation = "io.crossplane.xpkg"

// packageSchema is the schema of the Crossplane package ref pins: the
// definitions in package.yaml of its base layer (its only layer when
// none is annotated).
func (r *Reader) packageSchema(ctx context.Context, ref name.Digest, version string) (producer.Schema, error) {
	img, err := remote.Image(ref, r.remote(ctx)...)
	if err != nil {
		return producer.Schema{}, fmt.Errorf("pulling %s: %w", ref, err)
	}
	layer, err := baseLayer(img)
	if err != nil {
		return producer.Schema{}, fmt.Errorf("%s: %w", ref, err)
	}
	rc, err := layer.Uncompressed()
	if err != nil {
		return producer.Schema{}, fmt.Errorf("%s: %w", ref, err)
	}
	defer func() { _ = rc.Close() }()
	stream, err := tarEntry(rc, func(p string) bool { return path.Clean(p) == "package.yaml" })
	if err != nil {
		return producer.Schema{}, fmt.Errorf("%s: %w", ref, err)
	}
	s, err := producer.FromPackage(stream, version)
	s.Source = producer.ReadPackage
	return s, err
}

// baseLayer is img's layer annotated as the package base, its only layer
// when none is.
func baseLayer(img v1.Image) (v1.Layer, error) {
	m, _ := img.Manifest() // remote.Image read and parsed it
	for _, l := range m.Layers {
		if l.Annotations[baseAnnotation] == "base" {
			return img.LayerByDigest(l.Digest)
		}
	}
	if len(m.Layers) != 1 {
		return nil, fmt.Errorf("the package annotates no base layer among %d", len(m.Layers))
	}
	return img.LayerByDigest(m.Layers[0].Digest)
}

// tarEntry is the first entry of the tar stream r whose name match
// accepts, read up to MaxEntry.
func tarEntry(r io.Reader, match func(string) bool) ([]byte, error) {
	tr := tar.NewReader(r)
	for {
		h, err := tr.Next()
		if errors.Is(err, io.EOF) {
			return nil, errors.New("the archive holds no such file")
		}
		if err != nil {
			return nil, err
		}
		if h.Typeflag != tar.TypeReg || !match(h.Name) {
			continue
		}
		if h.Size > MaxEntry {
			return nil, fmt.Errorf("%s is %d bytes, at most %d", h.Name, h.Size, MaxEntry)
		}
		return io.ReadAll(tr)
	}
}
