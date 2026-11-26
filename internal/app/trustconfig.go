package app

import (
	"bytes"
	"cmp"
	"fmt"
	"os"
	"path"
	"path/filepath"
	"slices"
	"strings"

	"github.com/trianalab/pacto/v4/pkg/contract"

	"gopkg.in/yaml.v3"

	"github.com/trianalab/pacto/v4/pkg/evidence"
	"github.com/trianalab/pacto/v4/pkg/evidenceenvelope"
	"github.com/trianalab/pacto/v4/pkg/evidenceingest"
)

// trustConfigAPIVersion is the only trust-config schema this build understands.
const trustConfigAPIVersion = "pacto.dev/evidence-trust/v1"

// trustConfig is the structured, versioned trust configuration. Unlike the bare
// directory-of-*.pub mode, it can bind per-key subject and contract-repository
// allowlists (which the verification and ingestion layers already ENFORCE but the
// filename-only loader could never express).
type trustConfig struct {
	APIVersion string           `yaml:"apiVersion"`
	Keys       []trustConfigKey `yaml:"keys"`
}

type trustConfigKey struct {
	KeyID                string   `yaml:"keyId"`
	ProducerID           string   `yaml:"producerId"`
	PublicKeyFile        string   `yaml:"publicKeyFile"`
	AllowedSubjects      []string `yaml:"allowedSubjects"`
	AllowedContractRepos []string `yaml:"allowedContractRepos"`
	// AllowedObservationKinds grants the kinds this key may report; empty keeps
	// every runtime kind and withholds the provider-reported kinds
	// (ResourceProvisioned and ResourceUsage).
	AllowedObservationKinds []string `yaml:"allowedObservationKinds"`
	// AllowedProviderRepos lists the prefixes of provider-contract repositories a
	// ResourceProvisioned or ResourceUsage report may be about; empty means any provider.
	AllowedProviderRepos []string `yaml:"allowedProviderRepos"`
	// AllowedExtensionRefs lists the extension capability refs this key may
	// report CapabilityObserved for. A key that lists any is an extension
	// verifier: it reports nothing else and lists exactly
	// allowedObservationKinds: [CapabilityObserved].
	AllowedExtensionRefs []string `yaml:"allowedExtensionRefs"`
}

// loadStructuredTrustStore parses a versioned trust-config file into a
// MapTrustStore, populating each key's subject and contract-repo allowlists.
// publicKeyFile paths resolve relative to the config file's directory (a mounted
// Kubernetes Secret whose data is the config plus the .pub files just works). It
// validates the schema version, identifier grammar, duplicate/contradictory
// bindings, missing key files and malformed subject/repo patterns.
func loadStructuredTrustStore(configPath string) (evidenceenvelope.MapTrustStore, error) {
	data, err := os.ReadFile(configPath)
	if err != nil {
		return nil, err
	}
	dec := yaml.NewDecoder(bytes.NewReader(data))
	dec.KnownFields(true)
	var cfg trustConfig
	if err := dec.Decode(&cfg); err != nil {
		return nil, fmt.Errorf("trust config %q: %w", configPath, err)
	}
	if cfg.APIVersion != trustConfigAPIVersion {
		return nil, fmt.Errorf("trust config %q: unsupported apiVersion %q (want %q)", configPath, cfg.APIVersion, trustConfigAPIVersion)
	}
	if len(cfg.Keys) == 0 {
		return nil, fmt.Errorf("trust config %q: no keys configured", configPath)
	}
	dir := filepath.Dir(configPath)
	ts := evidenceenvelope.MapTrustStore{}
	pubToProducer := map[string]string{}
	for _, k := range cfg.Keys {
		entry, err := trustEntryFromConfigKey(k, dir, ts, pubToProducer)
		if err != nil {
			return nil, fmt.Errorf("trust config %q: %w", configPath, err)
		}
		ts[k.KeyID] = entry
	}
	return ts, nil
}

