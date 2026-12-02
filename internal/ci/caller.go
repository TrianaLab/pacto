package ci

import (
	"errors"
	"io/fs"
	"reflect"
	"regexp"
	"strings"
)

// ponytail: GitHub and GitLab only; other CI systems use examples/ci/any-ci.sh.

// ActionRepo is the repository whose root action.yml every GitHub caller
// pacto ci init writes runs. The GitLab component still lives in the archived
// pacto-actions repository, at a commit that stays readable.
const (
	ActionRepo          = "trianalab/pacto"
	GitLabComponentRepo = "TrianaLab/pacto-actions"
	GitLabComponentSHA  = "8b64cfe46f01f82a1b990afc5b64a01a73d0f4d0"
)

// Build is the pacto that writes the caller: a release build pins the action
// of its own release by commit, any other build the action's major tag.
type Build struct {
	// Version is the CLI version, vX.Y.Z for a release.
	Version string
	// Commit is the commit the CLI was built from, 40 hex for a release.
	Commit string
}

var (
	releaseVersion = regexp.MustCompile(`^v[0-9]+\.[0-9]+\.[0-9]+$`)
	releaseCommit  = regexp.MustCompile(`^[0-9a-f]{40}$`)
	// moduleMajor is the /vN of this module's path: the action major a
	// development build points at.
	moduleMajor = regexp.MustCompile(`/(v[0-9]+)/`).FindStringSubmatch(reflect.TypeFor[Build]().PkgPath())[1]
)

// ActionRef is the uses: value of the action b's caller runs: the release
// commit with its version as a comment, which Dependabot bumps, or vN.
func (b Build) ActionRef() string {
	if releaseVersion.MatchString(b.Version) && releaseCommit.MatchString(b.Commit) {
		return ActionRepo + "@" + b.Commit + " # " + b.Version
	}
	return ActionRepo + "@" + moduleMajor
}

// The permissions of the two jobs of the GitHub caller. A composite action
// cannot split permissions, so plan (pull requests) and publish (pushes to the
// default branch) are separate jobs: a pull-request run never holds
// packages: write or id-token: write.
const (
	PlanPermissions    = "{contents: read, packages: read, pull-requests: write, checks: write}"
	PublishPermissions = "{contents: read, packages: write, id-token: write}"
)

// Caller is the file pacto ci init writes for platform ("github" or
// "gitlab") and its content: the GitHub workflow whose two jobs run the
// trianalab/pacto action, or the GitLab include entry. Both are empty for any
// other platform.
func Caller(platform string, b Build) (path, content string) {
	switch platform {
	case "github":
		// ponytail: the two-job caller lives only here; a one-job caller with
		// the union map is this one string.
		job := func(name, cond, perms string) string {
			return "  " + name + ":\n" +
				"    if: " + cond + "\n" +
				"    runs-on: ubuntu-latest\n" +
				"    permissions: " + perms + "\n" +
				"    steps:\n" +
				"      - uses: " + b.ActionRef() + "\n"
		}
		return ".github/workflows/pacto.yml", "on: [pull_request, push]\n" +
			"permissions: {}\n" +
			"jobs:\n" +
			job("plan", "github.event_name == 'pull_request'", PlanPermissions) +
			job("publish", "github.ref == format('refs/heads/{0}', github.event.repository.default_branch)", PublishPermissions)
	case "gitlab":
		return ".gitlab-ci.yml", "include:\n  - remote: " + GitLabIncludeURL() + "\n"
	}
	return "", ""
}

// GitLabIncludeURL is the pacto-actions GitLab component at the pinned
// commit: a commit URL never moves.
func GitLabIncludeURL() string {
	return "https://raw.githubusercontent.com/" + GitLabComponentRepo + "/" + GitLabComponentSHA + "/templates/pacto.yml"
}

// DetectPlatform is the CI platform a repository uses: "github" when it has a
// .github folder, "gitlab" when it has .gitlab-ci.yml. Both or neither is an
// error naming --platform.
func DetectPlatform(fsys fs.FS) (string, error) {
	gh, err := fs.Stat(fsys, ".github")
	github := err == nil && gh.IsDir()
	_, err = fs.Stat(fsys, ".gitlab-ci.yml")
	gitlab := err == nil
	switch {
	case github && gitlab:
		return "", errors.New("found both .github/ and .gitlab-ci.yml: pass --platform github|gitlab")
	case github:
		return "github", nil
	case gitlab:
		return "gitlab", nil
	}
	return "", errors.New("found neither .github/ nor .gitlab-ci.yml: pass --platform github|gitlab")
}

// Lines is how many non-blank lines content has: the size #452's
// pactification budget counts.
func Lines(content string) int {
	n := 0
	for l := range strings.SplitSeq(content, "\n") {
		if strings.TrimSpace(l) != "" {
			n++
		}
	}
	return n
}
