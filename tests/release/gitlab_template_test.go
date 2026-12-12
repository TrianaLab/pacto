package release

import (
	"crypto/sha256"
	"encoding/hex"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"gopkg.in/yaml.v3"
)

// The GitLab template (integrations/gitlab/pacto.yml) is the GitLab side of
// the trianalab/pacto action: it installs the core release of its own commit,
// checked by sha256 against checksums.txt and checksums.txt by its provenance,
// and these tests hold its pins and run its install script against a fake
// release.

const gitlabTemplate = "integrations/gitlab/pacto.yml"

func gitlabTemplateBytes(t *testing.T) []byte {
	t.Helper()
	b, err := os.ReadFile(filepath.Join(repoRoot(t), gitlabTemplate))
	if err != nil {
		t.Fatal(err)
	}
	return b
}

// gitlabPlan is the pacto-plan job of the template: its variables and its
// install script (before_script[0]).
func gitlabPlan(t *testing.T) (vars map[string]string, install string) {
	t.Helper()
	docs := strings.SplitN(string(gitlabTemplateBytes(t)), "\n---\n", 2)
	if len(docs) != 2 {
		t.Fatal("the template has no spec: header document")
	}
	var jobs map[string]struct {
		Variables    map[string]string `yaml:"variables"`
		BeforeScript []string          `yaml:"before_script"`
	}
	if err := yaml.Unmarshal([]byte(docs[1]), &jobs); err != nil {
		t.Fatal(err)
	}
	plan := jobs["pacto-plan"]
	if len(plan.BeforeScript) != 2 || jobs["pacto-publish"].Variables["PACTO_VERSION"] != plan.Variables["PACTO_VERSION"] {
		t.Fatalf("pacto-plan before_script %d entries, publish variables %v", len(plan.BeforeScript), jobs["pacto-publish"].Variables)
	}
	return plan.Variables, plan.BeforeScript[0]
}

// TestGitLabTemplatePinsTheShippedVersion: the template installs the core
// release its commit belongs to, the version apply-release-plan.mjs moves,
// and cosign pinned by sha256; it never names the archived pacto-actions.
func TestGitLabTemplatePinsTheShippedVersion(t *testing.T) {
	vars, install := gitlabPlan(t)
	if v := vars["PACTO_VERSION"]; v != shippedVersion(t) {
		t.Errorf("PACTO_VERSION %q, release/units/pacto-core/package.json %q", v, shippedVersion(t))
	}
	hex64 := regexp.MustCompile(`^[0-9a-f]{64}$`)
	for _, k := range []string{"PACTO_COSIGN_SHA256_AMD64", "PACTO_COSIGN_SHA256_ARM64"} {
		if !hex64.MatchString(vars[k]) || strings.Trim(vars[k], "0") == "" {
			t.Errorf("%s %q is not a sha256", k, vars[k])
		}
	}
	if !regexp.MustCompile(`^[0-9]+\.[0-9]+\.[0-9]+$`).MatchString(vars["PACTO_COSIGN_VERSION"]) {
		t.Errorf("PACTO_COSIGN_VERSION %q is not a release", vars["PACTO_COSIGN_VERSION"])
	}
	if strings.Contains(strings.ToLower(string(gitlabTemplateBytes(t))), "pacto-actions") {
		t.Error("the template names the archived pacto-actions")
	}
	for _, w := range []string{
		"https://github.com/TrianaLab/pacto/releases/download/v$version",
		"--certificate-identity https://github.com/TrianaLab/pacto/.github/workflows/release.yml@refs/heads/main",
		"--certificate-oidc-issuer https://token.actions.githubusercontent.com",
		"--type https://slsa.dev/provenance/v1",
	} {
		if !strings.Contains(install, w) {
			t.Errorf("the install script lacks %q", w)
		}
	}
	plan, err := os.ReadFile(filepath.Join(repoRoot(t), "release", "scripts", "apply-release-plan.mjs"))
	if err != nil || !strings.Contains(string(plan), "const rel = '"+gitlabTemplate+"';") {
		t.Errorf("apply-release-plan.mjs does not move the template's PACTO_VERSION (err %v)", err)
	}
}

// TestReleaseShipsTheProvenanceBundleTheTemplateReads: the release job
// writes dist/checksums.txt.sigstore.json after the attest step and before
// finalize uploads dist/*.
func TestReleaseShipsTheProvenanceBundleTheTemplateReads(t *testing.T) {
	src := string(releaseWorkflowBytes(t))
	attest := strings.Index(src, "- name: Attest SLSA build provenance for the binaries and checksums")
	keep := strings.Index(src, "cp \"$work/bundle.json\" dist/checksums.txt.sigstore.json")
	finalize := strings.Index(src, "finalize-release.sh \"$TAG\" \"$SRC\"")
	if attest < 0 || keep < attest || finalize < keep {
		t.Fatalf("order attest %d < keep bundle %d < finalize %d", attest, keep, finalize)
	}
	if !strings.Contains(src[attest:finalize], `--cert-identity "https://github.com/$GITHUB_REPOSITORY/.github/workflows/release.yml@refs/heads/main"`) {
		t.Error("the bundle kept is not verified as release.yml on main")
	}
}

type gitlabRun struct {
	out, cosignArgs string
	installed       bool
	err             error
}

