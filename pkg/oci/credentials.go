package oci

import (
	"encoding/base64"
	"encoding/json"
	"fmt"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"

	"github.com/google/go-containerregistry/pkg/authn"
)

// CredentialOptions holds explicit credentials provided via CLI flags or env vars.
type CredentialOptions struct {
	Username string
	Password string
	Token    string
	// SkipCloud leaves out the Google, ECR and ACR workload-identity sources.
	// Cluster-side processes set it; they reach the cloud sources only through
	// CloudKeychain behind their installation prefixes.
	SkipCloud bool
}

// EnvCredentialOptions reads the registry credentials Pacto takes from the
// environment. It is the ONE definition of those variable names, shared by the
// CLI root and the Evidence Server, so a process cannot end up reaching a
// registry under a different credential policy than `pacto pull` would.
func EnvCredentialOptions() CredentialOptions {
	return CredentialOptions{
		Username: os.Getenv("PACTO_REGISTRY_USERNAME"),
		Password: os.Getenv("PACTO_REGISTRY_PASSWORD"),
		Token:    os.Getenv("PACTO_REGISTRY_TOKEN"),
	}
}

// EnvInsecureRegistries returns the hosts PACTO_INSECURE_REGISTRIES marks as
// plain-HTTP (comma-separated), for a controlled in-cluster registry such as the
// evidence-server E2E. https hosts are unaffected.
func EnvInsecureRegistries() []string {
	var out []string
	for _, part := range strings.Split(os.Getenv("PACTO_INSECURE_REGISTRIES"), ",") {
		if host := strings.TrimSpace(part); host != "" {
			out = append(out, host)
		}
	}
	return out
}

// PactoConfigDir returns the pacto configuration directory.
// It respects $XDG_CONFIG_HOME, defaulting to ~/.config/pacto.
func PactoConfigDir() (string, error) {
	configDir := os.Getenv("XDG_CONFIG_HOME")
	if configDir == "" {
		home, err := os.UserHomeDir()
		if err != nil {
			return "", err
		}
		configDir = filepath.Join(home, ".config")
	}
	return filepath.Join(configDir, "pacto"), nil
}

// PactoConfigPath returns the path to pacto's dedicated config file.
// It respects $XDG_CONFIG_HOME, defaulting to ~/.config/pacto/config.json.
func PactoConfigPath() (string, error) {
	dir, err := PactoConfigDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(dir, "config.json"), nil
}

// CredSource is a named credential source resolved for a registry.
type CredSource struct {
	Name          string
	Authenticator authn.Authenticator
}

// namedKeychain pairs a keychain with a human-readable source name; helper
// marks a source that runs another program (gh, a Docker credential helper,
// a cloud SDK), and local is what such a source reads for a loopback
// registry instead, running nothing (nil: nothing).
type namedKeychain struct {
	name   string
	kc     authn.Keychain
	helper bool
	local  authn.Keychain
}

// PactoKeychain resolves credentials across ordered named sources and supports
// falling through to the next source when the registry rejects the current one.
// It reads each registry repository's credentials once and keeps them (unified
// audit U51: a block list called a Docker credential helper about 29 times
// per block), and never runs a helper for a loopback registry.
// ponytail: kept for the keychain's life (one command or one server); a
// credential that changes meanwhile is read on the next run.
type PactoKeychain struct {
	sources  []namedKeychain
	mu       sync.Mutex
	resolved map[string]authn.Authenticator
	cands    map[string][]CredSource
}

// sourcesFor are the sources tried for target: every source, less the
// helpers for a loopback registry (a local registry is anonymous, or takes
// the env or pacto login credentials).
func (k *PactoKeychain) sourcesFor(target authn.Resource) []namedKeychain {
	if !loopback(target.RegistryStr()) {
		return k.sources
	}
	out := make([]namedKeychain, 0, len(k.sources))
	for _, s := range k.sources {
		switch {
		case !s.helper:
			out = append(out, s)
		case s.local != nil:
			out = append(out, namedKeychain{name: s.name, kc: s.local})
		}
	}
	return out
}

// dockerAuths reads the static credentials of the Docker config's auths
// ($DOCKER_CONFIG/config.json, else ~/.docker/config.json) and runs no
// credential helper: what a loopback registry takes from the docker source.
type dockerAuths struct{}

func (dockerAuths) Resolve(target authn.Resource) (authn.Authenticator, error) {
	dir := os.Getenv("DOCKER_CONFIG")
	if dir == "" {
		home, _ := os.UserHomeDir()
		dir = filepath.Join(home, ".docker")
	}
	var cfg struct {
		Auths map[string]authn.AuthConfig `json:"auths"`
	}
	raw, err := os.ReadFile(filepath.Join(dir, "config.json")) //nolint:gosec // the Docker config the user points at
	if err != nil || json.Unmarshal(raw, &cfg) != nil {
		return authn.Anonymous, nil
	}
	a, ok := cfg.Auths[target.RegistryStr()]
	if !ok || a == (authn.AuthConfig{}) {
		return authn.Anonymous, nil
	}
	return authn.FromConfig(a), nil
}

