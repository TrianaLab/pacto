package block

import (
	"bytes"
	"cmp"
	"encoding/pem"
	"errors"
	"fmt"
	"io"
	"net"
	"net/url"
	"slices"
	"strings"
	"unicode"

	"gopkg.in/yaml.v3"

	"github.com/trianalab/pacto/v5/pkg/contract"
	"github.com/trianalab/pacto/v5/pkg/k8sname"
	"github.com/trianalab/pacto/v5/pkg/words"
)

// The bounds of a trust list, charged before anything reads it.
const (
	MaxPublishers = 32
	MaxCatalogs   = 16
	// MaxHelmRepositories bounds blocks.helmRepositories.
	MaxHelmRepositories = 16
	// maxTrustField caps an identity, issuer, name or ref; maxTrustKey a
	// PEM public key.
	maxTrustField = 512
	maxTrustKey   = 8 << 10
)

// Publisher is one publisher an installation trusts: a keyless identity
// with its OIDC issuer, or a PEM public key. Kinds, when set, are the only
// block kinds it is trusted for; Attests the kinds whose conformance it
// may attest (adapter only).
type Publisher struct {
	Identity string `json:"identity,omitempty" yaml:"identity,omitempty"`
	Issuer   string `json:"issuer,omitempty" yaml:"issuer,omitempty"`
	Key      string `json:"key,omitempty" yaml:"key,omitempty"`
	Kinds    []Kind `json:"kinds,omitempty" yaml:"kinds,omitempty"`
	Attests  []Kind `json:"attests,omitempty" yaml:"attests,omitempty"`
}

// namedOnly are the kinds a publisher is trusted for only when it names
// them: a producer package runs controllers in the cluster, an interface
// is the core every adapter is held to and an adapter decides what a
// portable consumer gets.
var namedOnly = []Kind{KindProducer, KindInterface, KindAdapter}

// Judges reports whether p is trusted for a block of kind k: one of the
// kinds it lists, or, when it lists none, every kind but those it must
// name (producer, interface and adapter).
func (p Publisher) Judges(k Kind) bool {
	if len(p.Kinds) == 0 {
		return !slices.Contains(namedOnly, k)
	}
	return slices.Contains(p.Kinds, k)
}

// AttestsFor reports whether p may attest the conformance of a block of
// kind k: only a publisher that lists k in attests does, so trust to
// publish an adapter never lets its publisher vouch for it.
func (p Publisher) AttestsFor(k Kind) bool { return slices.Contains(p.Attests, k) }

// Catalog is one catalog an installation reads: its name, its OCI
// reference and the keyless identity and issuer its signature must carry.
// A catalog is a list, never an authority: each entry is still judged by
// the publishers.
type Catalog struct {
	Name     string `json:"name" yaml:"name"`
	Ref      string `json:"ref" yaml:"ref"`
	Identity string `json:"identity" yaml:"identity"`
	Issuer   string `json:"issuer" yaml:"issuer"`
}

// HelmRepository is one Helm https repository a person lists for a
// producer import, the same shape as a gate provider: its URL and
// whether the import may dial it on a loopback, private or link-local
// address (an internal chart repository). Without allowPrivate, or for any
// repository it does not list, such an address is refused at dial time.
type HelmRepository struct {
	URL          string `json:"url" yaml:"url"`
	AllowPrivate bool   `json:"allowPrivate,omitempty" yaml:"allowPrivate,omitempty"`
}

// addr is the host:port r names (port 443 when it names none): an https
// URL with a host and no user, query or fragment.
func (r HelmRepository) addr() (string, error) {
	u, err := url.Parse(r.URL)
	switch {
	case err != nil || len(r.URL) > maxTrustField:
		return "", fmt.Errorf("url %q is not a URL of at most %s", r.URL, words.Count(maxTrustField, "byte", "bytes"))
	case u.Scheme != "https" || u.Hostname() == "" || u.User != nil || u.RawQuery != "" || u.Fragment != "":
		return "", fmt.Errorf("url %q is not an https URL with a host and no user, query or fragment", r.URL)
	}
	return net.JoinHostPort(strings.ToLower(u.Hostname()), cmp.Or(u.Port(), "443")), nil
}

