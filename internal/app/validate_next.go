package app

import (
	"bytes"
	"fmt"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"strings"

	"github.com/trianalab/pacto/v5/internal/discover"
	"github.com/trianalab/pacto/v5/pkg/contract"
	"github.com/trianalab/pacto/v5/pkg/ignore"
	"github.com/trianalab/pacto/v5/pkg/oci"
)

// NextState is what is configured where a contract was validated: the
// flags that read a source of what runs ("" for none) and the git revision
// the folder's changes are judged against ("" outside a git checkout).
type NextState struct {
	TargetFlags string
	GitBase     string
}

// NextAfterValid is the step after a valid contract at ref, by what is
// configured (product review #706, W6b.7): with a source of what runs,
// judge ref against it; in a git checkout, judge ref against the base
// revision over the local fleet; else add Pacto to CI, where every change
// is judged against its base.
func NextAfterValid(ref string, st NextState) string {
	switch {
	case st.TargetFlags != "":
		return "pacto impact --running " + ref + " " + st.TargetFlags
	case st.GitBase != "":
		return "pacto impact " + st.GitBase + ":" + ref + " " + ref + " --local ."
	}
	return "pacto ci init"
}

// nextState is the NextState of a contract at ref: a kube context reads
// with --k8s and an Evidence Server with --evidence-url; a local folder in
// a git checkout is judged against its base revision.
func (s *Service) nextState(ref string) NextState {
	var st NextState
	switch u := os.Getenv(EvidenceSourceEnv); {
	case s.env().kubeContext() != "":
		st.TargetFlags = "--k8s"
	case u != "":
		st.TargetFlags = "--evidence-url " + u
	}
	if abs, err := filepath.Abs(ref); err == nil && !isOCIRef(ref) {
		st.GitBase = gitBase(abs)
	}
	return st
}

// EvidenceSourceEnv is the Evidence Server a command reads targets from
// when no flag names one.
const EvidenceSourceEnv = "PACTO_EVIDENCE_SOURCE_URL"

// gitBase is the revision a change in the checkout holding dir is judged
// against: the branch origin/HEAD names, else HEAD; "" when dir is in no
// checkout with a commit.
func gitBase(dir string) string {
	root, ok := discover.RepoRoot(dir)
	if !ok {
		return ""
	}
	gitDir := gitDirOf(filepath.Join(root, ".git"))
	if gitDir == "" || resolveHEAD(gitDir) == "" {
		return ""
	}
	common := gitDir
	if b, err := os.ReadFile(filepath.Join(gitDir, "commondir")); err == nil {
		if common = strings.TrimSpace(string(b)); !filepath.IsAbs(common) {
			common = filepath.Join(gitDir, common)
		}
	}
	if target, ok := strings.CutPrefix(readRef(gitDir, common, "refs/remotes/origin/HEAD"), "ref: refs/remotes/"); ok {
		return strings.TrimSpace(target)
	}
	return "HEAD"
}

// gitRevisionRef splits <rev>:<dir>, the folder dir as git revision rev
// holds it, from a local ref that names no existing path.
func gitRevisionRef(ref string) (rev, dir string, ok bool) {
	if _, err := os.Stat(ref); err == nil {
		return "", "", false
	}
	rev, dir, ok = strings.Cut(ref, ":")
	if !ok || rev == "" || strings.HasPrefix(rev, "-") {
		return "", "", false
	}
	fi, err := os.Stat(dir)
	return rev, dir, err == nil && fi.IsDir()
}

// readGitBundle reads the bundle in folder dir as git revision rev holds it,
// within the limits a bundle is read with.
func readGitBundle(rev, dir string) (*contract.Bundle, error) {
	// git archive runs at the checkout's top: from a folder below it, it
	// refuses the folder as untracked.
	where, err := exec.Command("git", "-C", dir, "rev-parse", "--show-toplevel", "--show-prefix").Output()
	top, prefix, _ := strings.Cut(strings.TrimRight(string(where), "\n"), "\n")
	if err != nil || top == "" {
		return nil, fmt.Errorf("read %s at git revision %s: %s is in no git checkout", dir, rev, dir)
	}
	cmd := exec.Command("git", "-C", top, "archive", "--format=tar", rev+":"+prefix)
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	out, err := cmd.StdoutPipe()
	if err == nil {
		err = cmd.Start()
	}
	if err != nil {
		return nil, fmt.Errorf("read %s at git revision %s: %w", dir, rev, err)
	}
	fsys, xerr := oci.ExtractTar(out)
	if werr := cmd.Wait(); werr != nil {
		return nil, fmt.Errorf("read %s at git revision %s: %s", dir, rev, strings.TrimSpace(stderr.String()))
	}
	if xerr != nil {
		return nil, fmt.Errorf("read %s at git revision %s: %w", dir, rev, xerr)
	}
	raw, err := fs.ReadFile(fsys, "pacto.yaml")
	if err != nil {
		return nil, fmt.Errorf("git revision %s holds no %s/pacto.yaml", rev, dir)
	}
	c, err := contract.Parse(bytes.NewReader(raw))
	if err != nil {
		return nil, fmt.Errorf("failed to parse %s/pacto.yaml at git revision %s: %w", dir, rev, err)
	}
	matcher, err := ignore.Load(fsys)
	if err != nil {
		return nil, fmt.Errorf("failed to read %s: %w", ignore.IgnoreFileName, err)
	}
	return &contract.Bundle{Contract: c, RawYAML: raw, FS: ignore.FS(fsys, matcher)}, nil
}