// loopback says host (host[:port]) is this machine.
func loopback(host string) bool {
	if h, _, err := net.SplitHostPort(host); err == nil {
		host = h
	}
	ip := net.ParseIP(strings.Trim(host, "[]"))
	return host == "localhost" || ip != nil && ip.IsLoopback()
}

// Resolve returns the first non-anonymous authenticator, preserving back-compat
// with go-containerregistry's remote.WithAuthFromKeychain callers.
func (k *PactoKeychain) Resolve(target authn.Resource) (authn.Authenticator, error) {
	key := target.String() // a repository's own: a keychain may answer per repository (the operator's tenant prefixes)
	k.mu.Lock()
	auth, ok := k.resolved[key]
	k.mu.Unlock()
	if ok {
		return auth, nil
	}
	auth = authn.Anonymous
	for _, src := range k.sourcesFor(target) {
		a, err := src.kc.Resolve(target)
		if err != nil {
			return nil, err // never kept: the next call reads again
		}
		if a != authn.Anonymous {
			auth = a
			break
		}
	}
	k.mu.Lock()
	if k.resolved == nil {
		k.resolved = map[string]authn.Authenticator{}
	}
	k.resolved[key] = auth
	k.mu.Unlock()
	return auth, nil
}

// Prepend returns a copy of k with kc, named name, tried before every other
// source. k itself is unchanged.
func (k *PactoKeychain) Prepend(name string, kc authn.Keychain) *PactoKeychain {
	return &PactoKeychain{sources: append([]namedKeychain{{name: name, kc: kc}}, k.sources...)}
}

// Candidates returns all non-anonymous credential sources for the target,
// in priority order, each tagged with its source name.
func (k *PactoKeychain) Candidates(target authn.Resource) ([]CredSource, error) {
	key := target.String() // a repository's own: a keychain may answer per repository (the operator's tenant prefixes)
	k.mu.Lock()
	cands, ok := k.cands[key]
	k.mu.Unlock()
	if ok {
		return cands, nil
	}
	for _, src := range k.sourcesFor(target) {
		auth, err := src.kc.Resolve(target)
		if err != nil {
			return nil, err
		}
		if auth != authn.Anonymous {
			cands = append(cands, CredSource{Name: src.name, Authenticator: auth})
		}
	}
	k.mu.Lock()
	if k.cands == nil {
		k.cands = map[string][]CredSource{}
	}
	k.cands[key] = cands
	k.mu.Unlock()
	return cands, nil
}

// NewKeychain builds a keychain that tries, in order:
//  1. Explicit credentials (env token, or env user and password)
//  2. Pacto config (~/.config/pacto/config.json)
//  3. gh CLI token (GitHub registries only)
//  4. Docker config and its credential helpers
//  5. Google workload identity (Artifact Registry and Container Registry only)
//  6. Amazon ECR workload identity (ECR hosts only)
//  7. Azure ACR workload identity (ACR hosts only)
//
// Sources 5 to 7 are left out when opts.SkipCloud is set.
func NewKeychain(opts CredentialOptions) *PactoKeychain {
	sources := make([]namedKeychain, 0, 7)

	if opts.Token != "" {
		sources = append(sources, namedKeychain{name: "env token", kc: staticKeychain{auth: &authn.AuthConfig{RegistryToken: opts.Token}}})
	} else if opts.Username != "" && opts.Password != "" {
		sources = append(sources, namedKeychain{name: "env user/pass", kc: staticKeychain{auth: &authn.AuthConfig{Username: opts.Username, Password: opts.Password}}})
	}

	sources = append(sources, namedKeychain{name: "pacto login", kc: &pactoConfigKeychain{}})
	sources = append(sources, namedKeychain{name: "gh", kc: &ghKeychain{execCommandFn: exec.Command}, helper: true})
	sources = append(sources, namedKeychain{name: "docker", kc: authn.DefaultKeychain, helper: true, local: dockerAuths{}})
	if !opts.SkipCloud {
		sources = append(sources, cloudSources()...)
	}

	return &PactoKeychain{sources: sources}
}

// staticKeychain returns the same credentials for any registry.
type staticKeychain struct {
	auth *authn.AuthConfig
}

func (k staticKeychain) Resolve(_ authn.Resource) (authn.Authenticator, error) {
	return authn.FromConfig(*k.auth), nil
}

// pactoConfigKeychain reads credentials from pacto's dedicated config file.
type pactoConfigKeychain struct{}

// PactoConfig represents the structure of pacto's config.json file.
type PactoConfig struct {
	Auths map[string]PactoAuth `json:"auths"`
}

// PactoAuth represents a single registry auth entry.
type PactoAuth struct {
	Auth string `json:"auth"`
}

func (k *pactoConfigKeychain) Resolve(target authn.Resource) (authn.Authenticator, error) {
	cfgPath, err := PactoConfigPath()
	if err != nil {
		return authn.Anonymous, nil
	}

	// The READ path fails open, and this is the one line that decides it: a
	// config that cannot be read or parsed leaves this keychain anonymous so the
	// next source in the chain still gets its turn. loadPactoConfig itself fails
	// closed, for the writers; the two answers to one file state are opposite on
	// purpose, so the swallow is spelled where it is taken.
	cfg, err := loadPactoConfig(cfgPath)
	if err != nil {
		return authn.Anonymous, nil
	}

	entry, ok := cfg.Auths[target.RegistryStr()]
	if !ok {
		return authn.Anonymous, nil
	}

	return authn.FromConfig(authn.AuthConfig{Auth: entry.Auth}), nil
}