// PrivateHelmAddrs are the host:port pairs of the Helm repositories t
// lists with allowPrivate: the only ones a producer import dials on an
// internal address. None for a nil trust list.
func (t *Trust) PrivateHelmAddrs() []string {
	if t == nil {
		return nil
	}
	var out []string
	for _, r := range t.HelmRepositories {
		if a, err := r.addr(); err == nil && r.AllowPrivate {
			out = append(out, a)
		}
	}
	return out
}

// Budget is the installation's monthly ceiling (the chart's budget values):
// Monthly nil is no ceiling. With a ceiling, Currency defaults to USD and
// Mode to warn (a person confirms a plan past it; refuse holds it for
// everyone). Only a person changes it.
type Budget struct {
	Monthly  *float64 `json:"monthly,omitempty" yaml:"monthly,omitempty"`
	Currency string   `json:"currency,omitempty" yaml:"currency,omitempty"`
	Mode     string   `json:"mode,omitempty" yaml:"mode,omitempty"`
}

// The budget modes.
const (
	BudgetWarn   = "warn"
	BudgetRefuse = "refuse"
)

func (b Budget) validate() error {
	switch {
	case b.Monthly != nil && !(*b.Monthly >= 0): // !(>=) also refuses NaN
		return fmt.Errorf("budget: monthly %v is not a number of at least 0", *b.Monthly)
	case b.Currency != "" && !isCurrency(b.Currency):
		return fmt.Errorf("budget: currency %q is not an ISO 4217 code such as USD", b.Currency)
	case b.Mode != "" && b.Mode != BudgetWarn && b.Mode != BudgetRefuse:
		return fmt.Errorf("budget: mode %q is not warn or refuse", b.Mode)
	}
	return nil
}

func isCurrency(s string) bool {
	return len(s) == 3 && !strings.ContainsFunc(s, func(r rune) bool { return r < 'A' || r > 'Z' })
}

// ParseTrust reads a trust list (the chart's blocks values, the operator's
// blocks.yaml, --trust-file): strict, so an unknown key is refused, and
// bounded. An empty document is an empty list, which trusts nobody.
func ParseTrust(raw []byte) (Trust, error) {
	var t Trust
	dec := yaml.NewDecoder(bytes.NewReader(raw))
	dec.KnownFields(true)
	if err := dec.Decode(&t); err != nil && !errors.Is(err, io.EOF) {
		return Trust{}, fmt.Errorf("trust list: %w", err)
	}
	if err := t.Validate(); err != nil {
		return Trust{}, err
	}
	if t.Budget.Monthly != nil {
		t.Budget.Currency = cmp.Or(t.Budget.Currency, "USD")
		t.Budget.Mode = cmp.Or(t.Budget.Mode, BudgetWarn)
	}
	return t, nil
}

