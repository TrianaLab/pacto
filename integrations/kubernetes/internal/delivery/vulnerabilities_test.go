/*
Copyright 2026 TrianaLab.

Licensed under the MIT License.
See LICENSE file in the project root for full license text.
*/

package delivery

import (
	"context"
	"errors"
	"io"
	"log"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/google/go-containerregistry/pkg/authn"
	"github.com/google/go-containerregistry/pkg/registry"
	v1 "github.com/google/go-containerregistry/pkg/v1"
	ggcrempty "github.com/google/go-containerregistry/pkg/v1/empty"
	"github.com/google/go-containerregistry/pkg/v1/mutate"
	"github.com/google/go-containerregistry/pkg/v1/static"
	"github.com/google/go-containerregistry/pkg/v1/types"
	"github.com/sigstore/sigstore-go/pkg/root"

	"github.com/trianalab/pacto/v4/pkg/delivery"
	ociregistry "github.com/trianalab/pacto/v4/pkg/ociindex/registry"
	"github.com/trianalab/pacto/v4/pkg/ocireferrer"
	"github.com/trianalab/pacto/v4/pkg/publish"
	"github.com/trianalab/pacto/v4/pkg/signing"
	"github.com/trianalab/pacto/v4/pkg/vuln"
)

// attachSigned attaches body to repo@subject as artifactType, signed by s.
// The artifact type is the config media type too, which is what the test
// registry lists.
func (w *watchWorld) attachSigned(repo, subject, artifactType, body string, s signing.Signer) {
	w.t.Helper()
	head, err := w.reg.Head(w.t.Context(), repo+"@"+subject)
	must(w.t, err)
	h, _ := v1.NewHash(subject)
	img, _ := mutate.Append(mutate.ConfigMediaType(mutate.MediaType(ggcrempty.Image, types.OCIManifestSchema1), types.MediaType(artifactType)),
		mutate.Addendum{Layer: static.NewLayer([]byte(body), "application/json")})
	img = mutate.Annotations(img, map[string]string{"org.opencontainers.image.created": "2026-11-20T10:00:00Z"}).(v1.Image)
	img = mutate.Subject(img, v1.Descriptor{MediaType: types.MediaType(head.MediaType), Size: head.Size, Digest: h}).(v1.Image)
	d, err := w.reg.Write(w.t.Context(), repo, img)
	must(w.t, err)
	must(w.t, publish.SignDigest(w.t.Context(), w.reg, s, repo, d))
}

// TestPublishersVulnerabilities: the promoter reads the scan acme's CI
// attached to the image the bundle's signed images record names, judged by
// the installation's rule; a revision whose contract was not read, and a
// root it cannot fetch, read unknown.
func TestPublishersVulnerabilities(t *testing.T) {
	w := newWatch(t, registryAt("-"))
	// A registry that serves the Referrers API, as evidence needs.
	srv := httptest.NewServer(registry.New(registry.WithReferrersSupport(true), registry.Logger(log.New(io.Discard, "", 0))))
	t.Cleanup(srv.Close)
	w.host = strings.TrimPrefix(srv.URL, "http://")
	w.reg.Registry = publish.NewClient(authn.DefaultKeychain, w.host)
	ci := w.ci(acmeSubject, acmeRepo)
	repo := w.host + "/payments"
	bundle, image := w.push("1.0.0", ""), w.push("image", "")
	w.attachSigned(repo, bundle, publish.ImagesType, `{"images":[{"name":"payments","repository":"`+repo+`","digest":"`+image+`","source":"built"}]}`, ci)
	w.attachSigned(repo, image, publish.ScanType, `{"SchemaVersion":2,"CreatedAt":"2026-11-20T10:00:00Z","Results":[]}`, ci)
	read := w.p.Vulnerabilities(ociregistry.New(ocireferrer.Options{}))
	ev, ex := read(t.Context(), delivery.Revision{ContractRef: "oci://" + repo + "@" + bundle})
	if ev.Err != "" || len(ev.Images) != 1 || len(ev.Images[0].Reports) != 1 || ev.Images[0].Reports[0].Verdict != vuln.Verified || ex != nil {
		t.Fatalf("%+v %+v", ev, ex)
	}
	if ev, _ := read(t.Context(), delivery.Revision{Err: "gone"}); !strings.Contains(ev.Err, "gone") {
		t.Fatalf("%+v", ev)
	}
	noRoot := &Publishers{Reg: w.p.Reg, Rule: w.p.Rule, HasRule: true, Now: w.p.Now, Root: func() (root.TrustedMaterial, error) { return nil, errors.New("no root") }}
	if ev, _ := noRoot.Vulnerabilities(ociregistry.New(ocireferrer.Options{}))(t.Context(), delivery.Revision{ContractRef: "oci://" + repo + "@" + bundle}); !strings.Contains(ev.Err, "no images record") {
		t.Fatalf("%+v", ev)
	}
}

// TestPlanSourcesVulnerabilities: the promoter reads evidence only through
// Cluster.Vulnerabilities; with none it is unread, never clean.
func TestPlanSourcesVulnerabilities(t *testing.T) {
	if ev, _ := (planSources{}).Vulnerabilities(context.Background(), delivery.StageObject{}, delivery.Revision{}); ev.Err != noEvidenceReader {
		t.Fatalf("%+v", ev)
	}
	c := Cluster{Vulnerabilities: func(context.Context, delivery.Revision) (vuln.Evidence, []vuln.Exception) {
		return vuln.Evidence{NoImage: true}, nil
	}}
	if ev, _ := (planSources{c}).Vulnerabilities(context.Background(), delivery.StageObject{}, delivery.Revision{}); !ev.NoImage {
		t.Fatalf("%+v", ev)
	}
}

// TestPromoterPlansVulnerabilityGate: a promote into a Stage that opts into
// pacto.vulnerabilities, of a revision with no SBOM, is held for a person;
// the same promote into an ungated Stage never reads evidence.
func TestPromoterPlansVulnerabilityGate(t *testing.T) {
	e := baseEnv(t, nil)
	reads := 0
	e.op.Cluster.Vulnerabilities = func(context.Context, delivery.Revision) (vuln.Evidence, []vuln.Exception) {
		reads++
		return vuln.Evidence{Images: []vuln.Image{{Digest: "sha256:img"}}}, nil
	}
	s := e.getStage()
	s.Spec.Gates.Vulnerabilities = &delivery.VulnerabilityGate{MinSeverity: "high"}
	must(t, e.c.Update(context.Background(), s))
	op := opObj("p1", delivery.TypePromote, dA, dB, bot)
	op.Spec.IntentDigest = delivery.IntentDigest(op.Spec, s.Spec)
	e.create(op)
	o := e.drive("p1")
	if reads == 0 || o.Status.Applied || o.Status.Phase != delivery.PhaseHeld {
		t.Fatalf("%d %s %v %q", reads, o.Status.Phase, o.Status.Applied, o.Status.Message)
	}
	u := baseEnv(t, opObj("p2", delivery.TypePromote, dA, dB, bot))
	reads = 0
	u.op.Cluster.Vulnerabilities = e.op.Cluster.Vulnerabilities
	u.drive("p2")
	if reads != 0 {
		t.Fatalf("an ungated Stage read evidence %d times", reads)
	}
}
