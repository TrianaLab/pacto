package ci

import (
	"errors"
	"io/fs"
	"regexp"
	"strings"
)

// ponytail: GitHub and GitLab only; other CI systems use examples/ci/any-ci.sh.

// ActionRepo is the repository whose root action.yml every GitHub caller
// pacto ci init writes runs, and whose GitLabTemplate every GitLab include
// names.
const (
	ActionRepo     = "trianalab/pacto"
	GitLabTemplate = "integrations/gitlab/pacto.yml"
)

// Build is the pacto that writes the caller: a release build pins the action
// of its own release by commit, any other build PublishedTag.
type Build struct {
	// Version is the CLI version, vX.Y.Z for a release.
	Version string
	// Commit is the commit the CLI was built from, 40 hex for a release.
	Commit string
}

var (
	releaseVersion = regexp.MustCompile(`^v[0-9]+\.[0-9]+\.[0-9]+$`)
	releaseCommit  = regexp.MustCompile(`^[0-9a-f]{40}$`)
)

// PublishedTag is the newest published release of pacto: the pin a
// development build's caller names, since no major tag exists.
// publishedTagHasAction is whether that release holds action.yml.
// release/scripts/apply-release-plan.mjs writes both from the plan's cli
// release (units.cli.tag of release/release-manifest.json).
const (
	PublishedTag          = "v4.6.1"
	publishedTagHasAction = false
)

// ActionRef is the uses: value of the action b's caller runs: the release
// commit with its version as a comment, which Dependabot bumps, or
// PublishedTag.
func (b Build) ActionRef() string {
	if b.release() {
		return ActionRepo + "@" + b.Commit + " # " + b.Version
	}
	return ActionRepo + "@" + PublishedTag
}

// PinNote says why b's pin does not run yet, "" when it does: a development
// build pins PublishedTag, and the release that tag names may predate
// action.yml.
func (b Build) PinNote() string {
	if b.release() || publishedTagHasAction {
		return ""
	}
	return "the newest release, " + PublishedTag + ", has no action.yml yet; this pin works once the next release is published"
}

// GitLabIncludeURL is the GitLab template of b's release commit, or of
// PublishedTag for any other build: the pin ActionRef uses. Dependabot reads
// no GitLab file, so pacto ci init moves it.
func (b Build) GitLabIncludeURL() string {
	ref := PublishedTag
	if b.release() {
		ref = b.Commit
	}
	return "https://raw.githubusercontent.com/" + ActionRepo + "/" + ref + "/" + GitLabTemplate
}

func (b Build) release() bool {
	return releaseVersion.MatchString(b.Version) && releaseCommit.MatchString(b.Commit)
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
		return ".gitlab-ci.yml", "include:\n  - remote: " + b.GitLabIncludeURL() + "\n"
	}
	return "", ""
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