// Validate refuses a trust list past its bounds or with an entry nobody
// could judge by: a publisher with neither a keyless identity and issuer
// nor a PEM public key (or with both), a catalog without a DNS-label name,
// an OCI reference, an identity and an issuer, or a name twice.
func (t Trust) Validate() error {
	if len(t.Publishers) > MaxPublishers {
		return fmt.Errorf("trust list: %s, more than %d", words.Count(len(t.Publishers), "publisher", "publishers"), MaxPublishers)
	}
	if len(t.Catalogs) > MaxCatalogs {
		return fmt.Errorf("trust list: %s, more than %d", words.Count(len(t.Catalogs), "catalog", "catalogs"), MaxCatalogs)
	}
	if len(t.HelmRepositories) > MaxHelmRepositories {
		return fmt.Errorf("trust list: %d helm repositories, more than %d", len(t.HelmRepositories), MaxHelmRepositories)
	}
	for i, h := range t.HelmRepositories {
		if _, err := h.addr(); err != nil {
			return fmt.Errorf("trust list: helmRepositories[%d]: %w", i, err)
		}
	}
	if err := t.Budget.validate(); err != nil {
		return fmt.Errorf("trust list: %w", err)
	}
	if err := t.Sources.validate(); err != nil {
		return fmt.Errorf("trust list: %w", err)
	}
	for i, p := range t.Publishers {
		if err := p.validate(); err != nil {
			return fmt.Errorf("trust list: publishers[%d]: %w", i, err)
		}
	}
	seen := map[string]bool{}
	for i, c := range t.Catalogs {
		if err := c.validate(); err != nil {
			return fmt.Errorf("trust list: catalogs[%d]: %w", i, err)
		}
		if seen[c.Name] {
			return fmt.Errorf("trust list: catalogs[%d]: name %q is listed twice", i, c.Name)
		}
		seen[c.Name] = true
	}
	return nil
}

func (p Publisher) validate() error {
	keyless := p.Identity != "" || p.Issuer != ""
	known := Kinds()
	if len(p.Kinds) > len(known) {
		return fmt.Errorf("kinds: %d listed, more than the %d block kinds", len(p.Kinds), len(known))
	}
	for _, k := range p.Kinds {
		if !slices.ContainsFunc(known, func(s KindSpec) bool { return s.Kind == k }) {
			return fmt.Errorf("kinds: %q is not a block kind", k)
		}
	}
	for _, k := range p.Attests {
		if k != KindAdapter {
			return fmt.Errorf("attests: %q is not adapter, the one kind a conformance proof is attested for", k)
		}
	}
	switch {
	case keyless && p.Key != "":
		return errors.New("names both a keyless identity and a key: give one")
	case p.Key != "":
		if len(p.Key) > maxTrustKey {
			return fmt.Errorf("key is longer than %s", words.Count(maxTrustKey, "byte", "bytes"))
		}
		if b, _ := pem.Decode([]byte(p.Key)); b == nil || b.Type != "PUBLIC KEY" {
			return errors.New("key is not a PEM public key")
		}
		return nil
	case p.Identity == "" || p.Issuer == "":
		return errors.New("needs an identity and its issuer, or a key")
	}
	return fields(map[string]string{"identity": p.Identity, "issuer": p.Issuer})
}

func (c Catalog) validate() error {
	if err := fields(map[string]string{"name": c.Name, "ref": c.Ref, "identity": c.Identity, "issuer": c.Issuer}); err != nil {
		return err
	}
	if !k8sname.Label(c.Name) {
		return fmt.Errorf("name %q is not a DNS label", c.Name)
	}
	if !trustedRef(c.Ref) {
		return fmt.Errorf("ref %q is not an OCI reference", c.Ref)
	}
	return nil
}

// trustedRef reports whether ref names a catalog a trust list can hold: an
// OCI reference with a lowercase registry, pinned by sha256 if pinned at all.
func trustedRef(ref string) bool {
	r, err := contract.ParseOCIReference(contract.TrimOCIScheme(ref))
	return err == nil && r.Registry == strings.ToLower(r.Registry) && (r.Digest == "" || r.RequireDigest() == nil)
}

// fields refuses an empty, overlong or control-character value.
func fields(m map[string]string) error {
	for _, k := range []string{"name", "ref", "identity", "issuer"} {
		v, ok := m[k]
		switch {
		case !ok:
		case v == "":
			return fmt.Errorf("%s is empty", k)
		case len(v) > maxTrustField:
			return fmt.Errorf("%s is longer than %s", k, words.Count(maxTrustField, "byte", "bytes"))
		case strings.ContainsFunc(v, unicode.IsControl):
			return fmt.Errorf("%s holds a control character", k)
		}
	}
	return nil
}
