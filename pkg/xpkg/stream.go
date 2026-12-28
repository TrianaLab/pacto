// Package xpkg reads Crossplane packages: the package.yaml stream of a
// pinned package, the Compositions it ships, and the composite resources
// of a cluster that still name a Composition a package update drops (D21).
// The CLI and the operator's producer installer share it.
package xpkg

import (
	"archive/tar"
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"path"
	"slices"
	"strings"

	"github.com/google/go-containerregistry/pkg/authn"
	"github.com/google/go-containerregistry/pkg/name"
	v1 "github.com/google/go-containerregistry/pkg/v1"
	"github.com/google/go-containerregistry/pkg/v1/remote"
	"gopkg.in/yaml.v3"

	"github.com/trianalab/pacto/v5/pkg/producer"
	"github.com/trianalab/pacto/v5/pkg/words"
)

// MaxEntry is the most bytes one file read out of a package or an archive
// may hold.
const MaxEntry = 16 << 20

// baseAnnotation marks the layer of a Crossplane package that holds its
// package.yaml stream.
const baseAnnotation = "io.crossplane.xpkg"

// Reference is the pinned package pkg names (an oci:// prefix allowed),
// over plain HTTP when its host is one of insecure.
func Reference(pkg string, insecure []string) (name.Digest, error) {
	pkg = strings.TrimPrefix(pkg, "oci://")
	host, _, _ := strings.Cut(pkg, "/")
	var opts []name.Option
	if slices.Contains(insecure, host) {
		opts = append(opts, name.Insecure)
	}
	return name.NewDigest(pkg, opts...)
}

// Compositions is the name of every Composition the pinned package pkg
// ships, pulled with keychain.
func Compositions(ctx context.Context, pkg string, insecure []string, keychain authn.Keychain) ([]string, error) {
	ref, err := Reference(pkg, insecure)
	if err != nil {
		return nil, err
	}
	stream, err := PackageStream(ctx, ref, remote.WithContext(ctx), remote.WithAuthFromKeychain(keychain))
	if err != nil {
		return nil, err
	}
	names, err := CompositionNames(stream)
	if err != nil {
		return nil, fmt.Errorf("%s: %w", pkg, err)
	}
	return names, nil
}

// PackageStream is the package.yaml stream of the base layer of the
// Crossplane package ref pins (its only layer when none is annotated).
func PackageStream(ctx context.Context, ref name.Digest, opts ...remote.Option) ([]byte, error) {
	img, err := remote.Image(ref, append([]remote.Option{remote.WithContext(ctx)}, opts...)...)
	if err != nil {
		return nil, fmt.Errorf("pulling %s: %w", ref, err)
	}
	layer, err := baseLayer(img)
	if err != nil {
		return nil, fmt.Errorf("%s: %w", ref, err)
	}
	rc, err := layer.Uncompressed()
	if err != nil {
		return nil, fmt.Errorf("%s: %w", ref, err)
	}
	defer func() { _ = rc.Close() }()
	stream, err := TarEntry(rc, func(p string) bool { return path.Clean(p) == "package.yaml" })
	if err != nil {
		return nil, fmt.Errorf("%s: %w", ref, err)
	}
	return stream, nil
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

// ErrNoSuchFile is what TarEntry answers when the archive holds no entry it
// accepts: the package lacks the file, which no retry changes. It is an
// fs.ErrNotExist, so a reader that must not link this package (the browser
// demo's pkg/block) tells it apart by that alone.
var ErrNoSuchFile = fmt.Errorf("the archive holds no such file: %w", fs.ErrNotExist)

// TarEntry is the first entry of the tar stream r whose name match
// accepts, read up to MaxEntry.
func TarEntry(r io.Reader, match func(string) bool) ([]byte, error) {
	tr := tar.NewReader(r)
	for {
		h, err := tr.Next()
		if errors.Is(err, io.EOF) {
			return nil, ErrNoSuchFile
		}
		if err != nil {
			return nil, err
		}
		if h.Typeflag != tar.TypeReg || !match(h.Name) {
			continue
		}
		if h.Size > MaxEntry {
			return nil, fmt.Errorf("%s is %s, at most %d", h.Name, words.Count(h.Size, "byte", "bytes"), MaxEntry)
		}
		return io.ReadAll(tr)
	}
}

// CompositionNames is the name of every Composition in the package stream.
func CompositionNames(stream []byte) ([]string, error) {
	dec := yaml.NewDecoder(bytes.NewReader(stream))
	var out []string
	for i := 0; ; i++ {
		if i == producer.MaxSchemaDocs {
			return nil, fmt.Errorf("the package holds more than %s", words.Count(producer.MaxSchemaDocs, "document", "documents"))
		}
		var doc struct {
			Kind     string `yaml:"kind"`
			Metadata struct {
				Name string `yaml:"name"`
			} `yaml:"metadata"`
		}
		err := dec.Decode(&doc)
		if errors.Is(err, io.EOF) {
			return out, nil
		}
		if err != nil {
			return nil, fmt.Errorf("reading the package: %w", err)
		}
		if doc.Kind == "Composition" {
			out = append(out, doc.Metadata.Name)
		}
	}
}
