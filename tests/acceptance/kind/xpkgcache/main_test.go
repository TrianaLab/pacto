package main

import (
	"path/filepath"
	"slices"
	"testing"
)

// The keys were read from crossplane-runtime/v2 v2.4.0 xpkg.FriendlyID(
// xpkg.ParsePackageSourceFromReference(ref), digest): a key core does not
// compute is a cache miss, and the fetch this command exists to avoid.
func TestCacheKeyIsTheOneCrossplaneCoreComputes(t *testing.T) {
	for ref, want := range map[string]string{
		"xpkg.crossplane.io/crossplane-contrib/provider-kubernetes@sha256:19bac959b88d49fee4f1b2cc76a085210a4663aff04a9d1a307ac7339e2ae82a":          "xpkg-crossplane-io-crossplane-contrib-provider-kub-sha256-19bac",
		"xpkg.crossplane.io/crossplane-contrib/function-go-templating@sha256:583ec9f23a14bc4834e4dd4db9ea97fbe92b44828c30f7c79ed6443bca06008b":       "xpkg-crossplane-io-crossplane-contrib-function-go--sha256-583ec",
		"xpkg.crossplane.io/crossplane-contrib/function-patch-and-transform@sha256:66a95d9bda6639278b8cb65eeb6ae56a4514655cd28908b14ff24dddbaf821aa": "xpkg-crossplane-io-crossplane-contrib-function-pat-sha256-66a95",
	} {
		got, err := cacheKey(ref)
		if err != nil || got != want {
			t.Errorf("cacheKey(%s) = %q, %v; want %q", ref, got, err, want)
		}
	}
	if _, err := cacheKey("xpkg.crossplane.io/crossplane-contrib/provider-kubernetes:v1.4.1"); err == nil {
		t.Error("a tag reference has a cache key; only a digest pins what core reads from the cache")
	}
}

// Both pin forms are found: a package reference by digest (fixtures) and a
// crossplane.yaml dependency whose version is a digest (the starter catalog).
func TestDiscoverFindsEveryPinForm(t *testing.T) {
	refs, err := discover(filepath.Join("..", "..", "..", ".."))
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{
		"xpkg.crossplane.io/crossplane-contrib/provider-kubernetes@sha256:19bac959b88d49fee4f1b2cc76a085210a4663aff04a9d1a307ac7339e2ae82a",
		"xpkg.crossplane.io/crossplane-contrib/function-go-templating@sha256:583ec9f23a14bc4834e4dd4db9ea97fbe92b44828c30f7c79ed6443bca06008b",
	} {
		if !slices.Contains(refs, want) {
			t.Errorf("discover misses %s; found %v", want, refs)
		}
	}
}
