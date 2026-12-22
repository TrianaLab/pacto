package oci

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/google/go-containerregistry/pkg/authn"
	"github.com/google/go-containerregistry/pkg/name"
)

// errKeychain always returns an error from Resolve.
type errKeychain struct{}

func (errKeychain) Resolve(authn.Resource) (authn.Authenticator, error) {
	return nil, fmt.Errorf("resolve boom")
}

func TestPactoKeychain_Resolve_PropagatesError(t *testing.T) {
	kc := &PactoKeychain{sources: []namedKeychain{{name: "boom", kc: errKeychain{}}}}
	reg, _ := name.NewRegistry("example.com", name.Insecure)
	if _, err := kc.Resolve(reg); err == nil {
		t.Error("expected error from Resolve when a source errors")
	}
}

func TestPactoKeychain_Candidates_PropagatesError(t *testing.T) {
	kc := &PactoKeychain{sources: []namedKeychain{{name: "boom", kc: errKeychain{}}}}
	reg, _ := name.NewRegistry("example.com", name.Insecure)
	if _, err := kc.Candidates(reg); err == nil {
		t.Error("expected error from Candidates when a source errors")
	}
}

func TestGhKeychain_TokenAvailable(t *testing.T) {
	dir := t.TempDir()
	mockGh := filepath.Join(dir, "gh")
	if err := os.WriteFile(mockGh, []byte("#!/bin/sh\necho ghp_test_token_123\n"), 0755); err != nil {
		t.Fatal(err)
	}

	kc := &ghKeychain{
		execCommandFn: func(name string, arg ...string) *exec.Cmd {
			return exec.Command(mockGh, arg...)
		},
	}

	reg, _ := name.NewRegistry("ghcr.io", name.Insecure)
	auth, err := kc.Resolve(reg)
	if err != nil {
		t.Fatalf("Resolve() error: %v", err)
	}

	cfg, _ := auth.Authorization()
	if cfg.Username != "x-access-token" {
		t.Errorf("expected Username=x-access-token, got %q", cfg.Username)
	}
	if cfg.Password != "ghp_test_token_123" {
		t.Errorf("expected Password=ghp_test_token_123, got %q", cfg.Password)
	}
}

func TestGhKeychain_GhNotInstalled(t *testing.T) {
	kc := &ghKeychain{
		execCommandFn: func(name string, arg ...string) *exec.Cmd {
			return exec.Command("/nonexistent/binary")
		},
	}

	reg, _ := name.NewRegistry("ghcr.io", name.Insecure)
	auth, err := kc.Resolve(reg)
	if err != nil {
		t.Fatalf("Resolve() error: %v", err)
	}

	if auth != authn.Anonymous {
		t.Error("expected Anonymous when gh not installed")
	}
}

func TestGhKeychain_NonGitHubRegistry(t *testing.T) {
	called := false
	kc := &ghKeychain{
		execCommandFn: func(name string, arg ...string) *exec.Cmd {
			called = true
			return exec.Command("echo", "token")
		},
	}

	reg, _ := name.NewRegistry("example.com", name.Insecure)
	auth, err := kc.Resolve(reg)
	if err != nil {
		t.Fatalf("Resolve() error: %v", err)
	}

	if auth != authn.Anonymous {
		t.Error("expected Anonymous for non-GitHub registry")
	}
	if called {
		t.Error("expected gh not to be called for non-GitHub registry")
	}
}

func TestGhKeychain_EmptyToken(t *testing.T) {
	dir := t.TempDir()
	mockGh := filepath.Join(dir, "gh")
	if err := os.WriteFile(mockGh, []byte("#!/bin/sh\necho\n"), 0755); err != nil {
		t.Fatal(err)
	}

	kc := &ghKeychain{
		execCommandFn: func(name string, arg ...string) *exec.Cmd {
			return exec.Command(mockGh, arg...)
		},
	}

	reg, _ := name.NewRegistry("ghcr.io", name.Insecure)
	auth, err := kc.Resolve(reg)
	if err != nil {
		t.Fatalf("Resolve() error: %v", err)
	}

	if auth != authn.Anonymous {
		t.Error("expected Anonymous for empty token")
	}
}

func TestGhKeychain_DockerPkgGithub(t *testing.T) {
	dir := t.TempDir()
	mockGh := filepath.Join(dir, "gh")
	if err := os.WriteFile(mockGh, []byte("#!/bin/sh\necho ghp_token\n"), 0755); err != nil {
		t.Fatal(err)
	}

	kc := &ghKeychain{
		execCommandFn: func(name string, arg ...string) *exec.Cmd {
			return exec.Command(mockGh, arg...)
		},
	}

	reg, _ := name.NewRegistry("docker.pkg.github.com", name.Insecure)
	auth, err := kc.Resolve(reg)
	if err != nil {
		t.Fatalf("Resolve() error: %v", err)
	}

	cfg, _ := auth.Authorization()
	if cfg.Username != "x-access-token" {
		t.Errorf("expected Username=x-access-token, got %q", cfg.Username)
	}
}

