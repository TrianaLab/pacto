// Command xpkgcache keeps every Crossplane package the repository pins by
// digest on xpkg.crossplane.io off the network during a CI run.
//
// Crossplane core fetches a package itself, over one pooled HTTP transport,
// inside a one-minute reconcile deadline, and its status write shares that
// deadline. When xpkg.crossplane.io stalls, every later fetch times out on the
// dead connection and the package shows no status at all: the producers and
// crossplane kind scenarios sat ten minutes on it (UnpackPackage: Get
// "https://xpkg.crossplane.io/v2/": context deadline exceeded). Core skips the
// registry entirely for a package pinned by digest whose content is already in
// its package cache (crossplane-runtime xpkg.CachedClient.Get: no Head for a
// digest, no Fetch on a cache hit), so this command writes that cache once per
// job, before any cluster exists:
//
//	xpkgcache -out DIR    writes DIR/<cache key>.gz for every pinned package,
//	                      fetching only what DIR lacks, with bounded retries,
//	                      and removes what is no longer pinned
//	xpkgcache -list       prints every pinned reference, one per line
//
// scripts/ci/kind-run.sh copies DIR into the package-cache volume of every
// Crossplane pod on every kind node, and setup-crossplane pulls the -list
// images once for crossplane render. A version bump is a digest change in a
// fixture or a catalog crossplane.yaml; this command reads both, so it never
// needs editing.
package main

import (
	"archive/tar"
	"compress/gzip"
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"time"

	"github.com/google/go-containerregistry/pkg/name"
	v1 "github.com/google/go-containerregistry/pkg/v1"
	"github.com/google/go-containerregistry/pkg/v1/mutate"
	"github.com/google/go-containerregistry/pkg/v1/remote"

	"github.com/trianalab/pacto/v5/pkg/words"
)

// roots are the trees whose pins a kind cluster or a render installs.
var roots = []string{"catalog", filepath.Join("tests", "acceptance", "kind")}

// registry is the one registry whose pins are cached: the one that stalls.
const registry = "xpkg.crossplane.io/"

var (
	// pinned is an image reference by digest: fixtures and scripts.
	pinned = regexp.MustCompile(`[a-z0-9.-]+/[a-z0-9._/-]+@sha256:[0-9a-f]{64}`)
	// dependsOn is a crossplane.yaml dependency pinned by digest.
	dependsOn = regexp.MustCompile(`- (?:function|provider|configuration): (\S+)\s*\n\s*version: "?(sha256:[0-9a-f]{64})`)
)

// maxCache stays well under the 20Mi sizeLimit of Crossplane's package-cache
// emptyDir: past the limit the kubelet evicts the Crossplane pod.
const maxCache = 12 << 20

func main() {
	out := flag.String("out", "", "write the package cache into this directory")
	list := flag.Bool("list", false, "print every pinned package reference")
	flag.Parse()
	refs, err := discover(".")
	if err == nil && len(refs) == 0 {
		err = errors.New("no package pinned by digest under " + strings.Join(roots, ", ") + ": run from the repository root")
	}
	switch {
	case err != nil:
	case *list:
		fmt.Println(strings.Join(refs, "\n"))
	case *out != "":
		err = write(context.Background(), *out, refs)
	default:
		err = errors.New("usage: xpkgcache -out DIR | -list")
	}
	if err != nil {
		fmt.Fprintln(os.Stderr, "xpkgcache:", err)
		os.Exit(1)
	}
}

// discover answers every package reference pinned by digest under roots,
// sorted and unique. testdata is skipped: its digests are made up.
func discover(repo string) ([]string, error) {
	var refs []string
	for _, root := range roots {
		err := filepath.WalkDir(filepath.Join(repo, root), func(path string, d fs.DirEntry, err error) error {
			if err != nil {
				return err
			}
			if d.IsDir() {
				if d.Name() == "testdata" || d.Name() == "node_modules" {
					return filepath.SkipDir
				}
				return nil
			}
			if !slices.Contains([]string{".yaml", ".yml", ".sh"}, filepath.Ext(path)) {
				return nil
			}
			raw, err := os.ReadFile(path) //nolint:gosec // a path under the repository
			if err != nil {
				return err
			}
			found := pinned.FindAllString(string(raw), -1)
			for _, m := range dependsOn.FindAllStringSubmatch(string(raw), -1) {
				found = append(found, m[1]+"@"+m[2])
			}
			for _, ref := range found {
				if strings.HasPrefix(ref, registry) {
					refs = append(refs, ref)
				}
			}
			return nil
		})
		if err != nil {
			return nil, err
		}
	}
	slices.Sort(refs)
	return slices.Compact(refs), nil
}

