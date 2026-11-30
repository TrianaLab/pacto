package cli

import (
	"crypto/ed25519"
	"crypto/rand"
	"crypto/x509"
	"encoding/base64"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"testing/fstest"
	"time"

	v1 "github.com/google/go-containerregistry/pkg/v1"

	"github.com/trianalab/pacto/v4/pkg/contract"
	"github.com/trianalab/pacto/v4/pkg/detect"
	"github.com/trianalab/pacto/v4/pkg/oci"
	"github.com/trianalab/pacto/v4/pkg/publish"
	"github.com/trianalab/pacto/v4/pkg/signing"
)

// offeringContribution pushes xbucket, an inferred offering contributed by
// the installation of cluster c1, signed by its installation key, and
// writes the detection that advertises that key and repository. It returns
// the contribution's ref and the detection file.
func (w *declareWorld) offeringContribution(t *testing.T) (string, string) {
	t.Helper()
	_, priv, _ := ed25519.GenerateKey(rand.Reader)
	kp, err := signing.FromPrivateKey(priv)
	if err != nil {
		t.Fatal(err)
	}
	root, producer := w.host+"/acme", "idp-c1"
	repo, tag := contract.ContributionRepository(root, producer), "xbucket_0.0.0-inferred.2.0"
	files := map[string]string{
		"pacto.yaml": "pactoVersion: \"2.5\"\nservice:\n  name: xbucket\n  version: 0.0.0-inferred.2.0\n  offering: xbucket\n  summary: Object storage bucket\n" +
			"configurations:\n  - name: provisioning\n    schema: configuration/provisioning.schema.json\n    required: true\n",
		"configuration/provisioning.schema.json": `{"type":"object","additionalProperties":false,"required":["class"],"properties":{` +
			`"class":{"type":"string","enum":["large","small"],"x-pacto-tier":"contract"}}}`,
	}
	fsys := fstest.MapFS{}
	for p, c := range files {
		fsys[p] = &fstest.MapFile{Data: []byte(c), Mode: 0o644}
	}
	c, err := contract.Parse(strings.NewReader(files["pacto.yaml"]))
	if err != nil {
		t.Fatal(err)
	}
	img, err := oci.BundleImage(&contract.Bundle{Contract: c, RawYAML: []byte(files["pacto.yaml"]), FS: fsys})
	if err != nil {
		t.Fatal(err)
	}
	b := &contract.Bundle{Contract: c, RawYAML: []byte(files["pacto.yaml"]), FS: fsys}
	digest, err := oci.BundleDigest(b)
	if err != nil {
		t.Fatal(err)
	}
	h, _ := v1.NewHash(digest)
	reg := publish.NewClient(oci.NewKeychain(oci.EnvCredentialOptions()), w.host)
	d, err := reg.Write(t.Context(), repo, digestedImage{img, h})
	if err == nil {
		err = reg.Tag(t.Context(), repo, d, tag)
	}
	if err == nil {
		err = publish.SignDigest(t.Context(), reg, signing.Keyed(kp, ""), repo, d)
	}
	if err != nil {
		t.Fatal(err)
	}
	der, _ := x509.MarshalPKIXPublicKey(kp.GetPublicKey())
	asOf := time.Now().Add(-time.Minute)
	res := detect.Result{SchemaVersion: detect.SchemaVersion, AsOf: time.Now(), Cluster: "c1",
		Installation: &detect.Installation{Registry: root, SnapshotKey: base64.StdEncoding.EncodeToString(der), SnapshotKeyID: "installation",
			Offerings: &detect.OfferingsAd{Producer: producer, Repository: repo, Observed: []string{"xbucket"}, AsOf: &asOf}}}
	raw, _ := json.Marshal(res)
	detected := filepath.Join(t.TempDir(), "detection.json")
	if err := os.WriteFile(detected, raw, 0o600); err != nil {
		t.Fatal(err)
	}
	return "oci://" + repo + ":" + tag, detected
}

// digestedImage is an image whose digest is known before its layers stream.
type digestedImage struct {
	v1.Image
	h v1.Hash
}

func (d digestedImage) Digest() (v1.Hash, error) { return d.h, nil }
