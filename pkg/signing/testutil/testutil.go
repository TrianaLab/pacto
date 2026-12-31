// Package testutil is a private Sigstore for tests: a certificate authority
// behind a Fulcio API, a timestamp authority and the trusted root that names
// both, so keyless signing runs end to end without the network.
//
// Experimental: not covered by semantic versioning. This API may change in a
// minor release.
package testutil

import (
	"crypto"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/asn1"
	"encoding/base64"
	"encoding/json"
	"encoding/pem"
	"hash/fnv"
	"io"
	"math/big"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strconv"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/digitorus/timestamp"
	"github.com/sigstore/sigstore-go/pkg/root"
	"github.com/sigstore/sigstore-go/pkg/testing/ca"
	"github.com/sigstore/sigstore/pkg/cryptoutils"
)

// Sigstore is a private Sigstore deployment.
type Sigstore struct {
	// Fulcio and TSA are the base URL of the Fulcio API and the URL of the
	// timestamp authority.
	Fulcio, TSA string
	// Root is the trusted root naming both; RootJSON is its trusted_root.json.
	Root     *root.TrustedRoot
	RootJSON []byte
	// Person, when set before the first request, verifies the token of a
	// person (a subject that is no URL, no source repository) as Fulcio
	// verifies an interactive login, and names the email and issuer the
	// certificate carries: a token it refuses gets no certificate. Unset, the
	// fake Fulcio issues for any token's "sub", verified or not.
	Person func(token string) (email, issuer string, err error)
	// skew is added to the time Fulcio issues and the timestamp authority
	// signs.
	skew atomic.Int64
}

// DefaultLifetime is how long the certificate authorities New starts stay
// valid: a whole local eval run keeps one Sigstore up for hours.
const DefaultLifetime = 24 * time.Hour

// Advance moves the Sigstore's clock on by d: Fulcio issues its short-lived
// certificates and the timestamp authority signs at the moved time, so
// records signed one after the other get distinct signing times (it counts
// seconds) and a test can sign hours into a Sigstore's life without waiting.
func (s *Sigstore) Advance(d time.Duration) { s.skew.Add(int64(d)) }

// now is the Sigstore's clock: the wall clock moved on by Advance.
func (s *Sigstore) now() time.Time { return time.Now().Add(time.Duration(s.skew.Load())) }

// Token is an OIDC token the fake Fulcio issues a certificate for: identity
// (a URI SAN for a URL such as a GitHub workflow, else an email SAN) from
// issuer. Fulcio would check its signature; this one
// does not.
func Token(identity, issuer string) string {
	return TokenWith(map[string]string{"sub": identity, "iss": issuer})
}

// TokenWith is a token carrying claims. The fake Fulcio issues for "sub", so
// a test sets it to the identity the other claims map to.
func TokenWith(claims map[string]string) string {
	raw, _ := json.Marshal(claims)
	return "e30." + base64.RawURLEncoding.EncodeToString(raw) + ".sig"
}

// githubIssuer is the issuer of GitHub Actions OIDC tokens.
const githubIssuer = "https://token.actions.githubusercontent.com"

// CIToken is an OIDC token of a CI workload: the fake Fulcio issues a
// certificate whose URI SAN is subjectURI and whose extensions attest issuer,
// the source repository and its ref, as Fulcio does for GitHub Actions. With
// no repository it is any workload identity: a URI SAN, no source extensions.
// From GitHub's issuer the token carries the claims GitHub writes: repository
// in its owner/repo form (a URL is trimmed to it) and job_workflow_ref, the
// workflow subjectURI names.
func CIToken(subjectURI, issuer, repository, ref string) string {
	claims := map[string]string{"sub": subjectURI, "iss": issuer, "repository": repository, "ref": ref}
	withRepositoryIDs(claims, issuer, repository)
	if issuer == githubIssuer {
		claims["repository"] = strings.TrimPrefix(repository, "https://github.com/")
		claims["job_workflow_ref"] = strings.TrimPrefix(subjectURI, "https://github.com/")
	}
	return TokenWith(claims)
}

