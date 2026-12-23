package block

import (
	"crypto/ed25519"
	"crypto/x509"
	"encoding/pem"
	"fmt"
	"slices"
	"strings"
	"testing"
)

func pubPEM(t *testing.T) string {
	t.Helper()
	pub, _, err := ed25519.GenerateKey(nil)
	if err != nil {
		t.Fatal(err)
	}
	der, err := x509.MarshalPKIXPublicKey(pub)
	if err != nil {
		t.Fatal(err)
	}
	return string(pem.EncodeToMemory(&pem.Block{Type: "PUBLIC KEY", Bytes: der}))
}

func indent(s string) string { return strings.ReplaceAll(strings.TrimSpace(s), "\n", "\n      ") }

func TestParseTrust(t *testing.T) {
	key := pubPEM(t)
	raw := `publishers:
  - identity: https://github.com/acme/blocks/.github/workflows/release.yaml@refs/heads/main
    issuer: https://token.actions.githubusercontent.com
  - key: |
      ` + indent(key) + `
catalogs:
  - name: platform
    ref: oci://ghcr.io/acme/catalogs/platform:1.0.0
    identity: ana@acme.com
    issuer: https://accounts.google.com
`
	got, err := ParseTrust([]byte(raw))
	if err != nil {
		t.Fatal(err)
	}
	if len(got.Publishers) != 2 || got.Publishers[1].Key == "" || got.Catalogs[0].Name != "platform" {
		t.Fatalf("got %+v", got)
	}
	if empty, err := ParseTrust(nil); err != nil || len(empty.Publishers)+len(empty.Catalogs) != 0 {
		t.Fatalf("empty document: %+v %v", empty, err)
	}
}

func TestParseTrustStrict(t *testing.T) {
	key := pubPEM(t)
	pub := func(n int) string {
		var b strings.Builder
		b.WriteString("publishers:\n")
		for i := range n {
			fmt.Fprintf(&b, "  - {identity: p%d@acme.com, issuer: https://accounts.google.com}\n", i)
		}
		return b.String()
	}
	cat := func(name, ref string) string {
		return "catalogs:\n  - {name: " + name + ", ref: " + ref + ", identity: ana@acme.com, issuer: https://accounts.google.com}\n"
	}
	for name, raw := range map[string]string{
		"unknown key":                  "publishers: []\nsigners: [ana]\n",
		"unknown publisher key":        "publishers:\n  - {identity: a, issuer: b, kind: x}\n",
		"33 publishers":                pub(MaxPublishers + 1),
		"bad DNS name":                 cat("Platform_1", "ghcr.io/acme/c:1"),
		"bad ref":                      cat("platform", "not a ref"),
		"duplicate catalog":            cat("platform", "ghcr.io/acme/c:1") + "  - {name: platform, ref: ghcr.io/acme/d:1, identity: a, issuer: b}\n",
		"catalog without issuer":       "catalogs:\n  - {name: platform, ref: ghcr.io/acme/c:1, identity: a}\n",
		"empty identity, no key":       "publishers:\n  - {issuer: https://accounts.google.com}\n",
		"identity without issuer":      "publishers:\n  - {identity: ana@acme.com}\n",
		"key and identity":             "publishers:\n  - identity: a\n    issuer: b\n    key: |\n      " + indent(key) + "\n",
		"key not PEM":                  "publishers:\n  - {key: abc}\n",
		"control character":            "publishers:\n  - {identity: \"a\\u0007\", issuer: b}\n",
		"overlong identity":            "publishers:\n  - {identity: " + strings.Repeat("a", 513) + ", issuer: b}\n",
		"overlong key":                 "publishers:\n  - {key: " + strings.Repeat("a", 8<<10+1) + "}\n",
		"not YAML":                     "publishers: {",
		"helm repository over http":    "helmRepositories:\n  - {url: http://charts.internal, allowPrivate: true}\n",
		"helm repository with a user":  "helmRepositories:\n  - {url: https://u:p@charts.internal}\n",
		"helm repository with no host": "helmRepositories:\n  - {url: https:///charts}\n",
		"unknown helm repository key":  "helmRepositories:\n  - {url: https://charts.internal, private: true}\n",
	} {
		t.Run(name, func(t *testing.T) {
			if _, err := ParseTrust([]byte(raw)); err == nil {
				t.Fatalf("%s: accepted", name)
			}
		})
	}
}

