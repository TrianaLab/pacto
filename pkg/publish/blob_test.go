package publish

import (
	"testing"

	v1 "github.com/google/go-containerregistry/pkg/v1"
)

// TestBlobIsATypedArtifact: a blob carries its artifact type, its
// annotations and its body as the one layer.
func TestBlobIsATypedArtifact(t *testing.T) {
	img, ok := Blob("application/vnd.pacto.x.v1+json", []byte(`{"a":1}`), map[string]string{"k": "v"}).(v1.Image)
	if !ok {
		t.Fatal("not an image")
	}
	m, err := img.Manifest()
	if err != nil || m.ArtifactType != "application/vnd.pacto.x.v1+json" || m.Annotations["k"] != "v" || len(m.Layers) != 1 || m.Layers[0].Size != 7 {
		t.Fatalf("manifest %+v: %v", m, err)
	}
}
