package ci

import (
	"bytes"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
)

// RekorNote is what a GitHub caller's keyless publish writes to a public log.
const RekorNote = "Keyless signing records the repository, workflow and commit in the public Rekor log; " +
	"a private repository that must not appear there passes a cosign key as the action's sign-key input or declares publish.sign with a private log."

// InitResult is what Init wrote, or would write: Content is the whole
// resulting file, Lines the size of the caller it adds (the GitLab include
// entry is spliced into the existing file) and Notes what the caller
// discloses, so an agent reading JSON sees what a person reads.
type InitResult struct {
	Platform string   `json:"platform"`
	Path     string   `json:"path"`
	Lines    int      `json:"lines"`
	Content  string   `json:"content"`
	Written  bool     `json:"written"`
	Notes    []string `json:"notes,omitempty"`
}

// InitOptions are the choices of one Init: the platform ("" detects it),
// whether to write and whether to replace a GitHub caller with other content.
type InitOptions struct {
	Platform      string
	DryRun, Force bool
}

// Init writes the caller for the platform of the repository at dir, unless
// o.DryRun, and says what it wrote: pacto ci init and the MCP pacto_ci_init
// share it. It writes only when the file changes, so a caller already in
// place is left as it is. Every read and write goes through a root at dir,
// so a dir that does not exist is an error and a symlink that leaves the
// repository is refused.
func Init(dir string, o InitOptions, b Build) (*InitResult, error) {
	root, err := os.OpenRoot(dir)
	if err != nil {
		return nil, fmt.Errorf("the repository to write the caller into: %w", err)
	}
	defer func() { _ = root.Close() }()
	platform := o.Platform
	if platform == "" {
		if platform, err = DetectPlatform(root.FS()); err != nil {
			return nil, err
		}
	}
	path, content := Caller(platform, b)
	if path == "" {
		return nil, fmt.Errorf("--platform %s: want github or gitlab", platform)
	}
	old, err := root.ReadFile(path)
	exists := err == nil
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return nil, err
	}
	next, err := nextCallerFile(platform, path, old, content, exists, o.Force, b)
	if err != nil {
		return nil, err
	}
	res := &InitResult{Platform: platform, Path: path, Lines: Lines(content), Content: string(next)}
	if platform == "github" {
		res.Notes = []string{RekorNote}
	}
	if n := b.PinNote(); n != "" {
		res.Notes = append(res.Notes, n)
	}
	if o.DryRun || exists && bytes.Equal(old, next) {
		return res, nil
	}
	if err := root.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return nil, err
	}
	res.Written = true
	return res, root.WriteFile(path, next, 0o644)
}

// nextCallerFile is the file at path once the caller is in it: the GitHub
// caller itself, refused over other content without force, or old with the
// GitLab include entry.
func nextCallerFile(platform, path string, old []byte, content string, exists, force bool, b Build) ([]byte, error) {
	if platform == "gitlab" {
		return AddGitLabInclude(old, b.GitLabIncludeURL())
	}
	if exists && !force && !bytes.Equal(old, []byte(content)) {
		return nil, fmt.Errorf("%s exists with other content: review it, then pass --force to replace it", path)
	}
	return []byte(content), nil
}
