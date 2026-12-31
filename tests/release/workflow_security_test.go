package release

import (
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"

	"gopkg.in/yaml.v3"
)

// The CI supply chain, held over every workflow and composite action of the
// repository (the root action.yml has its own, stricter checks in
// action_test.go): every third-party step is pinned by commit, every job runs
// with the least token it needs and says why it needs each write scope, and no
// workflow that runs with a write token or secrets checks out a pull request's
// head. Each rule also runs on a mutated copy that must fail.

// ciFiles is every workflow, composite action and action script, relative
// to root, with its content.
func ciFiles(t *testing.T, root string) map[string][]byte {
	t.Helper()
	out := map[string][]byte{}
	var globbed []string
	for _, g := range []string{".github/workflows/*.yml", ".github/workflows/*.yaml", ".github/actions/*/action.yml", "action.yml"} {
		m, _ := filepath.Glob(filepath.Join(root, g))
		globbed = append(globbed, m...)
	}
	_ = filepath.WalkDir(filepath.Join(root, "integrations", "github-action"), func(p string, e fs.DirEntry, err error) error {
		if err == nil && !e.IsDir() {
			globbed = append(globbed, p)
		}
		return nil
	})
	for _, f := range globbed {
		b, err := os.ReadFile(f)
		if err != nil {
			t.Fatal(err)
		}
		rel, _ := filepath.Rel(root, f)
		out[filepath.ToSlash(rel)] = b
	}
	if len(out) < 10 {
		t.Fatalf("found %d CI files; the globs no longer reach them", len(out))
	}
	return out
}

var (
	// pinnedAnyUses is a local path, a commit-pinned action or reusable
	// workflow with its release as a comment, or a digest-pinned image.
	pinnedAnyUses = regexp.MustCompile(`^(?:\./\S*|[A-Za-z0-9_.-]+/[A-Za-z0-9_./-]+@[0-9a-f]{40} # v[0-9]+(?:\.[0-9]+)*|docker://\S+@sha256:[0-9a-f]{64})$`)
	// unpinnedDownload is a script fetch of a moving release.
	unpinnedDownload = regexp.MustCompile(`releases/latest|/latest/download|@latest\b`)
)

// pinFindings is every unpinned uses: line and every fetch of a moving
// release in files.
func pinFindings(files map[string][]byte) []string {
	var out []string
	for name, b := range files {
		for _, m := range usesLine.FindAllStringSubmatch(string(b), -1) {
			if v := strings.Trim(strings.TrimSpace(m[1]), `"'`); !pinnedAnyUses.MatchString(v) {
				out = append(out, name+": uses "+v)
			}
		}
		for _, l := range strings.Split(string(b), "\n") {
			if t := strings.TrimSpace(l); !strings.HasPrefix(t, "#") && unpinnedDownload.MatchString(t) {
				out = append(out, name+": fetches a moving release: "+t)
			}
		}
	}
	slices.Sort(out)
	return out
}

func TestEveryActionIsPinnedByCommitSHA(t *testing.T) {
	files := ciFiles(t, repoRoot(t))
	if f := pinFindings(files); len(f) > 0 {
		t.Errorf("pin each action by its 40-hex commit with the release as a comment (owner/repo@<sha> # vX), and download releases by version:\n%s", strings.Join(f, "\n"))
	}
	for name, m := range map[string]map[string][]byte{
		"tag":           {"w.yml": []byte("jobs:\n  a:\n    steps:\n      - uses: actions/checkout@v7\n")},
		"no comment":    {"w.yml": []byte("jobs:\n  a:\n    steps:\n      - uses: actions/checkout@3d3c42e5aac5ba805825da76410c181273ba90b1\n")},
		"branch":        {"w.yml": []byte("jobs:\n  a:\n    uses: org/repo/.github/workflows/x.yml@main\n")},
		"image tag":     {"w.yml": []byte("jobs:\n  a:\n    steps:\n      - uses: docker://alpine:3\n")},
		"latest script": {"install.sh": []byte("curl -fsSL https://github.com/x/y/releases/latest/download/z\n")},
	} {
		if len(pinFindings(m)) == 0 {
			t.Errorf("a copy with an unpinned %s passes", name)
		}
	}
}

