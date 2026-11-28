package ociindex

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

const secret = "s3cret"

func hook(t *testing.T, ix *Index, header http.Header, body string) int {
	t.Helper()
	req := httptest.NewRequest(http.MethodPost, "/hook", strings.NewReader(body))
	req.Header = header
	rec := httptest.NewRecorder()
	Webhook{Index: ix, Registry: "ghcr.io", Secret: []byte(secret), MaxBody: 512}.ServeHTTP(rec, req)
	return rec.Code
}

const ociManifest = "application/vnd.oci.image.manifest.v1+json"

func bearer() http.Header { return http.Header{"Authorization": {"Bearer " + secret}} }

func github(body string) http.Header {
	mac := hmac.New(sha256.New, []byte(secret))
	mac.Write([]byte(body))
	return http.Header{"X-Github-Event": {"package"}, "X-Hub-Signature-256": {"sha256=" + hex.EncodeToString(mac.Sum(nil))}}
}

func syncedIndex(t *testing.T) (*fakeRegistry, *Index) {
	t.Helper()
	f := seed()
	ix := New(f, Options{})
	if err := ix.Sync(t.Context(), repoPath); err != nil {
		t.Fatal(err)
	}
	return f, ix
}

func TestWebhookDistributionPush(t *testing.T) {
	f, ix := syncedIndex(t)
	f.refer(repoPath, digestOf("b1"), desc("hooked", "record", t0))
	body := `{"events":[{"action":"pull","target":{"digest":"x","repository":"acme/payments"}},
		{"action":"push","target":{"mediaType":"` + ociManifest + `","digest":"` + digestOf("hooked") + `","repository":"acme/payments"}},
		{"action":"push","target":{"mediaType":"` + ociManifest + `","digest":"sha256:1","repository":"acme/unknown"}}]}`
	if code := hook(t, ix, bearer(), body); code != http.StatusAccepted {
		t.Fatalf("code = %d", code)
	}
	if ix.indexed("ghcr.io/acme/unknown") {
		t.Fatal("the webhook added a repository")
	}
	if err := ix.Sync(t.Context(), repoPath); err != nil {
		t.Fatal(err)
	}
	if e := all(t, ix, Query{Object: "hooked"}).Entries; len(e) != 1 {
		t.Fatalf("entries = %+v", e)
	}
}

func TestWebhookGitHubPackageEvent(t *testing.T) {
	for _, tc := range []struct{ name, body string }{
		{"tag digest", `{"action":"published","package":{"name":"Payments","namespace":"Acme","package_type":"CONTAINER",
			"package_version":{"name":"v1","container_metadata":{"tag":{"digest":"` + digestOf("gh") + `"}}}}}`},
		{"version digest", `{"action":"published","package":{"name":"payments","owner":{"login":"acme"},"package_type":"container",
			"package_version":{"name":"` + digestOf("gh") + `"}}}`},
	} {
		t.Run(tc.name, func(t *testing.T) {
			f, ix := syncedIndex(t)
			f.refer(repoPath, digestOf("b1"), desc("gh", "record", t0))
			if code := hook(t, ix, github(tc.body), tc.body); code != http.StatusAccepted {
				t.Fatalf("code = %d", code)
			}
			if err := ix.Sync(t.Context(), repoPath); err != nil {
				t.Fatal(err)
			}
			if e := all(t, ix, Query{Object: "gh"}).Entries; len(e) != 1 {
				t.Fatalf("entries = %+v", e)
			}
		})
	}
	_, ix := syncedIndex(t)
	ignored := `{"action":"updated","package":{"name":"payments","namespace":"acme","package_type":"container","package_version":{"name":"` + digestOf("x") + `"}}}`
	if code := hook(t, ix, github(ignored), ignored); code != http.StatusAccepted || all(t, ix, Query{}).Complete != true {
		t.Fatalf("code = %d: an update was noted", code)
	}
}

func TestWebhookRefuses(t *testing.T) {
	_, ix := syncedIndex(t)
	good := `{"events":[]}`
	for _, tc := range []struct {
		name   string
		method string
		header http.Header
		body   string
		want   int
	}{
		{"method", http.MethodGet, bearer(), good, http.StatusMethodNotAllowed},
		{"too large", http.MethodPost, bearer(), strings.Repeat(" ", 600) + good, http.StatusRequestEntityTooLarge},
		{"no secret", http.MethodPost, http.Header{}, good, http.StatusUnauthorized},
		{"wrong bearer", http.MethodPost, http.Header{"Authorization": {"Bearer nope"}}, good, http.StatusUnauthorized},
		{"wrong hmac", http.MethodPost, http.Header{"X-Hub-Signature-256": {"sha256=00"}}, good, http.StatusUnauthorized},
		{"bad hmac hex", http.MethodPost, http.Header{"X-Hub-Signature-256": {"sha256=zz"}}, good, http.StatusUnauthorized},
		{"bad distribution json", http.MethodPost, bearer(), "{", http.StatusBadRequest},
		{"bad github json", http.MethodPost, github("{"), "{", http.StatusBadRequest},
	} {
		t.Run(tc.name, func(t *testing.T) {
			req := httptest.NewRequest(tc.method, "/hook", strings.NewReader(tc.body))
			req.Header = tc.header
			rec := httptest.NewRecorder()
			Webhook{Index: ix, Registry: "ghcr.io", Secret: []byte(secret), MaxBody: 512}.ServeHTTP(rec, req)
			if rec.Code != tc.want {
				t.Fatalf("code = %d, want %d", rec.Code, tc.want)
			}
		})
	}
	req := httptest.NewRequest(http.MethodPost, "/hook", strings.NewReader(good))
	req.Header = bearer()
	rec := httptest.NewRecorder()
	Webhook{Index: ix, Registry: "ghcr.io"}.ServeHTTP(rec, req)
	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("no configured secret: code = %d", rec.Code)
	}
	req = httptest.NewRequest(http.MethodPost, "/hook", errReader{})
	req.Header = bearer()
	rec = httptest.NewRecorder()
	Webhook{Index: ix, Registry: "ghcr.io", Secret: []byte(secret)}.ServeHTTP(rec, req)
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("unreadable body: code = %d", rec.Code)
	}
}

