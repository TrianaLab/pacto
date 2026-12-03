package publish

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/trianalab/pacto/v4/pkg/contract"
)

// imagesRegistry serves images records: their digests in order and each
// body, a missing body failing to read.
type imagesRegistry struct {
	*Client
	records []string
	bodies  map[string]string
	listErr error
}

func (r imagesRegistry) Referrers(context.Context, string, string, string) ([]string, error) {
	return r.records, r.listErr
}

func (r imagesRegistry) Layer(_ context.Context, _, digest string) ([]byte, map[string]string, error) {
	b, ok := r.bodies[digest]
	if !ok {
		return nil, nil, errors.New("gone")
	}
	return []byte(b), nil, nil
}

// TestTrustedImages: the first record trusted accepts names the images,
// among the first four; none accepted, a failed listing, an unreadable or
// an invalid record are errors, never "deploys nothing".
func TestTrustedImages(t *testing.T) {
	img := `{"images":[{"name":"app","repository":"r/app","digest":"sha256:` + strings.Repeat("a", 64) + `","source":"built"}]}`
	reg := imagesRegistry{records: []string{"forged", "signed"}, bodies: map[string]string{"forged": `{"images":[]}`, "signed": img}}
	trust := func(d string) bool { return d == "signed" }
	imaged := &contract.Contract{Publish: &contract.Publish{Artifacts: []contract.PublishArtifact{{Type: contract.ArtifactImage}}}}
	if got, err := TrustedImages(t.Context(), reg, imaged, "r/b", "sha256:b", trust); err != nil || len(got) != 1 || got[0].Repository != "r/app" {
		t.Fatalf("%+v %v", got, err)
	}
	reg.records = []string{"x1", "x2", "x3", "x4", "signed"}
	if _, err := TrustedImages(t.Context(), reg, imaged, "r/b", "sha256:b", trust); !errors.Is(err, errNoTrustedImages) {
		t.Fatal(err)
	}
	for name, r := range map[string]imagesRegistry{
		"listing":    {listErr: errors.New("down")},
		"unreadable": {records: []string{"signed"}},
		"invalid":    {records: []string{"signed"}, bodies: map[string]string{"signed": `{"images":[{"digest":"x"}]}`}},
	} {
		if _, err := TrustedImages(t.Context(), r, nil, "r/b", "sha256:b", trust); err == nil {
			t.Errorf("%s read", name)
		}
	}
}

// TestTrustedImagesNoImageDeclared: a bundle whose contract declares no
// image artifact deploys none, with or without a publish section, and no
// images record is listed; one that declares an image with no record
// attached stays an error.
func TestTrustedImagesNoImageDeclared(t *testing.T) {
	reg := imagesRegistry{listErr: errors.New("never listed")}
	for _, c := range []*contract.Contract{{}, {Publish: &contract.Publish{Artifacts: []contract.PublishArtifact{{Type: contract.ArtifactChart}}}}} {
		if got, err := TrustedImages(t.Context(), reg, c, "r/b", "sha256:b", nil); err != nil || got != nil {
			t.Fatalf("%+v %v", got, err)
		}
	}
	imaged := &contract.Contract{Publish: &contract.Publish{Artifacts: []contract.PublishArtifact{{Type: contract.ArtifactImage}}}}
	if _, err := TrustedImages(t.Context(), imagesRegistry{}, imaged, "r/b", "sha256:b", nil); !errors.Is(err, errNoTrustedImages) {
		t.Fatal(err)
	}
}