// unjustifiedWrites is every scope a permissions block grants write with
// no reason: no comment on its own line or above it, and no comment of the
// block naming it. A scalar write-all is never justified.
func unjustifiedWrites(key, n *yaml.Node) []string {
	if n.Kind == yaml.ScalarNode {
		if n.Value == "write-all" {
			return []string{"write-all"}
		}
		return nil
	}
	why := comments(key, n)
	var out []string
	for i := 0; i+1 < len(n.Content); i += 2 {
		k, v := n.Content[i], n.Content[i+1]
		if v.Value == "write" && k.HeadComment+k.LineComment+v.LineComment == "" && !strings.Contains(why, k.Value) {
			out = append(out, k.Value)
		}
	}
	return out
}

// comments is every comment attached to key, its value and the value's
// children: where a permissions block says why it holds each scope.
func comments(key, val *yaml.Node) string {
	var b strings.Builder
	var walk func(*yaml.Node)
	walk = func(n *yaml.Node) {
		b.WriteString(n.HeadComment + "\n" + n.LineComment + "\n" + n.FootComment + "\n")
		for _, c := range n.Content {
			walk(c)
		}
	}
	walk(key)
	walk(val)
	return b.String()
}

// mapValue is the value node of key in mapping n, with its key node.
func mapValue(n *yaml.Node, key string) (*yaml.Node, *yaml.Node) {
	if n == nil || n.Kind != yaml.MappingNode {
		return nil, nil
	}
	for i := 0; i+1 < len(n.Content); i += 2 {
		if n.Content[i].Value == key {
			return n.Content[i], n.Content[i+1]
		}
	}
	return nil, nil
}

// permissionFindings is every way workflow doc breaks the least-privilege
// rule: the workflow grants nothing beyond contents: read, and a job says
// in a comment why it holds each write scope.
func permissionFindings(name string, doc []byte) []string {
	var root yaml.Node
	if err := yaml.Unmarshal(doc, &root); err != nil || len(root.Content) == 0 {
		return []string{name + ": does not parse"}
	}
	top := root.Content[0]
	var out []string
	_, perms := mapValue(top, "permissions")
	switch {
	case perms == nil:
		out = append(out, name+": no workflow-level permissions (a missing map grants the repository default)")
	case perms.Kind == yaml.ScalarNode:
		out = append(out, name+": workflow-level permissions "+perms.Value)
	default:
		for i := 0; i+1 < len(perms.Content); i += 2 {
			if k, v := perms.Content[i].Value, perms.Content[i+1].Value; k != "contents" || v != "read" {
				out = append(out, name+": workflow-level permissions grant "+k+": "+v+"; grant it on the job that needs it")
			}
		}
	}
	_, jobs := mapValue(top, "jobs")
	if jobs == nil {
		return out
	}
	for i := 0; i+1 < len(jobs.Content); i += 2 {
		job := jobs.Content[i].Value
		key, p := mapValue(jobs.Content[i+1], "permissions")
		if p == nil {
			continue
		}
		for _, scope := range unjustifiedWrites(key, p) {
			out = append(out, name+": job "+job+" grants "+scope+" with no comment saying why")
		}
	}
	return out
}