func TestTrustBounds(t *testing.T) {
	var tr Trust
	for i := range MaxPublishers {
		tr.Publishers = append(tr.Publishers, Publisher{Identity: fmt.Sprintf("p%d", i), Issuer: "i"})
	}
	for i := range MaxCatalogs {
		tr.Catalogs = append(tr.Catalogs, Catalog{Name: fmt.Sprintf("c%d", i), Ref: "ghcr.io/acme/c:1", Identity: "a", Issuer: "i"})
	}
	if err := tr.Validate(); err != nil {
		t.Fatalf("at the bounds: %v", err)
	}
	tr.Catalogs = append(tr.Catalogs, Catalog{Name: "over", Ref: "ghcr.io/acme/c:1", Identity: "a", Issuer: "i"})
	if err := tr.Validate(); err == nil || !strings.Contains(err.Error(), "17 catalogs") {
		t.Fatalf("17 catalogs: %v", err)
	}
	tr.Catalogs, tr.Publishers = nil, append(tr.Publishers, Publisher{Key: "x"})
	if err := tr.Validate(); err == nil || !strings.Contains(err.Error(), "33 publishers") {
		t.Fatalf("33 publishers: %v", err)
	}
}

// TestPrivateHelmAddrs: only a Helm repository listed with allowPrivate is
// dialed on an internal address, by host and port (443 by default); 17 are
// over the bound (sec-c p12 F19).
func TestPrivateHelmAddrs(t *testing.T) {
	tr := &Trust{HelmRepositories: []HelmRepository{
		{URL: "https://Charts.Internal/stable", AllowPrivate: true},
		{URL: "https://charts.internal:8443", AllowPrivate: true},
		{URL: "https://public.example"},
	}}
	if got := tr.PrivateHelmAddrs(); !slices.Equal(got, []string{"charts.internal:443", "charts.internal:8443"}) {
		t.Fatal(got)
	}
	if got := (*Trust)(nil).PrivateHelmAddrs(); got != nil {
		t.Fatal(got)
	}
	for _, bad := range []string{"https://bad host\x7f", "https://x.example/" + strings.Repeat("a", maxTrustField)} {
		if _, err := (HelmRepository{URL: bad}).addr(); err == nil || !strings.Contains(err.Error(), "is not a URL of at most") {
			t.Errorf("%.40q: %v", bad, err)
		}
	}
	for range MaxHelmRepositories {
		tr.HelmRepositories = append(tr.HelmRepositories, HelmRepository{URL: "https://x.example"})
	}
	if err := tr.Validate(); err == nil || !strings.Contains(err.Error(), "helm repositories, more than 16") {
		t.Fatal(err)
	}
}