// runGitLabInstall runs the template's install script with wget, cosign and
// uname faked: wget serves the files of a fake release, cosign exits
// cosignExit and logs its arguments. binary is what the release serves as
// pacto_linux_<arch>; checksums.txt lists sum for it.
func runGitLabInstall(t *testing.T, cosignExit int, binary, sum string, env ...string) gitlabRun {
	t.Helper()
	vars, install := gitlabPlan(t)
	dir := t.TempDir()
	rel, bin, tmp := filepath.Join(dir, "release"), filepath.Join(dir, "bin"), filepath.Join(dir, "tmp")
	for _, d := range []string{rel, bin, tmp} {
		if err := os.MkdirAll(d, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	write := func(p, s string, mode os.FileMode) {
		if err := os.WriteFile(p, []byte(s), mode); err != nil {
			t.Fatal(err)
		}
	}
	cosignLog := filepath.Join(dir, "cosign.args")
	cosign := "#!/bin/sh\necho \"$*\" > " + cosignLog + "\nexit " + string(rune('0'+cosignExit)) + "\n"
	cs := sha256.Sum256([]byte(cosign))
	write(filepath.Join(rel, "cosign-linux-amd64"), cosign, 0o644)
	write(filepath.Join(rel, "pacto_linux_amd64"), binary, 0o644)
	write(filepath.Join(rel, "checksums.txt"), sum+"  pacto_linux_amd64\n", 0o644)
	write(filepath.Join(rel, "checksums.txt.sigstore.json"), "{}\n", 0o644)
	// wget -qO out url serves url's base name from the fake release.
	write(filepath.Join(bin, "wget"), "#!/bin/sh\ncp \""+rel+"/$(basename \"$3\")\" \"$2\"\n", 0o755)
	write(filepath.Join(bin, "uname"), "#!/bin/sh\necho x86_64\n", 0o755)
	if _, err := os.Stat("/usr/bin/sha256sum"); err != nil { // macOS has shasum only
		write(filepath.Join(bin, "sha256sum"), "#!/bin/sh\nexec shasum -a 256 \"$@\"\n", 0o755)
	}
	cmd := exec.Command("sh", "-c", install)
	cmd.Env = append([]string{
		"PATH=" + bin + ":/usr/bin:/bin",
		"TMPDIR=" + tmp,
		"PACTO_VERSION=" + vars["PACTO_VERSION"],
		"PACTO_COSIGN_VERSION=" + vars["PACTO_COSIGN_VERSION"],
		"PACTO_COSIGN_SHA256_AMD64=" + hex.EncodeToString(cs[:]),
		"PACTO_COSIGN_SHA256_ARM64=" + vars["PACTO_COSIGN_SHA256_ARM64"],
	}, env...)
	out, err := cmd.CombinedOutput()
	args, _ := os.ReadFile(cosignLog)
	_, statErr := os.Stat(filepath.Join(tmp, "pacto-bin", "pacto"))
	return gitlabRun{out: string(out), cosignArgs: string(args), installed: statErr == nil, err: err}
}

func sha256Hex(s string) string {
	h := sha256.Sum256([]byte(s))
	return hex.EncodeToString(h[:])
}

func TestGitLabInstallVerifiesChecksumAndProvenance(t *testing.T) {
	r := runGitLabInstall(t, 0, "pacto", sha256Hex("pacto"))
	if r.err != nil || !r.installed {
		t.Fatalf("err %v, installed %v:\n%s", r.err, r.installed, r.out)
	}
	if !strings.HasPrefix(r.cosignArgs, "verify-blob-attestation --bundle checksums.txt.sigstore.json ") || !strings.HasSuffix(strings.TrimSpace(r.cosignArgs), " checksums.txt") {
		t.Errorf("cosign ran with %q", r.cosignArgs)
	}
}

func TestGitLabInstallRefuses(t *testing.T) {
	for name, r := range map[string]gitlabRun{
		"no provenance":     runGitLabInstall(t, 1, "pacto", sha256Hex("pacto")),
		"checksum mismatch": runGitLabInstall(t, 0, "pacto", strings.Repeat("a", 64)),
		"latest":            runGitLabInstall(t, 0, "pacto", sha256Hex("pacto"), "PACTO_VERSION_INPUT=latest"),
		"not a version":     runGitLabInstall(t, 0, "pacto", sha256Hex("pacto"), "PACTO_VERSION_INPUT=1.0;rm"),
		"cosign mismatch":   runGitLabInstall(t, 0, "pacto", sha256Hex("pacto"), "PACTO_COSIGN_SHA256_AMD64="+strings.Repeat("b", 64)),
	} {
		if r.err == nil || r.installed {
			t.Errorf("%s: err %v, installed %v:\n%s", name, r.err, r.installed, r.out)
		}
	}
}

// TestGitLabTemplateScriptsPassShellcheck: every script entry of the template
// is POSIX sh, as the docker:cli image runs it. Skipped where shellcheck is
// not installed; GitHub's ubuntu runners have it.
func TestGitLabTemplateScriptsPassShellcheck(t *testing.T) {
	if _, err := exec.LookPath("shellcheck"); err != nil {
		t.Skip("shellcheck is not on PATH")
	}
	_, install := gitlabPlan(t)
	cmd := exec.Command("shellcheck", "--shell=sh", "-")
	cmd.Stdin = strings.NewReader(install)
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("shellcheck:\n%s", out)
	}
}