// SetCredential stores username/password for registry in pacto's credential
// file (see [PactoConfigPath]), replacing whatever entry was there and leaving
// every other registry's entry untouched. The file ends up mode 0600 whether or
// not it already existed.
//
// It FAILS CLOSED: a credential file that exists but cannot be read or parsed is
// an error, never an empty starting point. Continuing from a zero-valued config
// on a transient EACCES or EIO would rewrite the file with one entry and delete
// every other stored credential while reporting success — which is the one
// failure a credential writer must not have.
func SetCredential(registry, username, password string) error {
	path, err := PactoConfigPath()
	if err != nil {
		return fmt.Errorf("failed to determine config path: %w", err)
	}
	cfg, err := loadPactoConfig(path)
	if err != nil {
		return err
	}
	if cfg.Auths == nil {
		cfg.Auths = map[string]PactoAuth{}
	}
	// Base64 "username:password", the Docker convention [pactoConfigKeychain]
	// hands straight to authn on the read side.
	cfg.Auths[registry] = PactoAuth{
		Auth: base64.StdEncoding.EncodeToString([]byte(username + ":" + password)),
	}
	return storePactoConfig(path, cfg)
}

// RemoveCredential deletes registry's entry from pacto's credential file and
// reports whether one was there to delete.
//
// A missing credential file is (false, nil) — nothing is stored, so nothing is
// removed — but an unreadable or unparseable one is an error, the same
// fail-closed rule as [SetCredential] and for the same reason.
func RemoveCredential(registry string) (bool, error) {
	path, err := PactoConfigPath()
	if err != nil {
		return false, fmt.Errorf("failed to determine config path: %w", err)
	}
	cfg, err := loadPactoConfig(path)
	if err != nil {
		return false, err
	}
	if _, ok := cfg.Auths[registry]; !ok {
		return false, nil
	}
	delete(cfg.Auths, registry)
	if err := storePactoConfig(path, cfg); err != nil {
		return false, err
	}
	return true, nil
}

// loadPactoConfig reads the credential file. Only "there is no file" yields an
// empty config; every other failure is reported, so a writer built on this can
// never mistake "could not look" for "nothing stored".
func loadPactoConfig(path string) (PactoConfig, error) {
	var cfg PactoConfig
	data, err := os.ReadFile(path)
	if err != nil {
		if os.IsNotExist(err) {
			return cfg, nil
		}
		return cfg, fmt.Errorf("failed to read %s: %w", path, err)
	}
	if err := json.Unmarshal(data, &cfg); err != nil {
		return cfg, fmt.Errorf("failed to parse existing %s: %w", path, err)
	}
	return cfg, nil
}

// storePactoConfig writes cfg as the credential file, owner-readable only.
func storePactoConfig(path string, cfg PactoConfig) error {
	// PactoConfig is strings all the way down, so marshalling cannot fail.
	out, _ := json.MarshalIndent(cfg, "", "  ")

	dir := filepath.Dir(path)
	if err := os.MkdirAll(dir, 0700); err != nil {
		return fmt.Errorf("failed to create %s: %w", dir, err)
	}
	if err := os.WriteFile(path, out, 0600); err != nil {
		return fmt.Errorf("failed to write %s: %w", path, err)
	}
	// os.WriteFile applies its mode only to a file it CREATES, so an existing
	// config would keep whatever permissions it already had — world-readable
	// credentials, silently. Chmod in place is what makes 0600 a property of the
	// file. Unlinking first would do it too and costs two regressions: a read-only
	// config directory holding a writable config can be written but not unlinked,
	// and a config symlinked into a dotfiles repo would lose the link, because
	// remove does not follow one and write does. Chmod's own error is a
	// *PathError, which already names the operation and the file.
	return os.Chmod(path, 0600)
}

// ghKeychain uses the gh CLI to obtain tokens for GitHub registries.
type ghKeychain struct {
	execCommandFn func(name string, arg ...string) *exec.Cmd
}

// isGitHubRegistry reports whether the registry is a GitHub container registry.
func isGitHubRegistry(registry string) bool {
	return registry == "ghcr.io" || registry == "docker.pkg.github.com"
}

func (k *ghKeychain) Resolve(target authn.Resource) (authn.Authenticator, error) {
	if !isGitHubRegistry(target.RegistryStr()) {
		return authn.Anonymous, nil
	}

	out, err := k.execCommandFn("gh", "auth", "token").Output()
	if err != nil {
		return authn.Anonymous, nil
	}

	token := strings.TrimSpace(string(out))
	if token == "" {
		return authn.Anonymous, nil
	}

	return authn.FromConfig(authn.AuthConfig{
		Username: "x-access-token",
		Password: token,
	}), nil
}