func TestEveryJobDeclaresLeastPermissions(t *testing.T) {
	wfs := readWorkflows(t)
	var all []string
	for name, text := range wfs {
		all = append(all, permissionFindings(name, []byte(text))...)
	}
	slices.Sort(all)
	if len(all) > 0 {
		t.Errorf("every workflow grants contents: read or nothing, and every job write grant carries a comment saying why:\n%s", strings.Join(all, "\n"))
	}
	good := "permissions: {}\njobs:\n  a:\n    permissions:\n      # packages: write pushes the image.\n      packages: write\n"
	if f := permissionFindings("good", []byte(good)); len(f) > 0 {
		t.Fatalf("the rule refuses a correct workflow: %v", f)
	}
	for mutant, doc := range map[string]string{
		"no workflow permissions":  "jobs:\n  a:\n    runs-on: x\n",
		"workflow-level write":     "permissions:\n  contents: write\njobs: {}\n",
		"write-all":                "permissions: write-all\njobs: {}\n",
		"uncommented job write":    "permissions: {}\njobs:\n  a:\n    permissions:\n      packages: write\n",
		"comment names another":    "permissions: {}\njobs:\n  a:\n    permissions:\n      packages: write # pushes the image\n      id-token: write\n",
		"job write-all":            "permissions: {}\njobs:\n  a:\n    permissions: write-all\n",
		"flow map without comment": "permissions: {}\njobs:\n  a:\n    permissions: {contents: read, checks: write}\n",
	} {
		if len(permissionFindings(mutant, []byte(doc))) == 0 {
			t.Errorf("a copy with %s passes", mutant)
		}
	}
}

// triggers is every event name in the on: node of a workflow.
func triggers(top *yaml.Node) []string {
	_, on := mapValue(top, "on")
	if on == nil {
		// yaml.v3 reads a bare on as the key "on"; YAML 1.1 readers as true.
		_, on = mapValue(top, "true")
	}
	if on == nil {
		return nil
	}
	switch on.Kind {
	case yaml.ScalarNode:
		return []string{on.Value}
	case yaml.SequenceNode:
		var out []string
		for _, c := range on.Content {
			out = append(out, c.Value)
		}
		return out
	}
	var out []string
	for i := 0; i < len(on.Content); i += 2 {
		out = append(out, on.Content[i].Value)
	}
	return out
}

var (
	// headRef names the pull request's head in a checkout ref.
	headRef = regexp.MustCompile(`head|github\.event\.|merge`)
	// fetchesHead is a run step that brings a pull request's commits in.
	fetchesHead = regexp.MustCompile(`\bgit\s+(fetch|checkout|pull)\b|\bgh\s+pr\s+checkout\b`)
	// runsCode is a run step that executes something from the working tree.
	runsCode = regexp.MustCompile(`(^|[\s;&|(])(make|npm|npx|yarn|pnpm|go|python3?|node|bash|sh|\./)\b`)
)

// privilegedCheckoutFindings is every step of a pull_request_target or
// workflow_run workflow that checks out a pull request's head, or fetches it
// and runs code: those triggers hold a write token and secrets, so PR code
// must never run under them. A workflow_run job must also refuse runs from
// another repository.
func privilegedCheckoutFindings(name string, doc []byte) []string {
	var root yaml.Node
	if err := yaml.Unmarshal(doc, &root); err != nil || len(root.Content) == 0 {
		return []string{name + ": does not parse"}
	}
	top := root.Content[0]
	on := triggers(top)
	if !slices.Contains(on, "pull_request_target") && !slices.Contains(on, "workflow_run") {
		return nil
	}
	var wf struct {
		Jobs map[string]struct {
			If    string `yaml:"if"`
			Steps []struct {
				Uses string            `yaml:"uses"`
				With map[string]string `yaml:"with"`
				Run  string            `yaml:"run"`
			} `yaml:"steps"`
		} `yaml:"jobs"`
	}
	if err := yaml.Unmarshal(doc, &wf); err != nil {
		return []string{name + ": " + err.Error()}
	}
	var out []string
	for job, j := range wf.Jobs {
		if slices.Contains(on, "workflow_run") && !strings.Contains(j.If, "github.event.workflow_run.head_repository.full_name == github.repository") {
			out = append(out, name+": job "+job+" acts on a workflow_run from any repository")
		}
		for _, s := range j.Steps {
			if strings.HasPrefix(s.Uses, "actions/checkout@") && headRef.MatchString(s.With["ref"]+s.With["repository"]) {
				out = append(out, name+": job "+job+" checks out the pull request head ("+s.With["ref"]+")")
			}
			if fetchesHead.MatchString(s.Run) && runsCode.MatchString(s.Run) {
				out = append(out, name+": job "+job+" fetches a branch and runs code from it")
			}
		}
	}
	slices.Sort(out)
	return out
}