// trustEntryFromConfigKey validates one config key and builds its TrustEntry,
// recording its public-key/producer binding in pubToProducer for contradiction
// detection. It returns an error for a bad identifier, a duplicate key id, a
// contradictory producer binding, a missing/traversing key file, or a malformed
// subject/repo pattern.
func trustEntryFromConfigKey(k trustConfigKey, dir string, ts evidenceenvelope.MapTrustStore, pubToProducer map[string]string) (evidenceenvelope.TrustEntry, error) {
	if err := validateKeyIdent("key id", k.KeyID); err != nil {
		return evidenceenvelope.TrustEntry{}, err
	}
	if err := validateKeyIdent("producer", k.ProducerID); err != nil {
		return evidenceenvelope.TrustEntry{}, fmt.Errorf("key %q: %w", k.KeyID, err)
	}
	if _, dup := ts[k.KeyID]; dup {
		return evidenceenvelope.TrustEntry{}, fmt.Errorf("duplicate key id %q", k.KeyID)
	}
	if k.PublicKeyFile == "" {
		return evidenceenvelope.TrustEntry{}, fmt.Errorf("key %q: publicKeyFile is required", k.KeyID)
	}
	if k.PublicKeyFile != filepath.Base(k.PublicKeyFile) || strings.Contains(k.PublicKeyFile, "..") {
		return evidenceenvelope.TrustEntry{}, fmt.Errorf("key %q: publicKeyFile %q must be a bare filename in the config directory", k.KeyID, k.PublicKeyFile)
	}
	if prev, ok := pubToProducer[k.PublicKeyFile]; ok && prev != k.ProducerID {
		return evidenceenvelope.TrustEntry{}, fmt.Errorf("public key %q is bound to contradictory producers %q and %q", k.PublicKeyFile, prev, k.ProducerID)
	}
	pubToProducer[k.PublicKeyFile] = k.ProducerID
	pub, err := loadPublicKey(filepath.Join(dir, k.PublicKeyFile))
	if err != nil {
		return evidenceenvelope.TrustEntry{}, fmt.Errorf("key %q: %w", k.KeyID, err)
	}
	for _, pat := range k.AllowedSubjects {
		if _, err := path.Match(pat, ""); err != nil {
			return evidenceenvelope.TrustEntry{}, fmt.Errorf("key %q: malformed subject pattern %q: %w", k.KeyID, pat, err)
		}
	}
	if err := cmp.Or(validateContractRepos(k), validateObservationKinds(k.AllowedObservationKinds), validateProviderScope(k), validateExtensionRefs(k)); err != nil {
		return evidenceenvelope.TrustEntry{}, fmt.Errorf("key %q: %w", k.KeyID, err)
	}
	return evidenceenvelope.TrustEntry{
		PublicKey:               pub,
		ProducerID:              k.ProducerID,
		Subjects:                k.AllowedSubjects,
		ContractRepos:           k.AllowedContractRepos,
		AllowedObservationKinds: k.AllowedObservationKinds,
		ProviderRepos:           k.AllowedProviderRepos,
		ExtensionRefs:           k.AllowedExtensionRefs,
	}, nil
}

// validateContractRepos checks a key's allowedContractRepos: each entry is a
// bare registry/repo prefix, and one under pacto-inferred grants the key's
// producer its own contribution path and nothing else.
func validateContractRepos(k trustConfigKey) error {
	for _, repo := range k.AllowedContractRepos {
		if err := validateContractRepoPrefix("contract-repo", repo); err != nil {
			return err
		}
		if _, _, err := contract.ContributionGrant(repo, k.ProducerID); err != nil {
			return err
		}
	}
	return nil
}

// validateObservationKinds rejects a granted kind this build does not know, so a
// typo never silently grants nothing.
func validateObservationKinds(kinds []string) error {
	for _, k := range kinds {
		if !evidence.ObservationKind(k).Known() {
			return fmt.Errorf("unknown observation kind %q in allowedObservationKinds", k)
		}
	}
	return nil
}

// registryWithPort reports whether p, a prefix with no "/", is a registry host
// and port (localhost:5001, registry.example.com:5000) rather than a tagged
// repository (postgresql:16): the host is localhost or holds a ".", as a
// registry does in an OCI reference.
func registryWithPort(p string) bool {
	host, port, _ := strings.Cut(p, ":")
	digits := port != "" && strings.Trim(port, "0123456789") == ""
	return digits && (host == "localhost" || strings.Contains(host, "."))
}