// TestPublisherKinds: a publisher with no kinds is trusted for every kind
// but a producer package; one that lists kinds only for those.
func TestPublisherKinds(t *testing.T) {
	all := Publisher{Identity: "a", Issuer: "i"}
	if !all.Judges(KindOffering) || all.Judges(KindProducer) {
		t.Fatalf("no kinds: offering %v producer %v", all.Judges(KindOffering), all.Judges(KindProducer))
	}
	prod := Publisher{Identity: "a", Issuer: "i", Kinds: []Kind{KindProducer}}
	if !prod.Judges(KindProducer) || prod.Judges(KindOffering) {
		t.Fatalf("producer only: producer %v offering %v", prod.Judges(KindProducer), prod.Judges(KindOffering))
	}
	// An offering signer never makes a producer package trusted (sec-c
	// SEC-C-046).
	if offering := (Publisher{Identity: "a", Issuer: "i", Kinds: []Kind{KindOffering}}); offering.Judges(KindProducer) || !offering.Judges(KindOffering) {
		t.Fatal("an offering publisher judges a producer package")
	}
	got, err := ParseTrust([]byte("publishers:\n  - {identity: a, issuer: b, kinds: [producer, offering]}\n"))
	if err != nil || len(got.Publishers[0].Kinds) != 2 {
		t.Fatalf("%+v %v", got, err)
	}
	for name, raw := range map[string]string{
		"unknown kind": "publishers:\n  - {identity: a, issuer: b, kinds: [cluster]}\n",
		"too many":     "publishers:\n  - {identity: a, issuer: b, kinds: [" + strings.Repeat("offering, ", len(Kinds())) + "offering]}\n",
	} {
		if _, err := ParseTrust([]byte(raw)); err == nil || !strings.Contains(err.Error(), "kinds") {
			t.Fatalf("%s: %v", name, err)
		}
	}
}

// TestTrustedRef pins the catalog refs a trust list holds now that they parse
// with contract.ParseOCIReference rather than a regex of their own.
func TestTrustedRef(t *testing.T) {
	sha := "@sha256:" + strings.Repeat("a", 64)
	for ref, ok := range map[string]bool{
		"oci://ghcr.io/acme/catalogs/platform:1.0.0":        true,
		"localhost:5000/acme/c":                             true,
		"ghcr.io/acme/c:1.0.0" + sha:                        true,
		"ghcr.io/acme/c" + sha:                              true,
		"ghcr.io/acme/c@sha512:" + strings.Repeat("a", 128): false, // sha256 only
		"GHCR.io/acme/c":                                    false, // a trust list keeps hosts lowercase
		"ghcr.io/Acme/c":                                    false,
		"ghcr.io":                                           false,
		"https://ghcr.io/a/c":                               false,
		"ghcr.io/acme/-c":                                   false,
		"ghcr.io/acme/c:bad!":                               false,
		"ghcr.io/acme/c@sha256":                             false,
	} {
		if got := trustedRef(ref); got != ok {
			t.Errorf("trustedRef(%q) = %v, want %v", ref, got, ok)
		}
	}
}

func TestParseTrustReadsBudget(t *testing.T) {
	got, err := ParseTrust([]byte("budget: {monthly: 0, currency: EUR, mode: refuse}\n"))
	if err != nil {
		t.Fatal(err)
	}
	if b := got.Budget; b.Monthly == nil || *b.Monthly != 0 || b.Currency != "EUR" || b.Mode != "refuse" {
		t.Fatalf("got %+v", b)
	}
	if none, err := ParseTrust(nil); err != nil || none.Budget.Monthly != nil {
		t.Fatalf("no budget is no ceiling: %+v %v", none.Budget, err)
	}
}

func TestParseTrustBudgetDefaultsUSDWarn(t *testing.T) {
	got, err := ParseTrust([]byte("budget: {monthly: 5}\n"))
	if err != nil {
		t.Fatal(err)
	}
	if b := got.Budget; *b.Monthly != 5 || b.Currency != "USD" || b.Mode != "warn" {
		t.Fatalf("got %+v", b)
	}
}

func TestParseTrustRefusesUnknownBudgetMode(t *testing.T) {
	for _, raw := range []string{
		"budget: {monthly: 5, mode: block}",
		"budget: {monthly: -1}",
		"budget: {monthly: .nan}",
		"budget: {monthly: 5, currency: usd}",
		"budget: {monthly: 5, ceiling: 3}",
	} {
		if _, err := ParseTrust([]byte(raw)); err == nil || !strings.Contains(strings.ToLower(err.Error()), "budget") {
			t.Errorf("%s: %v", raw, err)
		}
	}
}