func TestWorkflowsNeverCheckoutPRHeadUnderPullRequestTarget(t *testing.T) {
	wfs := readWorkflows(t)
	privileged := 0
	for name, text := range wfs {
		if f := privilegedCheckoutFindings(name, []byte(text)); len(f) > 0 {
			t.Errorf("%s", strings.Join(f, "\n"))
		}
		if strings.Contains(text, "workflow_run") || strings.Contains(text, "pull_request_target") {
			privileged++
		}
	}
	if privileged == 0 {
		t.Log("no workflow uses pull_request_target or workflow_run")
	}
	guard := "if: github.event.workflow_run.head_repository.full_name == github.repository\n"
	for mutant, doc := range map[string]string{
		"target checkout of the head": "on: pull_request_target\njobs:\n  a:\n    steps:\n      - uses: actions/checkout@x\n        with:\n          ref: ${{ github.event.pull_request.head.sha }}\n",
		"target fetch and make":       "on: [pull_request_target]\njobs:\n  a:\n    steps:\n      - run: |\n          git fetch origin pull/1/head\n          make test\n",
		"workflow_run checkout":       "on:\n  workflow_run:\n    workflows: [x]\njobs:\n  a:\n    " + guard + "    steps:\n      - uses: actions/checkout@x\n        with:\n          ref: ${{ github.event.workflow_run.head_sha }}\n",
		"workflow_run any repository": "on:\n  workflow_run:\n    workflows: [x]\njobs:\n  a:\n    steps:\n      - run: echo hi\n",
	} {
		if len(privilegedCheckoutFindings(mutant, []byte(doc))) == 0 {
			t.Errorf("a copy with a %s passes", mutant)
		}
	}
	ok := "on:\n  workflow_run:\n    workflows: [x]\njobs:\n  a:\n    " + guard + "    steps:\n      - run: |\n          git fetch -q origin \"$REF\"\n          tar -xf ui.tar\n"
	if f := privilegedCheckoutFindings("ok", []byte(ok)); len(f) > 0 {
		t.Errorf("the rule refuses a data-only fetch: %v", f)
	}
}

// A job gated on Dependabot reads both who pushed (github.actor) and who
// opened the pull request: either alone lets a person's commit or another
// author's pull request through the gate.
func TestDependabotGatedJobsCheckAuthorAndPusher(t *testing.T) {
	wfs := readWorkflows(t)
	check := func(name, text string) []string {
		var wf struct {
			Jobs map[string]struct {
				If string `yaml:"if"`
			} `yaml:"jobs"`
		}
		if err := yaml.Unmarshal([]byte(text), &wf); err != nil {
			return []string{name + ": " + err.Error()}
		}
		var out []string
		for job, j := range wf.Jobs {
			if strings.Contains(j.If, "github.actor == 'dependabot[bot]'") != strings.Contains(j.If, "github.event.pull_request.user.login == 'dependabot[bot]'") {
				out = append(out, name+": job "+job+" checks one of actor and author: "+j.If)
			}
		}
		return out
	}
	gated := 0
	for name, text := range wfs {
		if strings.Contains(text, "github.actor == 'dependabot[bot]'") {
			gated++
		}
		for _, f := range check(name, text) {
			t.Error(f)
		}
	}
	if gated < 2 {
		t.Fatalf("found %d Dependabot-gated workflows, want the auto-merge and UI rebuild ones", gated)
	}
	if len(check("m", "jobs:\n  a:\n    if: github.actor == 'dependabot[bot]'\n")) == 0 {
		t.Error("a job gated on the pusher alone passes")
	}
}