// validateProviderScope checks a key's allowedProviderRepos: each entry is a
// bare, lowercase registry/repo path with no empty segment and no tag (a tagged
// prefix could never match, because the declared ref's tag is dropped before
// matching; a registry port before the first "/", or a bare registry host and
// port, stays valid) and never under pacto-inferred, and a scope
// requires a provider-scoped kind to be granted, so it can never silently grant
// nothing.
func validateProviderScope(k trustConfigKey) error {
	for _, p := range k.AllowedProviderRepos {
		if err := validateContractRepoPrefix("allowedProviderRepos", p); err != nil {
			return err
		}
		if i := strings.LastIndex(p, "/"); strings.Contains(p[i+1:], ":") && (i >= 0 || !registryWithPort(p)) {
			return fmt.Errorf("allowedProviderRepos entry %q must not carry a tag", p)
		}
		// A repository is lowercase and has no empty path segment, so an
		// uppercase prefix or one with a trailing or doubled "/" could never match.
		if p != strings.ToLower(p) || slices.Contains(strings.Split(p, "/"), "") {
			return fmt.Errorf("allowedProviderRepos entry %q must be a lowercase repository path with no empty segment", p)
		}
		if slices.Contains(strings.Split(p, "/")[1:], contract.InferredRepository) {
			return fmt.Errorf("allowedProviderRepos entry %q names %s: an inferred contract never anchors provisioning or usage evidence; claim the external first", p, contract.InferredRepository)
		}
	}
	if len(k.AllowedProviderRepos) > 0 && !slices.ContainsFunc(evidenceingest.ProviderScopedKinds(), func(kind evidence.ObservationKind) bool {
		return slices.Contains(k.AllowedObservationKinds, string(kind))
	}) {
		return fmt.Errorf("allowedProviderRepos scopes provisioning and usage reports, so allowedObservationKinds must list ResourceProvisioned or ResourceUsage")
	}
	return nil
}

// validateExtensionRefs checks a key's allowedExtensionRefs: each entry is a
// namespaced extension capability ref listed once, and a key that lists any is
// an extension verifier, so its only granted kind is CapabilityObserved (an
// empty kinds list would mean every runtime kind).
func validateExtensionRefs(k trustConfigKey) error {
	for i, ref := range k.AllowedExtensionRefs {
		if !contract.NamespacedRef(ref) {
			return fmt.Errorf("allowedExtensionRefs entry %q is not a namespaced extension capability ref (example.com/name)", ref)
		}
		if slices.Contains(k.AllowedExtensionRefs[:i], ref) {
			return fmt.Errorf("allowedExtensionRefs entry %q is listed twice", ref)
		}
	}
	if len(k.AllowedExtensionRefs) > 0 && !slices.Equal(k.AllowedObservationKinds, []string{string(evidence.CapabilityObserved)}) {
		return fmt.Errorf("allowedExtensionRefs grants extension reports only, so an extension verifier key lists allowedObservationKinds: [CapabilityObserved]")
	}
	return nil
}

// validateContractRepoPrefix rejects a malformed repository allowlist prefix
// (what names the list): it must be a bare registry/repo path (no scheme, no
// digest, no whitespace).
func validateContractRepoPrefix(what, prefix string) error {
	switch {
	case prefix == "":
		return fmt.Errorf("%s prefix must not be empty", what)
	case strings.ContainsAny(prefix, " \t\n"):
		return fmt.Errorf("%s prefix %q must not contain whitespace", what, prefix)
	case strings.Contains(prefix, contract.OCIScheme), strings.Contains(prefix, "@"):
		return fmt.Errorf("%s prefix %q must be a bare registry/repo path (no scheme or digest)", what, prefix)
	}
	return nil
}

// ManagedTrustFile is the trust config file of the --trust-managed directory:
// the keys Pacto itself issues, such as its provider adapter's.
const ManagedTrustFile = "trust.yaml"

// mergeManagedTrust adds the keys of the structured trust config
// dir/ManagedTrustFile to ts, refusing a key id ts already holds: the person's
// trust and Pacto's managed trust never bind one key id twice.
func mergeManagedTrust(ts evidenceenvelope.MapTrustStore, dir string) error {
	managed, err := loadStructuredTrustStore(filepath.Join(dir, ManagedTrustFile))
	if err != nil {
		return err
	}
	for id, e := range managed {
		if _, dup := ts[id]; dup {
			return fmt.Errorf("key id %q is in both --trust and --trust-managed", id)
		}
		ts[id] = e
	}
	return nil
}