// write fills dir with the cache entry of every ref, fetching only the ones
// it lacks, and removes every entry no ref names.
func write(ctx context.Context, dir string, refs []string) error {
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	keep := map[string]bool{}
	var total int64
	for _, ref := range refs {
		key, err := cacheKey(ref)
		if err != nil {
			return err
		}
		file := filepath.Join(dir, key+".gz")
		keep[filepath.Base(file)] = true
		if _, err := os.Stat(file); err != nil {
			if err := retry(ctx, ref, func(ctx context.Context) error { return fetch(ctx, ref, file) }); err != nil {
				return err
			}
			fmt.Printf("xpkgcache: fetched %s\n", ref)
		}
		st, err := os.Stat(file)
		if err != nil {
			return err
		}
		total += st.Size()
	}
	entries, err := os.ReadDir(dir)
	if err != nil {
		return err
	}
	for _, e := range entries {
		if !keep[e.Name()] {
			if err := os.Remove(filepath.Join(dir, e.Name())); err != nil {
				return err
			}
		}
	}
	if total > maxCache {
		return fmt.Errorf("the package cache holds %s, over the %d a Crossplane package-cache volume can take", words.Count(total, "byte", "bytes"), maxCache)
	}
	fmt.Printf("xpkgcache: %s, %s in %s\n", words.Count(len(refs), "package", "packages"), words.Count(total, "byte", "bytes"), dir)
	return nil
}

// backoff is the wait before each retry of one fetch: five tries over about
// two minutes, past the length of every xpkg.crossplane.io stall CI has seen.
var backoff = []time.Duration{5 * time.Second, 15 * time.Second, 30 * time.Second, 60 * time.Second}

func retry(ctx context.Context, ref string, try func(context.Context) error) error {
	for i := 0; ; i++ {
		tctx, cancel := context.WithTimeout(ctx, 2*time.Minute)
		err := try(tctx)
		cancel()
		if err == nil {
			return nil
		}
		if i == len(backoff) {
			return fmt.Errorf("fetching %s failed %s: %w", ref, words.Count(i+1, "time", "times"), err)
		}
		fmt.Fprintf(os.Stderr, "xpkgcache: fetching %s: %v; retrying in %s\n", ref, err, backoff[i])
		time.Sleep(backoff[i])
	}
}

// fetch writes the package.yaml stream of ref, gzipped, to file: the bytes
// Crossplane's FsPackageCache stores. It reads the layer annotated
// io.crossplane.xpkg: base, falling back to the flattened image, as
// crossplane-runtime's ExtractPackageYAML does.
func fetch(ctx context.Context, ref, file string) error {
	r, err := name.ParseReference(ref)
	if err != nil {
		return err
	}
	img, err := remote.Image(r, remote.WithContext(ctx))
	if err != nil {
		return err
	}
	rc, err := packageLayer(img)
	if err != nil {
		return err
	}
	defer func() { _ = rc.Close() }()
	t := tar.NewReader(rc)
	for {
		h, err := t.Next()
		if err == io.EOF {
			return fmt.Errorf("%s holds no package.yaml", ref)
		}
		if err != nil {
			return err
		}
		if filepath.Base(h.Name) == "package.yaml" {
			break
		}
	}
	tmp := file + ".tmp"
	f, err := os.Create(tmp) //nolint:gosec // a path under the cache directory
	if err != nil {
		return err
	}
	zw, _ := gzip.NewWriterLevel(f, gzip.BestSpeed)
	_, err = io.Copy(zw, t)
	err = errors.Join(err, zw.Close(), f.Close())
	if err != nil {
		_ = os.Remove(tmp)
		return err
	}
	return os.Rename(tmp, file)
}

func packageLayer(img v1.Image) (io.ReadCloser, error) {
	m, err := img.Manifest()
	if err != nil {
		return nil, err
	}
	for _, l := range m.Layers {
		if l.Annotations["io.crossplane.xpkg"] == "base" {
			layer, err := img.LayerByDigest(l.Digest)
			if err != nil {
				return nil, err
			}
			return layer.Uncompressed()
		}
	}
	return mutate.Extract(img), nil
}

// cacheKey is the name Crossplane core looks the package up by:
// FriendlyID(source, digest) in crossplane-runtime/v2 pkg/xpkg.
func cacheKey(ref string) (string, error) {
	r, err := name.ParseReference(ref)
	if err != nil {
		return "", err
	}
	d, ok := r.(name.Digest)
	if !ok {
		return "", fmt.Errorf("%s is not pinned by digest", ref)
	}
	source := strings.TrimRight(strings.TrimSuffix(r.String(), d.Identifier()), "@:")
	return friendlyID(source, d.Identifier()), nil
}

// friendlyID and toDNSLabel copy crossplane-runtime/v2 pkg/xpkg FriendlyID
// and ToDNSLabel byte for byte: the key must be the one core computes.
func friendlyID(source, digest string) string {
	return toDNSLabel(truncate(source, 50) + "-" + truncate(digest, 12))
}

func truncate(s string, n int) string {
	if len(s) > n {
		return s[:n]
	}
	return s
}

func toDNSLabel(s string) string {
	var cut strings.Builder
	for i := range len(s) {
		b := s[i]
		if ('a' <= b && b <= 'z') || ('0' <= b && b <= '9') {
			cut.WriteByte(b)
		}
		if (b == '.' || b == '/' || b == ':' || b == '-') && (i != 0 && i != 62 && i != len(s)-1) {
			cut.WriteByte('-')
		}
		if i == 62 {
			break
		}
	}
	return strings.Trim(cut.String(), "-")
}