// The crossplane CLI ships no signature, and its per-binary .sha256 is
// written before the build rewrites the binary, so it never matches. The
// installer checks the release bundle's checksum instead. ponytail: a
// checksum pinned in this repository is the ceiling until crossplane signs its
// CLI; each version bump adds its row here after checking the bundle checksum
// against cli.crossplane.io by hand.
var crossplaneBundleSHA256 = map[string]map[string]string{
	"v2.4.1": {
		"AMD64": "d533f5475aa1ea94f147b9abc0eda0c9575b4599cdc62f7ef25e496f2629fa07",
		"ARM64": "69efd3c4d81ffa9535334c656bbd4756a5750900df877422f3e3d2dfe82d1c0f",
	},
}

func TestCrossplaneCLIBundleChecksumIsPinnedPerVersion(t *testing.T) {
	b, err := os.ReadFile(filepath.Join(repoRoot(t), ".github", "actions", "setup-crossplane", "action.yml"))
	if err != nil {
		t.Fatal(err)
	}
	text := string(b)
	version := regexp.MustCompile(`CROSSPLANE_VERSION: (\S+)`).FindStringSubmatch(text)
	if version == nil {
		t.Fatal("setup-crossplane no longer pins CROSSPLANE_VERSION")
	}
	for _, arch := range []string{"AMD64", "ARM64"} {
		sum := regexp.MustCompile(`CROSSPLANE_BUNDLE_SHA256_` + arch + `: ([0-9a-f]{64})`).FindStringSubmatch(text)
		if sum == nil {
			t.Fatalf("setup-crossplane no longer pins CROSSPLANE_BUNDLE_SHA256_%s", arch)
		}
		if want := crossplaneBundleSHA256[version[1]][arch]; want != sum[1] {
			t.Errorf("crossplane %s pins %s bundle sha256 %s; this test knows %q: check the bundle checksum on cli.crossplane.io and record it here", version[1], arch, sum[1], want)
		}
	}
	for _, want := range []string{
		`x86_64) arch=amd64 sum="$CROSSPLANE_BUNDLE_SHA256_AMD64" ;;`,
		`aarch64) arch=arm64 sum="$CROSSPLANE_BUNDLE_SHA256_ARM64" ;;`,
		"/bundle/linux_${arch}/crossplane-cli.tar.gz\"",
		`echo "$sum  $tgz" | sha256sum -c -`,
	} {
		if !strings.Contains(text, want) {
			t.Errorf("setup-crossplane no longer downloads and checks the bundle: missing %q", want)
		}
	}
}

// The UI rebuild's privileged half pushes a tar another run produced. It
// takes the branch and commit from the triggering run's event, never from the
// artifact, pushes only onto the commit that run built and refuses a tar
// holding a link or a path outside ui/.
func TestUIRebuildCommitPushesOnlyTheBuiltCommit(t *testing.T) {
	text := readWorkflows(t)["ui-rebuild-commit.yml"]
	problems := func(text string) []string {
		var out []string
		for _, want := range []string{
			"HEAD_REF: ${{ github.event.workflow_run.head_branch }}",
			"HEAD_SHA: ${{ github.event.workflow_run.head_sha }}",
			`[ "$(git rev-parse FETCH_HEAD)" != "$HEAD_SHA" ]`,
			`grep -qvE '^[-d]'`,
			`grep -qvE '^ui(/|$)'`,
			"startsWith(github.event.workflow_run.head_branch, 'dependabot/')",
		} {
			if !strings.Contains(text, want) {
				out = append(out, "missing "+want)
			}
		}
		if strings.Contains(text, "pr-number") {
			out = append(out, "reads the pull request from the artifact")
		}
		return out
	}
	if p := problems(text); len(p) > 0 {
		t.Errorf("ui-rebuild-commit.yml: %v", p)
	}
	if len(problems(strings.Replace(text, "HEAD_REF: ${{ github.event.workflow_run.head_branch }}", "HEAD_REF: ${{ steps.pr.outputs.ref }}", 1)+"\nnum=$(cat _ui_artifact/pr-number)\n")) == 0 {
		t.Error("a copy that reads the branch from the artifact passes")
	}
}