// withRepositoryIDs adds to claims the immutable ids a forge's token
// carries for repository and its owner (GitHub's repository_id and
// repository_owner_id): RepositoryID and OwnerID, so every CI certificate
// the fake Fulcio issues attests them as Fulcio does. No repository, none.
func withRepositoryIDs(claims map[string]string, issuer, repository string) {
	if repository == "" {
		return
	}
	url := sourceRepository(issuer, repository)
	claims["repository_id"], claims["repository_owner_id"] = RepositoryID(url), OwnerID(url)
}

// RepositoryID is the id the fake forge gives the source repository at url
// (https://github.com/acme/shop): a number its whole lower-cased path
// fixes, so one repository keeps its id from run to run. A test that
// recreates a repository under the same name issues a token with another
// repository_id (TokenWith).
func RepositoryID(url string) string { return idOf(repositoryPath(url)) }

// OwnerID is the id the fake forge gives the owner (organization) of the
// source repository at url: a number its lower-cased owner segment fixes.
// The kind scenarios' declare.sourceOwnerId is OwnerID of acme, 1174237615.
func OwnerID(url string) string {
	owner, _, _ := strings.Cut(repositoryPath(url), "/")
	return idOf(owner)
}

// repositoryPath is url with its scheme and host cut, lower-cased.
func repositoryPath(url string) string {
	_, rest, ok := strings.Cut(url, "://")
	if !ok {
		rest = url
	}
	_, p, _ := strings.Cut(rest, "/")
	return strings.ToLower(strings.Trim(p, "/"))
}

// idOf is the decimal FNV-1a hash of s.
func idOf(s string) string {
	h := fnv.New32a()
	_, _ = h.Write([]byte(s))
	return strconv.FormatUint(uint64(h.Sum32()), 10)
}

// sourceRepository is the source repository URI Fulcio attests for a token's
// repository claim: GitHub's owner/repo form becomes its github.com URL.
func sourceRepository(issuer, repository string) string {
	if issuer == githubIssuer && repository != "" && !strings.Contains(repository, "://") {
		return "https://github.com/" + repository
	}
	return repository
}

// CITokenAt is CIToken whose certificate also attests the source commit, as
// Fulcio does for a GitHub Actions run (OID 1.3.6.1.4.1.57264.1.13).
func CITokenAt(subjectURI, issuer, repository, ref, commit string) string {
	claims := map[string]string{"sub": subjectURI, "iss": issuer, "repository": repository, "ref": ref, "commit": commit}
	withRepositoryIDs(claims, issuer, repository)
	if issuer == githubIssuer {
		claims["repository"] = strings.TrimPrefix(repository, "https://github.com/")
		claims["job_workflow_ref"] = strings.TrimPrefix(subjectURI, "https://github.com/")
	}
	return TokenWith(claims)
}

// Fulcio's certificate extensions a CI leaf carries: the issuer (v2), the
// source repository URI and its ref, each a DER UTF8String.
var (
	oidIssuerV2      = asn1.ObjectIdentifier{1, 3, 6, 1, 4, 1, 57264, 1, 8}
	oidSourceRepo    = asn1.ObjectIdentifier{1, 3, 6, 1, 4, 1, 57264, 1, 12}
	oidSourceRepoRef = asn1.ObjectIdentifier{1, 3, 6, 1, 4, 1, 57264, 1, 14}
	oidSourceCommit  = asn1.ObjectIdentifier{1, 3, 6, 1, 4, 1, 57264, 1, 13}
	oidSourceRepoID  = asn1.ObjectIdentifier{1, 3, 6, 1, 4, 1, 57264, 1, 15}
	oidSourceOwnerID = asn1.ObjectIdentifier{1, 3, 6, 1, 4, 1, 57264, 1, 17}
	oidBuildSigner   = asn1.ObjectIdentifier{1, 3, 6, 1, 4, 1, 57264, 1, 9}
	oidBuildTrigger  = asn1.ObjectIdentifier{1, 3, 6, 1, 4, 1, 57264, 1, 20}
)

