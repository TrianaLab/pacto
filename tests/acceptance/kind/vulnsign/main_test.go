package main

import (
	"bytes"
	"context"
	"io"
	"log"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"
	"testing/fstest"
	"time"

	"github.com/google/go-containerregistry/pkg/authn"
	"github.com/google/go-containerregistry/pkg/registry"
	sgroot "github.com/sigstore/sigstore-go/pkg/root"

	"github.com/trianalab/pacto/v4/pkg/contract"
	"github.com/trianalab/pacto/v4/pkg/delivery"
	"github.com/trianalab/pacto/v4/pkg/fleet"
	"github.com/trianalab/pacto/v4/pkg/oci"
	"github.com/trianalab/pacto/v4/pkg/ociindex"
	ociregistry "github.com/trianalab/pacto/v4/pkg/ociindex/registry"
	"github.com/trianalab/pacto/v4/pkg/ocireferrer"
	"github.com/trianalab/pacto/v4/pkg/publish"
	"github.com/trianalab/pacto/v4/pkg/signing"
	"github.com/trianalab/pacto/v4/pkg/signing/testutil"
	"github.com/trianalab/pacto/v4/pkg/vuln"
)

const scannerYAML = `pactoVersion: '2.1'
service:
  name: scanner
  version: 1.2.0
  owner: {team: team-scanner, dri: d, contacts: [{type: email, value: a@e.com, purpose: escalation}]}
workload: service
state: {type: stateless, persistence: {scope: local, durability: ephemeral}, dataCriticality: low}
publish:
  bundle: oci://example.com/demo/scanner
  artifacts:
    - {name: app, type: image, ref: "oci://example.com/apps/scanner-image", build: {command: [./build.sh]}}
`

// What the kind scenario writes is what the promoter's gate reads: the
// evidence judged under the publisher rule derived from ghcr.io/acme blocks
// the version on the scanned CVE, and once the owner's acceptance is
// attached the same read passes.
func TestRunWritesWhatThePromoterGates(t *testing.T) {
	ctx := t.Context()
	srv := httptest.NewServer(registry.New(registry.WithReferrersSupport(true), registry.Logger(log.New(io.Discard, "", 0))))
	t.Cleanup(srv.Close)
	host := strings.TrimPrefix(srv.URL, "http://")
	c, err := contract.Parse(strings.NewReader(scannerYAML))
	if err != nil {
		t.Fatal(err)
	}
	digest, err := oci.NewClient(authn.DefaultKeychain).Push(ctx, host+"/demo/scanner:1.2.0",
		&contract.Bundle{Contract: c, RawYAML: []byte(scannerYAML), FS: fstest.MapFS{"pacto.yaml": {Data: []byte(scannerYAML)}}})
	if err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	req := request{root: filepath.Join(dir, "trusted_root.json"), host: host, as: host, bundle: "demo/scanner@" + digest,
		image: "apps/scanner-image", subject: "https://github.com/acme/shop/.github/workflows/release.yml@refs/heads/main",
		issuer: "https://token.actions.githubusercontent.com", repository: "https://github.com/acme/shop",
		email: "a@e.com", personIssuer: "https://idp-vulns.acme.test", cve: "CVE-2026-0001", exception: filepath.Join(dir, "exception.json")}
	ss := testutil.New(t)
	var out bytes.Buffer
	if err := run(ctx, ss, req, &out); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(out.String(), "scanned with CVE-2026-0001; 5 digests signed as") {
		t.Errorf("output %q", out.String())
	}

	r := readerOf(t, host, c, ss.RootJSON)
	ref := "oci://" + host + "/" + req.bundle
	signers := []delivery.PersonSigner{{Issuer: req.personIssuer, Subjects: ".*", TrustedRoot: string(ss.RootJSON)}}
	exceptions := func() []vuln.Exception { return exceptionsOf(t, host+"/demo/scanner", digest, c, signers) }
	o := vuln.Options{Now: time.Now()}
	if d := vuln.Decide(r.Revision(ctx, ref), vuln.SeverityHigh, o, exceptions()); d.Result != vuln.ResultFail || d.Code != vuln.CodeVulnerabilityBlocksPromotion {
		t.Fatalf("before the exception: %+v", d)
	}

	req.attach = req.exception
	out.Reset()
	if err := attach(ctx, req, &out); err != nil || !strings.HasPrefix(out.String(), "attached ") {
		t.Fatalf("attach: %v %q", err, out.String())
	}
	if d := vuln.Decide(r.Revision(ctx, ref), vuln.SeverityHigh, o, exceptions()); d.Result != vuln.ResultPass {
		t.Fatalf("after the exception: %+v", d)
	}

	for _, bad := range []request{{}, {root: req.root, host: host, as: host, bundle: "no-digest", image: "i", subject: "s", repository: "r", email: "e", cve: "c", exception: "x"}} {
		if err := run(ctx, ss, bad, io.Discard); err == nil {
			t.Errorf("%+v ran", bad)
		}
	}
	if err := attach(ctx, request{attach: req.exception}, io.Discard); err == nil {
		t.Error("attach with no registry ran")
	}
}

