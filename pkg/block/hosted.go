package block

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"maps"
	"slices"
	"strings"

	"github.com/trianalab/pacto/v4/pkg/producer"
)

// HostedFiles reads the files of the producer artifact repo@digest.
type HostedFiles func(ctx context.Context, repo, digest string) (map[string][]byte, error)

// HostedObjects is what a cluster holds of each producer.HostedKinds kind,
// by kind and name, each object as JSON.
type HostedObjects map[string]map[string]map[string]any

// MaxHostedSources bounds the producer artifacts one inventory read reads.
const MaxHostedSources = 50

// HostedInstalled is every hosted producer whose CompositeResourceDefinitions
// and Compositions live holds with the content its artifact carries, the one
// rule the promoter and the CLI both apply. A Composition's source
// annotation only says which artifact to read: a label or annotation anyone
// may write, never proof. The producer is installed when each object the
// artifact installs (producer.Manifests) is in live with the same content
// digest, and is listed with that artifact as its Source, which a reader
// holds to the one the offering pins; never by name.
func HostedInstalled(ctx context.Context, live HostedObjects, files HostedFiles) ([]InstalledProducer, error) {
	sources := map[string]bool{}
	for _, u := range live["Composition"] {
		md, _ := u["metadata"].(map[string]any)
		ann, _ := md["annotations"].(map[string]any)
		if src, _ := ann[producer.AnnotationSource].(string); src != "" {
			sources[src] = true
		}
	}
	if len(sources) > MaxHostedSources {
		return nil, fmt.Errorf("%d producer artifacts annotate Compositions, over the %d an inventory reads", len(sources), MaxHostedSources)
	}
	var out []InstalledProducer
	for _, src := range slices.Sorted(maps.Keys(sources)) {
		repo, digest, ok := strings.Cut(src, "@")
		if !ok || !strings.HasPrefix(digest, "sha256:") {
			continue
		}
		fs, err := files(ctx, repo, digest)
		if err != nil {
			return nil, fmt.Errorf("read producer %s: %w", src, err)
		}
		doc, err := producer.Parse(fs[producer.File])
		if err != nil || doc.Spec.Hosted == nil {
			continue
		}
		want, err := producer.Manifests(doc, fs, src)
		if err != nil || !holdsAll(live, want) {
			continue
		}
		out = append(out, InstalledProducer{Name: doc.Name, Health: "unknown", Source: src})
	}
	return out, nil
}

// holdsAll is whether live holds each hosted object of want (its
// dependencies' packages are producers of their own), by kind and name,
// with its content digest, and want holds at least one.
func holdsAll(live HostedObjects, want []map[string]any) bool {
	n := 0
	for _, w := range want {
		kind, _ := w["kind"].(string)
		if !slices.Contains(producer.HostedKinds, kind) {
			continue
		}
		n++
		name, _ := w["metadata"].(map[string]any)["name"].(string)
		u, ok := live[kind][name]
		if !ok || contentDigest(w["spec"], w["spec"]) != contentDigest(u["spec"], w["spec"]) {
			return false
		}
	}
	return n > 0
}

// contentDigest is the sha256 of v's canonical JSON, read only where want
// sets a field: the API server defaults fields the artifact leaves out, and
// those are no part of what it carries. A field want sets that v lacks or
// holds otherwise changes the digest.
func contentDigest(v, want any) string {
	b, _ := json.Marshal(project(v, want)) // maps, slices and scalars always marshal
	sum := sha256.Sum256(b)
	return "sha256:" + hex.EncodeToString(sum[:])
}

// project is v read only where want sets a field: a map keeps want's keys,
// a list of want's length keeps each item read through want's, and any
// other value is v itself. Numbers compare as JSON reads them.
func project(v, want any) any {
	switch w := want.(type) {
	case map[string]any:
		m, ok := v.(map[string]any)
		if !ok {
			return v
		}
		out := map[string]any{}
		for k := range w {
			if x, has := m[k]; has {
				out[k] = project(x, w[k])
			}
		}
		return out
	case []any:
		l, ok := v.([]any)
		if !ok || len(l) != len(w) {
			return v
		}
		out := make([]any, len(l))
		for i := range l {
			out[i] = project(l[i], w[i])
		}
		return out
	}
	return v
}

// DeclaredPackage is the package digest the producer artifact ref declares
// (its spec.package's digest), "" when it names none: the digest a cluster
// lists a package producer at once it holds that package.
func DeclaredPackage(ctx context.Context, files HostedFiles, ref string) (string, error) {
	r := ParseRef(ref)
	fs, err := files(ctx, r.Repo, r.Digest)
	if err != nil {
		return "", fmt.Errorf("read producer %s@%s: %w", r.Repo, r.Digest, err)
	}
	doc, err := producer.Parse(fs[producer.File])
	if err != nil {
		return "", fmt.Errorf("producer %s@%s: %w", r.Repo, r.Digest, err)
	}
	_, digest, _ := strings.Cut(doc.Spec.Package, "@")
	return digest, nil
}