// sourceIDs are the immutable ids a CI leaf attests: the source repository
// and its owner (Fulcio's SourceRepositoryIdentifier and
// SourceRepositoryOwnerIdentifier).
type sourceIDs struct{ repository, owner string }

// ciLeaf is the certificate Fulcio issues a CI workload: a URI SAN and the
// extensions sigstore-go reads into certificate.Extensions.
func ciLeaf(now time.Time, subject, issuer, repository, ref, commit string, ids sourceIDs, pub crypto.PublicKey, parent *x509.Certificate, parentKey crypto.Signer) (*x509.Certificate, error) {
	san, err := url.Parse(subject)
	if err != nil {
		return nil, err
	}
	ext := func(id asn1.ObjectIdentifier, v string) pkix.Extension {
		der, _ := asn1.MarshalWithParams(v, "utf8")
		return pkix.Extension{Id: id, Value: der}
	}
	tmpl := &x509.Certificate{
		SerialNumber: big.NewInt(1), URIs: []*url.URL{san},
		NotBefore: now.Add(-time.Minute), NotAfter: now.Add(9 * time.Minute),
		KeyUsage: x509.KeyUsageDigitalSignature, ExtKeyUsage: []x509.ExtKeyUsage{x509.ExtKeyUsageCodeSigning},
		ExtraExtensions: []pkix.Extension{ext(oidIssuerV2, issuer)},
	}
	if repository != "" {
		// The workflow that signed is the SAN, as Fulcio attests a GitHub
		// run's job_workflow_ref. ponytail: every run is a push; a test of
		// another trigger builds the signature itself.
		tmpl.ExtraExtensions = append(tmpl.ExtraExtensions, ext(oidSourceRepo, repository), ext(oidSourceRepoRef, ref),
			ext(oidBuildSigner, subject), ext(oidBuildTrigger, "push"))
	}
	if commit != "" {
		tmpl.ExtraExtensions = append(tmpl.ExtraExtensions, ext(oidSourceCommit, commit))
	}
	if ids.repository != "" {
		tmpl.ExtraExtensions = append(tmpl.ExtraExtensions, ext(oidSourceRepoID, ids.repository))
	}
	if ids.owner != "" {
		tmpl.ExtraExtensions = append(tmpl.ExtraExtensions, ext(oidSourceOwnerID, ids.owner))
	}
	der, err := x509.CreateCertificate(rand.Reader, tmpl, parent, pub, parentKey)
	if err != nil {
		return nil, err
	}
	return x509.ParseCertificate(der)
}

// New starts a private Sigstore that lives as long as t, its certificate
// authorities valid for DefaultLifetime.
func New(t testing.TB) *Sigstore { return NewWithLifetime(t, DefaultLifetime) }

