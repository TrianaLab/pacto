package publish

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"log"
	"net/http"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/trianalab/pacto/v5/internal/testutil"

	"github.com/google/go-containerregistry/pkg/registry"
	ocispec "github.com/opencontainers/image-spec/specs-go/v1"
	"oras.land/oras-go/v2/registry/remote"

	"github.com/trianalab/pacto/v5/pkg/contract"
	"github.com/trianalab/pacto/v5/pkg/delivery"
	"github.com/trianalab/pacto/v5/pkg/ocireferrer"
)

// exceptionWorld is a registry serving the Referrers API (or failing the
// requests whose path holds fail), a pushed subject in r/reports and the
// owner reports declares.
type exceptionWorld struct {
	repo    *remote.Repository
	subject ocispec.Descriptor
	fail    atomic.Pointer[string]
}

var (
	exceptionAsOf = time.Date(2026, 11, 20, 12, 0, 0, 0, time.UTC)
	exceptionAna  = delivery.PublisherIdentity{Issuer: "https://oauth2.sigstore.dev/auth", Subject: "ana@acme.com"}
)

func newExceptionWorld(t *testing.T) *exceptionWorld {
	t.Helper()
	w := &exceptionWorld{}
	h := registry.New(registry.WithReferrersSupport(true), registry.Logger(log.New(io.Discard, "", 0)))
	srv := testutil.NewServer(t, http.HandlerFunc(func(rw http.ResponseWriter, r *http.Request) {
		if s := w.fail.Load(); s != nil && strings.Contains(r.URL.Path, *s) {
			rw.WriteHeader(http.StatusForbidden)
			return
		}
		h.ServeHTTP(rw, r)
	}))
	host := strings.TrimPrefix(srv.URL, "http://")
	repo, err := ocireferrer.Open(host+"/r/reports", ocireferrer.Options{Insecure: []string{host}})
	if err != nil {
		t.Fatal(err)
	}
	w.repo = repo
	art := ocireferrer.Build("application/vnd.example.subject", "application/json", []byte(`{}`), nil, nil)
	if err := ocireferrer.Push(t.Context(), repo, art); err != nil {
		t.Fatal(err)
	}
	w.subject = art.ManifestDesc
	return w
}

// exception is a vulnerability exception of reports 1.6.0 on w's subject,
// unsigned: the query's verify decides.
func (w *exceptionWorld) exception(id string) []byte {
	st := delivery.AcceptanceStatement{Type: delivery.StatementType, PredicateType: delivery.PredicateAcceptance,
		Subject:   []delivery.Subject{{Name: "r/reports", Digest: map[string]string{"sha256": w.subject.Digest.Encoded()}}},
		Predicate: delivery.AcceptanceRecord{Service: "reports", Version: "1.6.0", Kind: delivery.AcceptKindVulnerability, Vulnerability: &delivery.AcceptedVulnerability{ID: id, Until: "2026-12-15", Reason: "r"}}}
	payload, _ := json.Marshal(st)
	b, _ := json.Marshal(map[string]any{"mediaType": delivery.BundleMediaType, "dsseEnvelope": map[string]any{
		"payload": payload, "payloadType": delivery.PayloadType, "signatures": []map[string]any{{"sig": "c2ln"}}}})
	return b
}

// attach pushes bundle as an acceptance of subject, artifactType its
// manifest's, under the write-once tag tag when not empty.
func (w *exceptionWorld) attach(t *testing.T, artifactType string, bundle []byte, subject *ocispec.Descriptor, tag string) {
	t.Helper()
	art := ocireferrer.Build(artifactType, delivery.AcceptanceArtifactType, bundle, subject, nil)
	var err error
	if tag != "" {
		err = ocireferrer.PushWriteOnce(t.Context(), w.repo, art, tag)
	} else {
		err = ocireferrer.Push(t.Context(), w.repo, art)
	}
	if err != nil {
		t.Fatal(err)
	}
}

// tag is the write-once tag of the acceptance of bundle on subject.
func (w *exceptionWorld) tag(artifactType string, bundle []byte, subject *ocispec.Descriptor) string {
	art := ocireferrer.Build(artifactType, delivery.AcceptanceArtifactType, bundle, subject, nil)
	return delivery.AcceptanceTag(w.subject.Digest, art.ManifestDesc.Digest)
}