// readerOf reads evidence as the promoter's gate does: each document and the
// images record judged under the publisher rule derived from ghcr.io/acme
// with root.
func readerOf(t *testing.T, host string, c *contract.Contract, rootJSON []byte) vuln.Reader {
	t.Helper()
	tm, err := sgroot.NewTrustedRootFromJSON(rootJSON)
	if err != nil {
		t.Fatal(err)
	}
	rule, why := delivery.DeriveRule("ghcr.io/acme", "main")
	if why != "" {
		t.Fatal(why)
	}
	pub := publish.NewClient(authn.DefaultKeychain, host)
	verdict := func(ctx context.Context, repo, d string) string {
		signers, err := publish.SignersOf(ctx, pub, tm, false, repo, d)
		v := publish.JudgeRead(d, signers, err, delivery.ServiceRef{Name: "scanner"}, "", []delivery.PublisherRule{rule}, delivery.PublisherSourceRule, nil, nil)
		return signing.BundleSignatureFor(v, "").Status
	}
	reg := ociregistry.New(ocireferrer.Options{})
	return vuln.Reader{Direct: reg, Fetch: reg.Payload,
		Verdict: func(ctx context.Context, path string, d ociindex.Descriptor) string {
			return verdict(ctx, path, d.Digest)
		},
		ImagesOf: func(ctx context.Context, ref string) ([]vuln.ImageRef, error) {
			repo, d, _ := strings.Cut(contract.TrimOCIScheme(ref), "@")
			imgs, err := publish.TrustedImages(ctx, pub, c, repo, d, func(rec string) bool { return verdict(ctx, repo, rec) == fleet.SignatureVerified })
			var refs []vuln.ImageRef
			for _, i := range imgs {
				refs = append(refs, vuln.ImageRef{Repository: i.Repository, Digest: i.Digest})
			}
			return refs, err
		}}
}

// exceptionsOf are the exceptions on path@digest that count, read as the
// promoter reads them under signers.
func exceptionsOf(t *testing.T, path, digest string, c *contract.Contract, signers []delivery.PersonSigner) []vuln.Exception {
	t.Helper()
	repo, err := ocireferrer.Open(path, ocireferrer.Options{})
	if err != nil {
		t.Fatal(err)
	}
	ex, err := publish.ReadExceptions(t.Context(), repo, publish.ExceptionQuery{Digest: digest,
		Service: string(fleet.NewServiceKeyDomain(contract.OCIDomain(path), c.Service.Name)), Version: c.Service.Version,
		Verify: func(raw []byte) (delivery.PublisherIdentity, time.Time, error) {
			return signing.VerifyAnyPerson(raw, signers)
		},
		Owner: delivery.DeclaredAcceptanceOwner(c.Service.Owner), AsOf: time.Now()})
	if err != nil {
		t.Fatal(err)
	}
	return ex
}