// NewWithLifetime starts a private Sigstore whose root, Fulcio intermediate
// and timestamp authority stay valid for lifetime. Fulcio's leaves stay
// short-lived, issued per signing as the real Fulcio issues them.
// sigstore-go's test CA gives its intermediates two hours, too short for a
// Sigstore a local eval run keeps serving.
func NewWithLifetime(t testing.TB, lifetime time.Duration) *Sigstore {
	t.Helper()
	s := &Sigstore{}
	rootCert, rootKey, err := caCert("sigstore", 0, lifetime, nil, nil)
	must(t, err)
	inter, interKey, err := caCert("sigstore-intermediate", x509.ExtKeyUsageCodeSigning, lifetime, rootCert, rootKey)
	must(t, err)
	tsaInter, tsaInterKey, err := caCert("sigstore-tsa-intermediate", x509.ExtKeyUsageTimeStamping, lifetime, rootCert, rootKey)
	must(t, err)
	tsaKey, _ := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	tsaLeaf, err := tsaLeafCert(tsaKey, tsaInter, tsaInterKey)
	must(t, err)

	fulcio := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var claims struct {
			Sub, Iss, Repository, Ref, Commit string
			RepositoryID                      string `json:"repository_id"`
			RepositoryOwnerID                 string `json:"repository_owner_id"`
		}
		token := strings.TrimPrefix(r.Header.Get("Authorization"), "Bearer ")
		parts := strings.Split(token, ".")
		raw, _ := base64.RawURLEncoding.DecodeString(parts[min(1, len(parts)-1)])
		var req struct {
			PublicKeyRequest struct {
				PublicKey struct{ Content string } `json:"publicKey"`
			} `json:"publicKeyRequest"`
		}
		body, _ := io.ReadAll(r.Body)
		if json.Unmarshal(raw, &claims) != nil || json.Unmarshal(body, &req) != nil {
			http.Error(w, "bad request", http.StatusBadRequest)
			return
		}
		if s.Person != nil && claims.Repository == "" && !strings.Contains(claims.Sub, "://") {
			email, iss, err := s.Person(token)
			if err != nil {
				http.Error(w, "the token is no verified login: "+err.Error(), http.StatusUnauthorized)
				return
			}
			claims.Sub, claims.Iss = email, iss
		}
		pub, err := cryptoutils.UnmarshalPEMToPublicKey([]byte(req.PublicKeyRequest.PublicKey.Content))
		if err != nil {
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}
		leaf, err := leafCert(s.now(), claims.Sub, claims.Iss, sourceRepository(claims.Iss, claims.Repository), claims.Ref, claims.Commit,
			sourceIDs{claims.RepositoryID, claims.RepositoryOwnerID}, pub, inter, interKey)
		if err != nil {
			http.Error(w, err.Error(), http.StatusInternalServerError)
			return
		}
		chain := []string{pemOf(leaf.Raw), pemOf(inter.Raw)}
		_ = json.NewEncoder(w).Encode(map[string]any{"signedCertificateEmbeddedSct": map[string]any{"chain": map[string]any{"certificates": chain}}})
	}))
	t.Cleanup(fulcio.Close)

	tsa := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		req, err := timestamp.ParseRequest(body)
		if err != nil {
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}
		ts := timestamp.Timestamp{HashAlgorithm: req.HashAlgorithm, HashedMessage: req.HashedMessage, Time: s.now(),
			Policy: asn1.ObjectIdentifier{1, 3, 6, 1, 4, 1, 57264, 2}, ExtraExtensions: req.Extensions}
		resp, err := ts.CreateResponseWithOpts(tsaLeaf, tsaKey, crypto.SHA256)
		if err != nil {
			http.Error(w, err.Error(), http.StatusInternalServerError)
			return
		}
		w.Header().Set("Content-Type", "application/timestamp-reply")
		_, _ = w.Write(resp)
	}))
	t.Cleanup(tsa.Close)

	start := time.Now().Add(-5 * time.Hour)
	tr, err := root.NewTrustedRoot(root.TrustedRootMediaType01,
		[]root.CertificateAuthority{&root.FulcioCertificateAuthority{Root: rootCert, Intermediates: []*x509.Certificate{inter},
			ValidityPeriodStart: start, URI: fulcio.URL}},
		nil,
		[]root.TimestampingAuthority{&root.SigstoreTimestampingAuthority{Root: rootCert, Intermediates: []*x509.Certificate{tsaInter},
			Leaf: tsaLeaf, ValidityPeriodStart: start, URI: tsa.URL}},
		nil)
	must(t, err)
	js, err := tr.MarshalJSON()
	must(t, err)
	s.Fulcio, s.TSA, s.Root, s.RootJSON = fulcio.URL, tsa.URL+"/api/v1/timestamp", tr, js
	return s
}

