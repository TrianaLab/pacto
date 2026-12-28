// Command vulnsign plays a CI workflow that scans the image a version deploys
// and the service's owner who accepts what the scan found, against a private
// Sigstore, so the delivery vulnerabilities kind scenario proves the
// promoter's pacto.vulnerabilities gate on a confirmed finding: blocked, then
// cleared by a signed exception.
//
//	vulnsign -root FILE -registry HOST:PORT -as HOST -bundle REPO@DIGEST \
//	    -image REPO -subject URI -repository URL -email EMAIL -cve ID \
//	    -exception FILE
//
// It starts a private Sigstore (pkg/signing/testutil, as keylesssign does),
// writes its trusted_root.json to FILE, pushes a fresh image to REPO in the
// registry at HOST:PORT (plain HTTP) and attaches, the way pacto publish
// does, an images record naming it (as HOST/REPO, the name the cluster reads)
// to the bundle, and an SPDX SBOM and a Grype scan reporting -cve at High
// severity to the image. The bundle, the record, the image, the SBOM and the
// scan are signed as the CI identity -subject of -repository. It then signs, as -email from -person-issuer, a vulnerability
// acceptance of -cve for the bundle's service and version, and writes it to
// -exception without attaching it: the Sigstore lives only while the command
// runs, so the scenario can hold the promote on the finding first.
//
//	vulnsign -registry HOST:PORT -bundle REPO@DIGEST -attach FILE
//
// attaches that signed acceptance to the bundle, as `pacto accept` does.
package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"log"
	"os"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/google/go-containerregistry/pkg/authn"
	"github.com/google/go-containerregistry/pkg/v1/random"

	"github.com/trianalab/pacto/v5/pkg/contract"
	"github.com/trianalab/pacto/v5/pkg/delivery"
	"github.com/trianalab/pacto/v5/pkg/fleet"
	"github.com/trianalab/pacto/v5/pkg/ocireferrer"
	"github.com/trianalab/pacto/v5/pkg/publish"
	"github.com/trianalab/pacto/v5/pkg/signing"
	"github.com/trianalab/pacto/v5/pkg/signing/testutil"
	"github.com/trianalab/pacto/v5/pkg/words"
)

// tb is the testing.TB testutil.New asks for, outside a test: a fatal error
// ends the command, and the servers it starts stop when the command exits.
type tb struct{ testing.TB }

func (tb) Helper()                      {}
func (tb) Cleanup(func())               {} // ponytail: the process exit stops the servers
func (tb) Fatal(args ...any)            { log.Fatal(args...) }
func (tb) Fatalf(f string, args ...any) { log.Fatalf(f, args...) }

// request is one run as the flags name it.
type request struct {
	root, host, as, bundle, image, subject, issuer, repository, email, personIssuer, cve, exception, attach string
}

func main() {
	var r request
	flag.StringVar(&r.root, "root", "", "where to write the private Sigstore's trusted_root.json")
	flag.StringVar(&r.host, "registry", "", "the registry (host:port, plain HTTP) to write to")
	flag.StringVar(&r.as, "as", "", "the registry host the cluster names, written in the images record")
	flag.StringVar(&r.bundle, "bundle", "", "the bundle (REPO@DIGEST) the promote reads")
	flag.StringVar(&r.image, "image", "", "the repository the scanned image is pushed to")
	flag.StringVar(&r.subject, "subject", "", "the CI certificate's URI SAN")
	flag.StringVar(&r.issuer, "issuer", "https://token.actions.githubusercontent.com", "the OIDC issuer the CI certificate attests")
	flag.StringVar(&r.repository, "repository", "", "the source repository the CI certificate attests")
	flag.StringVar(&r.email, "email", "", "the owner's email the acceptance certificate names")
	flag.StringVar(&r.personIssuer, "person-issuer", "https://idp-vulns.acme.test", "the OIDC issuer the owner's certificate attests")
	flag.StringVar(&r.cve, "cve", "", "the vulnerability the scan reports and the owner accepts")
	flag.StringVar(&r.exception, "exception", "", "where to write the signed acceptance")
	flag.StringVar(&r.attach, "attach", "", "attach this signed acceptance to -bundle and stop")
	flag.Parse()
	ctx := context.Background()
	var err error
	if r.attach != "" {
		err = attach(ctx, r, os.Stdout)
	} else {
		err = run(ctx, testutil.New(tb{}), r, os.Stdout)
	}
	if err != nil {
		log.Fatal(err)
	}
}