func (w *exceptionWorld) query() ExceptionQuery {
	return ExceptionQuery{Digest: w.subject.Digest.String(), Service: "reports", Version: "1.6.0", AsOf: exceptionAsOf,
		Verify: func([]byte) (delivery.PublisherIdentity, time.Time, error) { return exceptionAna, exceptionAsOf, nil },
		Owner:  delivery.DeclaredAcceptanceOwner(contract.Owner{DRI: "ana@acme.com"})}
}

// TestReadExceptions: the owner's exceptions count, a record both a
// referrer and a write-once tag once; a record of another type (listed or
// tagged), too large, of another subject, a tag that names another
// manifest and one that does not verify cover nothing.
func TestReadExceptions(t *testing.T) {
	w := newExceptionWorld(t)
	w.attach(t, delivery.AcceptanceArtifactType, w.exception("CVE-2026-0001"), &w.subject, "")
	w.attach(t, delivery.AcceptanceArtifactType, w.exception("CVE-2026-0002"), &w.subject, w.tag(delivery.AcceptanceArtifactType, w.exception("CVE-2026-0002"), &w.subject))
	w.attach(t, "application/vnd.example.other", w.exception("CVE-2026-0006"), &w.subject, delivery.AcceptanceTagPrefix+w.subject.Digest.Encoded()+"-ffffffffffff")
	other := ocireferrer.Build("application/vnd.example.subject", "application/json", []byte(`{"x":1}`), nil, nil)
	if err := ocireferrer.Push(t.Context(), w.repo, other); err != nil {
		t.Fatal(err)
	}
	w.attach(t, delivery.AcceptanceArtifactType, w.exception("CVE-2026-0003"), &other.ManifestDesc, w.tag(delivery.AcceptanceArtifactType, w.exception("CVE-2026-0003"), &other.ManifestDesc))
	w.attach(t, "application/vnd.example.other", w.exception("CVE-2026-0004"), &w.subject, "")
	w.attach(t, delivery.AcceptanceArtifactType, append(w.exception("CVE-2026-0005"), make([]byte, delivery.MaxAcceptanceBytes)...), &w.subject, "")
	got, err := ReadExceptions(t.Context(), w.repo, w.query())
	ids := map[string]bool{}
	for _, x := range got {
		ids[x.ID] = x.Signer == "ana@acme.com"
	}
	if err != nil || len(got) != 2 || !ids["CVE-2026-0001"] || !ids["CVE-2026-0002"] {
		t.Fatalf("%+v %v", got, err)
	}
	q := w.query()
	q.Verify = func([]byte) (delivery.PublisherIdentity, time.Time, error) {
		return delivery.PublisherIdentity{}, time.Time{}, errors.New("no")
	}
	if got, err := ReadExceptions(t.Context(), w.repo, q); err != nil || got != nil {
		t.Fatalf("unverified: %+v %v", got, err)
	}
}

// TestReadExceptionsUnread: a subject that cannot be resolved or listed is
// an error; a record whose manifest or layer cannot be fetched, or whose
// manifest is too large to read, covers nothing.
func TestReadExceptionsUnread(t *testing.T) {
	w := newExceptionWorld(t)
	q := w.query()
	q.Digest = "sha256:" + strings.Repeat("0", 64)
	if _, err := ReadExceptions(t.Context(), w.repo, q); err == nil {
		t.Fatal("an absent subject read")
	}
	w.attach(t, delivery.AcceptanceArtifactType, w.exception("CVE-2026-0001"), &w.subject, "")
	fail := "/referrers/"
	w.fail.Store(&fail)
	if _, err := ReadExceptions(t.Context(), w.repo, w.query()); err == nil {
		t.Fatal("a failed listing read")
	}
	fail = "/blobs/"
	if got, err := ReadExceptions(t.Context(), w.repo, w.query()); err != nil || got != nil {
		t.Fatalf("unread layer: %+v %v", got, err)
	}
	w.fail.Store(nil)
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if got := exceptionLayer(ctx, w.repo, ocispec.Descriptor{Digest: w.subject.Digest, Size: 10}, w.subject.Digest); got != nil {
		t.Fatalf("a cancelled read: %q", got)
	}
	if got := exceptionLayer(t.Context(), w.repo, ocispec.Descriptor{Size: maxExceptionManifest + 1}, w.subject.Digest); got != nil {
		t.Fatalf("an oversized manifest: %q", got)
	}
}