func TestIsGitHubRegistry(t *testing.T) {
	tests := []struct {
		registry string
		want     bool
	}{
		{"ghcr.io", true},
		{"docker.pkg.github.com", true},
		{"example.com", false},
		{"docker.io", false},
	}
	for _, tt := range tests {
		t.Run(tt.registry, func(t *testing.T) {
			if got := isGitHubRegistry(tt.registry); got != tt.want {
				t.Errorf("isGitHubRegistry(%q) = %v, want %v", tt.registry, got, tt.want)
			}
		})
	}
}

func TestGhKeychain_GhError(t *testing.T) {
	dir := t.TempDir()
	mockGh := filepath.Join(dir, "gh")
	if err := os.WriteFile(mockGh, []byte("#!/bin/sh\nexit 1\n"), 0755); err != nil {
		t.Fatal(err)
	}

	kc := &ghKeychain{
		execCommandFn: func(name string, arg ...string) *exec.Cmd {
			return exec.Command(mockGh, arg...)
		},
	}

	reg, _ := name.NewRegistry("ghcr.io", name.Insecure)
	auth, err := kc.Resolve(reg)
	if err != nil {
		t.Fatalf("Resolve() error: %v", err)
	}

	if auth != authn.Anonymous {
		t.Error("expected Anonymous when gh returns error")
	}
}

// hostCounter counts its Resolve calls and answers auth.
type hostCounter struct {
	n    *int
	auth authn.Authenticator
}

func (c hostCounter) Resolve(authn.Resource) (authn.Authenticator, error) {
	*c.n++
	return c.auth, nil
}

// TestPactoKeychainReadsEachHostOnce: a host's credentials are read once
// and kept, and a loopback registry runs no helper (unified audit U51).
func TestPactoKeychainReadsEachHostOnce(t *testing.T) {
	var plain, helper int
	user := authn.FromConfig(authn.AuthConfig{Username: "u", Password: "p"})
	kc := &PactoKeychain{sources: []namedKeychain{{name: "plain", kc: hostCounter{&plain, authn.Anonymous}},
		{name: "helper", kc: hostCounter{&helper, user}, helper: true}}}
	remote, _ := name.NewRegistry("ghcr.io")
	for range 5 {
		if a, err := kc.Resolve(remote); err != nil || a != user {
			t.Fatal(a, err)
		}
		if c, err := kc.Candidates(remote); err != nil || len(c) != 1 || c[0].Name != "helper" {
			t.Fatal(c, err)
		}
	}
	if plain != 2 || helper != 2 {
		t.Fatalf("ghcr.io read %d and %d times, want once per lookup kind", plain, helper)
	}
	for _, host := range []string{"127.0.0.1:5055", "localhost:5000", "[::1]:5000"} {
		local, _ := name.NewRegistry(host, name.Insecure)
		if a, err := kc.Resolve(local); err != nil || a != authn.Anonymous {
			t.Fatal(host, a, err)
		}
		if c, err := kc.Candidates(local); err != nil || len(c) != 0 {
			t.Fatal(host, c, err)
		}
	}
	if helper != 2 {
		t.Fatalf("a loopback registry ran the helper: %d", helper)
	}
}

// repoScoped answers auth for repositories under prefix and Anonymous for any other.
type repoScoped struct {
	prefix string
	auth   authn.Authenticator
}

func (r repoScoped) Resolve(t authn.Resource) (authn.Authenticator, error) {
	if strings.HasPrefix(t.String(), r.prefix) {
		return r.auth, nil
	}
	return authn.Anonymous, nil
}

// TestPactoKeychainKeepsEachRepository: what is kept is a repository's own,
// so a keychain that answers per repository (the operator's tenant prefixes)
// answers a second repository of the same host by its own rule.
func TestPactoKeychainKeepsEachRepository(t *testing.T) {
	user := authn.FromConfig(authn.AuthConfig{Username: "u", Password: "p"})
	kc := &PactoKeychain{sources: []namedKeychain{{name: "installation", kc: repoScoped{"ghcr.io/acme/pacto-inferred/", user}}}}
	tenant, _ := name.NewRepository("ghcr.io/acme/pacto-index")
	inferred, _ := name.NewRepository("ghcr.io/acme/pacto-inferred/payments")
	if c, err := kc.Candidates(tenant); err != nil || len(c) != 0 {
		t.Fatal(c, err)
	}
	if c, err := kc.Candidates(inferred); err != nil || len(c) != 1 {
		t.Fatalf("the second repository of the host read the first one's answer: %v %v", c, err)
	}
	if a, err := kc.Resolve(tenant); err != nil || a != authn.Anonymous {
		t.Fatal(a, err)
	}
	if a, err := kc.Resolve(inferred); err != nil || a != user {
		t.Fatal(a, err)
	}
}