// run writes ss's trusted root, publishes the scanned image and its signed
// evidence for r.bundle, and writes the owner's signed acceptance of r.cve.
func run(ctx context.Context, ss *testutil.Sigstore, r request, out io.Writer) error {
	repo, digest, ok := strings.Cut(r.bundle, "@")
	if !ok || slices.Contains([]string{r.root, r.host, r.as, r.image, r.subject, r.repository, r.email, r.cve, r.exception}, "") {
		return errors.New("usage: vulnsign -root FILE -registry HOST:PORT -as HOST -bundle REPO@DIGEST -image REPO -subject URI -repository URL -email EMAIL -cve ID -exception FILE")
	}
	if err := os.WriteFile(r.root, ss.RootJSON, 0o600); err != nil {
		return err
	}
	reg := publish.NewClient(authn.DefaultKeychain, r.host)
	b, err := reg.Pull(ctx, r.host+"/"+r.bundle)
	if err != nil {
		return err
	}
	now := time.Now().UTC()
	imgDigest, signed, err := evidence(ctx, reg, r, repo, digest, now)
	if err != nil {
		return err
	}
	ci, err := signing.Keyless(ss.Fulcio, ss.TSA, "", func(context.Context) (string, error) {
		return testutil.CIToken(r.subject, r.issuer, r.repository, "refs/heads/main"), nil
	}, ss.Root)
	if err != nil {
		return err
	}
	for _, ref := range signed {
		rp, d, ok := strings.Cut(ref, "@")
		if !ok {
			return fmt.Errorf("%s: want REPO@DIGEST", ref)
		}
		if err := publish.SignDigest(ctx, reg, ci, r.host+"/"+rp, d); err != nil {
			return fmt.Errorf("signing %s: %w", ref, err)
		}
	}
	if err := exception(ctx, ss, r, repo, b.Contract, now); err != nil {
		return err
	}
	_, err = fmt.Fprintf(out, "%s deploys %s@%s, scanned with %s; %s signed as %s; %s's exception written to %s\n",
		r.bundle, r.image, imgDigest, r.cve, words.Count(len(signed), "digest", "digests"), r.subject, r.email, r.exception)
	return err
}

// evidence pushes a fresh image to r.image and attaches the images record
// naming it to repo@digest, and an SBOM and a scan reporting r.cve to it. It
// returns the image's digest and every REPO@DIGEST to sign.
func evidence(ctx context.Context, reg *publish.Client, r request, repo, digest string, now time.Time) (string, []string, error) {
	img, err := random.Image(256, 1)
	if err != nil {
		return "", nil, err
	}
	imgDigest, err := reg.Write(ctx, r.host+"/"+r.image, img)
	if err != nil {
		return "", nil, err
	}
	signed := []string{r.bundle, r.image + "@" + imgDigest}
	for _, a := range []struct{ repo, digest, kind, body string }{
		{repo, digest, publish.ImagesType, `{"images":[{"name":"app","repository":"` + r.as + "/" + r.image + `","digest":"` + imgDigest + `","source":"built"}]}`},
		{r.image, imgDigest, publish.SPDXType, sbom(now)},
		{r.image, imgDigest, publish.ScanType, scan(r.cve, now)},
	} {
		d, err := publish.Attach(ctx, reg, a.kind, []byte(a.body), r.host+"/"+a.repo, a.digest)
		if err != nil {
			return "", nil, fmt.Errorf("attaching %s to %s@%s: %w", a.kind, a.repo, a.digest, err)
		}
		signed = append(signed, a.repo+"@"+d)
	}
	return imgDigest, signed, nil
}