// leafCert is the certificate Fulcio issues for sub from iss: a CI leaf (a
// URI SAN and the source extensions) when sub is a URL or a repository is
// named, as Fulcio issues for a GitHub workflow, else an email SAN.
func leafCert(now time.Time, sub, iss, repository, ref, commit string, ids sourceIDs, pub crypto.PublicKey, parent *x509.Certificate, parentKey crypto.Signer) (*x509.Certificate, error) {
	if repository == "" && !strings.Contains(sub, "://") {
		return ca.GenerateLeafCert(sub, iss, now.Add(-time.Minute), signerOf{pub}, parent, parentKey)
	}
	return ciLeaf(now, sub, iss, repository, ref, commit, ids, pub, parent, parentKey)
}

// caCert is a certificate authority valid for lifetime: a self-signed root
// when parent is nil, else an intermediate limited to eku that signs only
// leaves (path length zero), as Fulcio's and the TSA's are.
func caCert(cn string, eku x509.ExtKeyUsage, lifetime time.Duration, parent *x509.Certificate, parentKey crypto.Signer) (*x509.Certificate, *ecdsa.PrivateKey, error) {
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		return nil, nil, err
	}
	serial, err := rand.Int(rand.Reader, new(big.Int).Lsh(big.NewInt(1), 127))
	if err != nil {
		return nil, nil, err
	}
	tmpl := &x509.Certificate{
		SerialNumber: serial, Subject: pkix.Name{CommonName: cn, Organization: []string{"sigstore.dev"}},
		NotBefore: time.Now().Add(-5 * time.Minute), NotAfter: time.Now().Add(lifetime),
		KeyUsage: x509.KeyUsageCertSign | x509.KeyUsageCRLSign, BasicConstraintsValid: true, IsCA: true,
	}
	if parent == nil {
		parent, parentKey = tmpl, key
	} else {
		tmpl.ExtKeyUsage, tmpl.MaxPathLenZero = []x509.ExtKeyUsage{eku}, true
	}
	der, err := x509.CreateCertificate(rand.Reader, tmpl, parent, &key.PublicKey, parentKey)
	if err != nil {
		return nil, nil, err
	}
	cert, err := x509.ParseCertificate(der)
	return cert, key, err
}

// tsaLeafCert is the timestamp authority's certificate, valid until its
// intermediate expires: the trusted root names this leaf, so unlike Fulcio's
// it cannot be issued per signing, and sigstore-go's test CA issues one for
// ten minutes, so a Sigstore a kind scenario keeps running would stop dating
// signatures halfway through it.
func tsaLeafCert(key *ecdsa.PrivateKey, parent *x509.Certificate, parentKey crypto.Signer) (*x509.Certificate, error) {
	eku, err := asn1.Marshal([]asn1.ObjectIdentifier{{1, 3, 6, 1, 5, 5, 7, 3, 8}}) // id-kp-timeStamping
	if err != nil {
		return nil, err
	}
	tmpl := &x509.Certificate{
		SerialNumber: big.NewInt(1), NotBefore: time.Now().Add(-5 * time.Minute), NotAfter: parent.NotAfter,
		KeyUsage: x509.KeyUsageDigitalSignature, ExtKeyUsage: []x509.ExtKeyUsage{x509.ExtKeyUsageTimeStamping},
		// RFC 3161 wants the extended key usage critical.
		ExtraExtensions: []pkix.Extension{{Id: asn1.ObjectIdentifier{2, 5, 29, 37}, Critical: true, Value: eku}},
	}
	der, err := x509.CreateCertificate(rand.Reader, tmpl, parent, &key.PublicKey, parentKey)
	if err != nil {
		return nil, err
	}
	return x509.ParseCertificate(der)
}

// signerOf hands ca.GenerateLeafCert a public key: it only calls Public.
type signerOf struct{ pub crypto.PublicKey }

func (s signerOf) Public() crypto.PublicKey                                { return s.pub }
func (signerOf) Sign(io.Reader, []byte, crypto.SignerOpts) ([]byte, error) { return nil, nil }

func pemOf(der []byte) string {
	return string(pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: der}))
}

func must(t testing.TB, err error) {
	t.Helper()
	if err != nil {
		t.Fatal(err)
	}
}