type errReader struct{}

func (errReader) Read([]byte) (int, error) { return 0, errors.New("reset") }

func TestWebhookFullIndex(t *testing.T) {
	ix := New(seed(), Options{MaxEntries: 7})
	if err := ix.Sync(t.Context(), repoPath); err != nil {
		t.Fatal(err)
	}
	n := 0
	for i := range 8 {
		body := fmt.Sprintf(`{"events":[{"action":"push","target":{"mediaType":"%s","digest":"sha256:%d","repository":"acme/payments"}}]}`, ociManifest, i)
		if hook(t, ix, bearer(), body) == http.StatusServiceUnavailable {
			n++
		}
	}
	if n != 1 {
		t.Fatalf("%d requests refused as full, want 1", n)
	}
}

// TestWebhookIgnoresBlobPushes: a distribution envelope notes manifest and
// index pushes only; blob and layer pushes leave nothing pending.
func TestWebhookIgnoresBlobPushes(t *testing.T) {
	for _, mt := range []string{"application/octet-stream", "application/vnd.oci.image.layer.v1.tar+gzip",
		"application/vnd.docker.image.rootfs.diff.tar.gzip", "application/vnd.oci.image.config.v1+json", ""} {
		_, ix := syncedIndex(t)
		body := `{"events":[{"action":"push","target":{"mediaType":"` + mt + `","digest":"` + digestOf("blob") + `","repository":"acme/payments"}}]}`
		if code := hook(t, ix, bearer(), body); code != http.StatusAccepted || !all(t, ix, Query{}).Complete {
			t.Fatalf("%q: code = %d: a blob push was noted", mt, code)
		}
	}
	for _, mt := range []string{"application/vnd.oci.image.index.v1+json", "application/vnd.docker.distribution.manifest.v2+json",
		"application/vnd.docker.distribution.manifest.list.v2+json"} {
		_, ix := syncedIndex(t)
		body := `{"events":[{"action":"push","target":{"mediaType":"` + mt + `","digest":"` + digestOf("m") + `","repository":"acme/payments"}}]}`
		if code := hook(t, ix, bearer(), body); code != http.StatusAccepted || all(t, ix, Query{}).Complete {
			t.Fatalf("%q: code = %d: a manifest push was not noted", mt, code)
		}
	}
}

func TestWebhookHarborPush(t *testing.T) {
	f, ix := syncedIndex(t)
	f.refer(repoPath, digestOf("b1"), desc("harbor", "record", t0))
	body := `{"type":"PUSH_ARTIFACT","occur_at":1,"operator":"admin","event_data":{
		"resources":[{"digest":"` + digestOf("harbor") + `","tag":"v2"},{"tag":"no-digest"}],
		"repository":{"name":"payments","namespace":"acme","repo_full_name":"acme/payments"}}}`
	if code := hook(t, ix, bearer(), body); code != http.StatusAccepted {
		t.Fatalf("code = %d", code)
	}
	if err := ix.Sync(t.Context(), repoPath); err != nil {
		t.Fatal(err)
	}
	if e := all(t, ix, Query{Object: "harbor"}).Entries; len(e) != 1 {
		t.Fatalf("entries = %+v", e)
	}
	pull := strings.Replace(body, "PUSH_ARTIFACT", "PULL_ARTIFACT", 1)
	_, ix = syncedIndex(t)
	if code := hook(t, ix, bearer(), pull); code != http.StatusAccepted || !all(t, ix, Query{}).Complete {
		t.Fatalf("code = %d: a pull was noted", code)
	}
}

func TestWebhookQuayPush(t *testing.T) {
	f, ix := syncedIndex(t)
	f.tag(repoPath, "v2", desc("quay", "bundle", t0))
	body := `{"name":"payments","repository":"acme/payments","namespace":"acme","docker_url":"quay.io/acme/payments","updated_tags":["v2"]}`
	if code := hook(t, ix, bearer(), body); code != http.StatusAccepted || all(t, ix, Query{}).Complete {
		t.Fatalf("code = %d: the push was not noted", code)
	}
	if err := ix.Sync(t.Context(), repoPath); err != nil {
		t.Fatal(err)
	}
	if e := all(t, ix, Query{Object: "quay"}).Entries; len(e) != 1 {
		t.Fatalf("entries = %+v", e)
	}

	// A tag that does not resolve is refused, so the registry retries.
	missing := `{"repository":"acme/payments","updated_tags":["gone"]}`
	if code := hook(t, ix, bearer(), missing); code != http.StatusServiceUnavailable {
		t.Fatalf("unresolvable tag: code = %d", code)
	}

	// At most MaxWebhookTags tags are resolved per notification.
	f, ix = syncedIndex(t)
	tags := make([]string, MaxWebhookTags+4)
	for i := range tags {
		tags[i] = `"v1"`
	}
	before := f.count("manifest")
	many := `{"repository":"acme/payments","updated_tags":[` + strings.Join(tags, ",") + `]}`
	if code := hook(t, ix, bearer(), many); code != http.StatusAccepted {
		t.Fatalf("code = %d", code)
	}
	if n := f.count("manifest") - before; n != MaxWebhookTags {
		t.Fatalf("%d tags resolved, want %d", n, MaxWebhookTags)
	}
}