// exception writes to r.exception the acceptance of r.cve for c's service
// and version, the bundle in repo, signed as r.email from r.personIssuer.
func exception(ctx context.Context, ss *testutil.Sigstore, r request, repo string, c *contract.Contract, now time.Time) error {
	owner, err := signing.Keyless(ss.Fulcio, ss.TSA, "", func(context.Context) (string, error) { return testutil.Token(r.email, r.personIssuer), nil }, ss.Root)
	if err != nil {
		return err
	}
	rec := delivery.AcceptanceRecord{Service: string(fleet.NewServiceKeyDomain(contract.OCIDomain(r.as+"/"+repo), c.Service.Name)), Version: c.Service.Version,
		Kind: delivery.AcceptKindVulnerability, Vulnerability: &delivery.AcceptedVulnerability{ID: r.cve, Until: now.AddDate(0, 0, 30).Format(time.DateOnly), Reason: "the kind run accepts it"}}
	exc, _, err := delivery.SignAcceptance(ctx, owner, delivery.NewAcceptanceStatement(r.as+"/"+r.bundle, rec))
	if err != nil {
		return err
	}
	return os.WriteFile(r.exception, exc, 0o600)
}

// attach writes the signed acceptance in r.attach as a referrer of r.bundle.
func attach(ctx context.Context, r request, out io.Writer) error {
	repoPath, digest, ok := strings.Cut(r.bundle, "@")
	if r.host == "" || !ok {
		return errors.New("usage: vulnsign -registry HOST:PORT -bundle REPO@DIGEST -attach FILE")
	}
	exc, err := os.ReadFile(r.attach)
	if err != nil {
		return err
	}
	repo, err := ocireferrer.Open(r.host+"/"+repoPath, ocireferrer.Options{Keychain: authn.DefaultKeychain})
	if err != nil {
		return err
	}
	desc, err := repo.Resolve(ctx, digest)
	if err != nil {
		return err
	}
	art := ocireferrer.Build(delivery.AcceptanceArtifactType, delivery.AcceptanceArtifactType, exc, &desc, nil)
	if err := ocireferrer.Push(ctx, repo, art); err != nil {
		return err
	}
	_, err = fmt.Fprintf(out, "attached %s to %s as %s\n", r.attach, r.bundle, art.ManifestDesc.Digest)
	return err
}

// sbom is the SPDX document syft writes for an image holding openssl 3.0.7.
func sbom(now time.Time) string {
	return `{"spdxVersion": "SPDX-2.3", "dataLicense": "CC0-1.0", "SPDXID": "SPDXRef-DOCUMENT", "name": "scanner",
 "documentNamespace": "https://acme.example/spdx/scanner", "creationInfo": {"created": "` + now.Format(time.RFC3339) + `", "creators": ["Tool: syft-1.18.0"]},
 "packages": [{"name": "openssl", "SPDXID": "SPDXRef-Package-openssl", "versionInfo": "3.0.7", "licenseConcluded": "Apache-2.0",
  "externalRefs": [{"referenceCategory": "PACKAGE-MANAGER", "referenceType": "purl", "referenceLocator": "pkg:deb/debian/openssl@3.0.7"}]}]}`
}

// scan is the Grype report on that SBOM: cve, High, in openssl 3.0.7.
func scan(cve string, now time.Time) string {
	return `{"matches":[{"vulnerability":{"id":"` + cve + `","severity":"High","fix":{"versions":["3.0.8"],"state":"fixed"}},` +
		`"artifact":{"name":"openssl","version":"3.0.7","type":"deb","purl":"pkg:deb/debian/openssl@3.0.7"}}],` +
		`"source":{"type":"sbom"},"descriptor":{"name":"grype","version":"0.84.0","timestamp":"` + now.Format(time.RFC3339) + `"}}`
}
