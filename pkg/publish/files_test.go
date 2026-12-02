package publish

import (
	"net/http"
	"strings"
	"testing"

	"github.com/google/go-containerregistry/pkg/v1/empty"
	"github.com/google/go-containerregistry/pkg/v1/mutate"
	"github.com/google/go-containerregistry/pkg/v1/random"
	"github.com/google/go-containerregistry/pkg/v1/static"
)

func TestClientFiles(t *testing.T) {
	ctx := t.Context()
	host, reg := newRegistry(t)
	repo := host + "/platform/producers/aws"
	files := map[string][]byte{"producer.yaml": []byte("kind: Producer\n"), "xrd.yaml": []byte("kind: XRD\n")}
	img := FilesArtifact("application/x.files", files, func(p string) string { return "application/x." + p })
	d, err := reg.Write(ctx, repo, img)
	if err != nil {
		t.Fatal(err)
	}
	mt, got, err := reg.Files(ctx, repo, d, 1<<10)
	if err != nil || mt != "application/x.files" || len(got) != 2 || string(got["xrd.yaml"]) != "kind: XRD\n" {
		t.Fatal(err, mt, got)
	}
	m, _ := img.Manifest()
	if m.Layers[0].MediaType != "application/x.producer.yaml" || m.Layers[1].Annotations[AnnotationTitle] != "xrd.yaml" {
		t.Fatal(m.Layers)
	}
	if _, _, err := reg.Files(ctx, repo, d, 4); err == nil || !strings.Contains(err.Error(), "over the 4") {
		t.Fatal(err)
	}
	if _, _, err := reg.Files(ctx, repo, "sha256:"+strings.Repeat("0", 64), 1<<10); err == nil {
		t.Fatal("read a missing manifest")
	}
	untitled, _ := mutate.Append(empty.Image, mutate.Addendum{Layer: static.NewLayer([]byte("x"), "application/x")})
	d2, _ := reg.Write(ctx, repo, untitled)
	if _, _, err := reg.Files(ctx, repo, d2, 1<<10); err == nil || !strings.Contains(err.Error(), "names no file") {
		t.Fatal(err)
	}
	// A layer the registry lost.
	one, _ := random.Image(16, 1)
	layers, _ := one.Layers()
	lost, _ := mutate.Append(empty.Image, mutate.Addendum{Layer: layers[0], Annotations: map[string]string{AnnotationTitle: "a"}})
	d3, _ := reg.Write(ctx, repo, lost)
	ld, _ := layers[0].Digest()
	req, _ := http.NewRequestWithContext(ctx, http.MethodDelete, "http://"+host+"/v2/platform/producers/aws/blobs/"+ld.String(), nil)
	if resp, err := http.DefaultClient.Do(req); err == nil {
		_ = resp.Body.Close()
	}
	if _, _, err := reg.Files(ctx, repo, d3, 1<<10); err == nil {
		t.Fatal("read a layer the registry lost")
	}
}
