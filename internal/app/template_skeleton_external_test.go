package app

import (
	"crypto/ed25519"
	"crypto/rand"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/trianalab/pacto/v4/pkg/contract"
	"github.com/trianalab/pacto/v4/pkg/delivery"
	"github.com/trianalab/pacto/v4/pkg/oci"
	"github.com/trianalab/pacto/v4/pkg/publish"
	"github.com/trianalab/pacto/v4/pkg/refusal"
	"github.com/trianalab/pacto/v4/pkg/signing"
)

// writeExternalSkeletonPath writes a golden path whose only skeleton, go,
// is at ref, plus extra files.
func writeExternalSkeletonPath(t *testing.T, ref string, extra map[string]string) string {
	t.Helper()
	dir := filepath.Join(t.TempDir(), "paths", "http-ext")
	files := map[string]string{"pacto.yaml": `pactoVersion: "2.6"
service:
  name: http-ext
  version: 1.0.0
  owner: {team: platform}
  template:
    skeletons:
      - {id: go, name: Go, ref: "` + ref + `"}
`, "docs/runbook.md": "# Runbook\n"}
	for k, v := range extra {
		files[k] = v
	}
	for name, data := range files {
		p := filepath.Join(dir, name)
		_ = os.MkdirAll(filepath.Dir(p), 0o755)
		if err := os.WriteFile(p, []byte(data), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	return dir
}

// TestInitFromOCISkeleton (27o): a golden path names a skeleton by an
// oci:// reference pinned by digest; a create copies its files (without
// the skeleton bundle's own pacto.yaml) to the service root once a
// template key for its repository verifies its signature. Without one, or
// signed by another key, it is BlockSignatureUnverified and nothing is
// written; a path that also ships skeletons/go is refused.
func TestInitFromOCISkeleton(t *testing.T) {
	t.Setenv("XDG_CACHE_HOME", t.TempDir())
	pub, key, _ := ed25519.GenerateKey(rand.Reader)
	other, _, _ := ed25519.GenerateKey(rand.Reader)
	reg := provenanceTestRegistry(t)
	client := oci.NewClient(anonymous, oci.WithInsecureRegistries(reg.host))
	raw := "pactoVersion: \"2.6\"\nservice:\n  name: skel-go\n  version: 1.0.0\n  owner: {team: platform}\n"
	c, _ := contract.Parse(strings.NewReader(raw))
	repo := reg.host + "/skeletons/go"
	digest, err := client.Push(t.Context(), repo+":1.0.0", &contract.Bundle{Contract: c, RawYAML: []byte(raw),
		FS: fstest.MapFS{"pacto.yaml": {Data: []byte(raw)}, "main.go": {Data: []byte("package main\n")}, "cmd/x/x.go": {Data: []byte("package x\n")}}})
	if err != nil {
		t.Fatal(err)
	}
	kp, _ := signing.FromPrivateKey(key)
	if err := publish.SignDigest(t.Context(), reg.client, signing.Keyed(kp, ""), repo, digest); err != nil {
		t.Fatal(err)
	}
	svc := &Service{BundleStore: oci.NewCachedStore(client), sys: sysDeps{publishRegistry: func() publish.Registry { return reg.client }}}
	from := writeExternalSkeletonPath(t, "oci://"+repo+"@"+digest, nil)
	trust := &delivery.TrustConfig{Keys: []delivery.TrustedKey{templateKey(t, "platform", pub, reg.host+"/skeletons/*")}}
	target := filepath.Join(t.TempDir(), "orders")
	if _, err := svc.InitFrom(t.Context(), InitOptions{Dir: target, Owner: "checkout"}, InitFrom{From: from, Trust: trust}); err != nil {
		t.Fatal(err)
	}
	for name, want := range map[string]bool{"main.go": true, "cmd/x/x.go": true, "docs/runbook.md": true, "skeletons/go/main.go": false} {
		if _, err := os.Stat(filepath.Join(target, name)); (err == nil) != want {
			t.Errorf("%s: present=%v", name, err == nil)
		}
	}
	if got, _ := os.ReadFile(filepath.Join(target, "pacto.yaml")); !strings.Contains(string(got), "name: orders") || !strings.Contains(string(got), "skeleton: go") {
		t.Errorf("contract:\n%s", got)
	}
	for name, tc := range map[string]*delivery.TrustConfig{
		"no trust":    nil,
		"another key": {Keys: []delivery.TrustedKey{templateKey(t, "other", other)}},
	} {
		dir := filepath.Join(t.TempDir(), "x")
		_, err := svc.InitFrom(t.Context(), InitOptions{Dir: dir, Owner: "checkout"}, InitFrom{From: from, Trust: tc})
		if codeOf(err) != refusal.BlockSignatureUnverified {
			t.Errorf("%s: %v", name, err)
		}
		if _, err := os.Stat(dir); err == nil {
			t.Errorf("%s: wrote the folder", name)
		}
	}
	both := writeExternalSkeletonPath(t, "oci://"+repo+"@"+digest, map[string]string{"skeletons/go/main.go": "x"})
	if _, err := svc.InitFrom(t.Context(), InitOptions{Dir: filepath.Join(t.TempDir(), "y"), Owner: "checkout"}, InitFrom{From: both, Trust: trust}); err == nil || !strings.Contains(err.Error(), "keep one") {
		t.Fatal(err)
	}
}

// gitRepo commits files into a new git repository and returns its folder
// and the commit.
func gitRepo(t *testing.T, files map[string]string, link bool) (string, string) {
	t.Helper()
	dir := t.TempDir()
	run := func(args ...string) string {
		cmd := exec.Command("git", append([]string{"-C", dir, "-c", "user.name=t", "-c", "user.email=t@t", "-c", "commit.gpgsign=false"}, args...)...)
		out, err := cmd.CombinedOutput()
		if err != nil {
			t.Fatalf("git %v: %v %s", args, err, out)
		}
		return strings.TrimSpace(string(out))
	}
	run("init", "-q")
	for name, data := range files {
		p := filepath.Join(dir, name)
		_ = os.MkdirAll(filepath.Dir(p), 0o755)
		_ = os.WriteFile(p, []byte(data), 0o644)
	}
	if link {
		_ = os.Symlink("/etc/passwd", filepath.Join(dir, "leak"))
	}
	run("add", "-A")
	run("commit", "-q", "-m", "skeleton")
	return dir, run("rev-parse", "HEAD")
}

// TestInitFromGitSkeleton (27o): a golden path names a skeleton by an
// https:// git repository pinned by a full commit; a create copies that
// commit's tree once a template key's streams name the repository. A key
// for every repository is no named publisher, so it is refused, and so is
// a commit the repository does not hold and a tree with a link.
func TestInitFromGitSkeleton(t *testing.T) {
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git is not installed")
	}
	good, commit := gitRepo(t, map[string]string{"app.py": "print('hi')\n", "pkg/x.py": "x = 1\n"}, false)
	linked, linkCommit := gitRepo(t, map[string]string{"app.py": "x\n"}, true)
	// The https URLs the paths name read the local repositories (a trailing
	// .git lands on the work tree's own .git folder).
	t.Setenv("GIT_CONFIG_COUNT", "2")
	t.Setenv("GIT_CONFIG_KEY_0", "url."+good+"/.insteadOf")
	t.Setenv("GIT_CONFIG_VALUE_0", "https://git.example.test/acme/skel-py")
	t.Setenv("GIT_CONFIG_KEY_1", "url."+linked+"/.insteadOf")
	t.Setenv("GIT_CONFIG_VALUE_1", "https://git.example.test/acme/skel-link")
	pub, _, _ := ed25519.GenerateKey(rand.Reader)
	named := &delivery.TrustConfig{Keys: []delivery.TrustedKey{templateKey(t, "platform", pub, "git.example.test/acme/*")}}
	create := func(ref string, trust *delivery.TrustConfig) (string, error) {
		target := filepath.Join(t.TempDir(), "orders")
		_, err := (&Service{}).InitFrom(t.Context(), InitOptions{Dir: target, Owner: "checkout"}, InitFrom{From: writeExternalSkeletonPath(t, ref, nil), Trust: trust})
		return target, err
	}
	target, err := create("https://git.example.test/acme/skel-py.git#"+commit, named)
	if err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"app.py", "pkg/x.py", "docs/runbook.md"} {
		if _, err := os.Stat(filepath.Join(target, name)); err != nil {
			t.Error(name, err)
		}
	}
	every := &delivery.TrustConfig{Keys: []delivery.TrustedKey{templateKey(t, "platform", pub)}}
	for name, tc := range map[string]*delivery.TrustConfig{"no trust": nil, "a key for every repository": every} {
		if _, err := create("https://git.example.test/acme/skel-py#"+commit, tc); codeOf(err) != refusal.BlockSignatureUnverified {
			t.Errorf("%s: %v", name, err)
		}
	}
	if _, err := create("https://git.example.test/acme/skel-py#"+strings.Repeat("0", 40), named); err == nil {
		t.Error("a commit the repository does not hold was read")
	}
	if _, err := create("https://git.example.test/acme/skel-link#"+linkCommit, named); err == nil || !strings.Contains(err.Error(), "unsupported tar entry") {
		t.Errorf("a link was copied: %v", err)
	}
}
