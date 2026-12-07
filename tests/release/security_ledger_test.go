package release

import (
	"bytes"
	"fmt"
	"io/fs"
	"os"
	"os/exec"
	"path"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"
	"testing/fstest"

	"gopkg.in/yaml.v3"
)

// The release-C security audit records every finding in one committed ledger,
// release/security/release-c-findings.yaml. ledgerProblems is the one checker
// the real ledger and every self-test case below run through, so the self-tests
// check the same rules the committed file passes. Test references resolve at
// grep level against the repository tree: a renamed or deleted test fails the
// gate, which is the point.

const ledgerPath = "release/security/release-c-findings.yaml"

type ledgerRow struct {
	ID       string   `yaml:"id"`
	Source   string   `yaml:"source"`
	Severity string   `yaml:"severity"`
	Actor    string   `yaml:"actor"`
	Scenario string   `yaml:"scenario"`
	Owner    string   `yaml:"owner"`
	Files    []string `yaml:"files"`
	Status   string   `yaml:"status"`
	Fix      string   `yaml:"fix"`
	Tests    []string `yaml:"tests"`
	Mutation string   `yaml:"mutation"`
	Refuter  string   `yaml:"refuter"`
	// Live names the kind cases a later phase adds to check the fix on a live
	// cluster; under SEC_C_FINAL=1 each must resolve like a test.
	Live []string `yaml:"live"`
}

// ledgerRepo is what the checker reads besides the ledger: the tree (for test
// references) and git history (for fix commits cited by SHA).
type ledgerRepo struct {
	tree       fs.FS
	isAncestor func(sha string) bool
	// squashCarried: every ledger line citing the SHA arrived in a
	// squash-merged PR commit, so the branch commit it names is orphaned on
	// purpose and the PR number in that commit's subject is the reference.
	squashCarried func(sha string) bool
}

var (
	ledgerSeverities = []string{"critical", "high", "medium", "low"}
	ledgerStatuses   = []string{"open", "fixed", "refuted"}
	ledgerSources    = regexp.MustCompile(`^(kind-baseline|threat-model:A(1[0-3]|[1-9])|security-review|codeql|govulncheck|npm-audit|trivy|dependency-review|red-team|p12-independent)$`)
	ledgerID         = regexp.MustCompile(`^(S-(0[1-9]|1[0-9]|2[0-8])|SEC-C-[0-9]{3})$`)
	// ledgerPR is a merged pull request's number. Every PR merges with
	// squash, so a feature branch's commits never reach main; a fixed row
	// cites the PR that carried its fix, accepted by syntax (sec-c p12 fixJ).
	ledgerPR = regexp.MustCompile(`^#[1-9][0-9]*$`)
)

func parseLedger(data []byte) ([]ledgerRow, error) {
	var rows []ledgerRow
	dec := yaml.NewDecoder(bytes.NewReader(data))
	dec.KnownFields(true)
	if err := dec.Decode(&rows); err != nil {
		return nil, err
	}
	return rows, nil
}

// ledgerProblems returns every rule the ledger breaks. final is SEC_C_FINAL=1:
// no open row and every kind-baseline finding S-01 to S-28 present.
func ledgerProblems(rows []ledgerRow, repo ledgerRepo, final bool) []string {
	var problems []string
	seen := map[string]bool{}
	for _, r := range rows {
		if seen[r.ID] {
			problems = append(problems, fmt.Sprintf("%s: duplicate id", r.ID))
		}
		seen[r.ID] = true
		problems = append(problems, rowProblems(r, repo, final)...)
	}
	if final {
		for i := 1; i <= 28; i++ {
			if id := fmt.Sprintf("S-%02d", i); !seen[id] {
				problems = append(problems, fmt.Sprintf("%s: kind-baseline finding missing from the ledger", id))
			}
		}
	}
	return problems
}

func rowProblems(r ledgerRow, repo ledgerRepo, final bool) []string {
	var p []string
	for _, msg := range append(fieldProblems(r), statusProblems(r, repo, final)...) {
		p = append(p, r.ID+": "+msg)
	}
	for _, ref := range r.Tests {
		if err := resolveTestRef(repo.tree, ref); err != nil {
			p = append(p, fmt.Sprintf("%s: test %q: %v", r.ID, ref, err))
		}
	}
	for _, ref := range r.Live {
		if err := resolveTestRef(repo.tree, ref); final && err != nil {
			p = append(p, fmt.Sprintf("%s: live check %q: %v", r.ID, ref, err))
		}
	}
	return p
}

func fieldProblems(r ledgerRow) []string {
	var p []string
	if !ledgerID.MatchString(r.ID) {
		p = append(p, "id is neither S-01..S-28 nor SEC-C-NNN")
	}
	if !ledgerSources.MatchString(r.Source) {
		p = append(p, fmt.Sprintf("unknown source %q", r.Source))
	}
	if !slices.Contains(ledgerSeverities, r.Severity) {
		p = append(p, fmt.Sprintf("unknown severity %q", r.Severity))
	}
	if !slices.Contains(ledgerStatuses, r.Status) {
		p = append(p, fmt.Sprintf("unknown status %q", r.Status))
	}
	if r.Actor == "" || r.Scenario == "" || r.Owner == "" || len(r.Files) == 0 {
		p = append(p, "actor, scenario, owner and files are required")
	}
	return p
}

// lastOpenRow is the one finding that stays open until SEC_C_FINAL.
const lastOpenRow = "SEC-C-077"

func statusProblems(r ledgerRow, repo ledgerRepo, final bool) []string {
	var p []string
	switch r.Status {
	case "open":
		// Every finding is closed but SEC-C-077, which closes when the
		// release-C security PR merges (sec-c p12 fixG).
		if final {
			p = append(p, "still open")
		} else if r.ID != lastOpenRow {
			p = append(p, "only "+lastOpenRow+" may stay open")
		}
	case "fixed":
		// The evidence is the cited test in the tree; the fix reference is a
		// merged PR, a commit reachable from HEAD or a branch commit whose
		// row a squash-merged PR carried (no rewrite when the PR opens).
		if !ledgerPR.MatchString(r.Fix) && (r.Fix == "" || !repo.isAncestor(r.Fix) && !repo.squashCarried(r.Fix)) {
			p = append(p, fmt.Sprintf("fix %q is neither a commit reachable from HEAD nor a merged PR (#NNN)", r.Fix))
		}
	case "refuted":
		if r.Refuter == "" {
			p = append(p, "refuted without a refuter line")
		}
	}
	if r.Status != "open" && (len(r.Tests) == 0 || r.Mutation == "") {
		p = append(p, "a closed row needs at least one test and a mutation line")
	}
	return p
}

// resolveTestRef checks that a ledger test reference names a test that exists.
func resolveTestRef(tree fs.FS, ref string) error {
	kind, rest, _ := strings.Cut(ref, ":")
	file, name, _ := strings.Cut(rest, "#")
	switch kind {
	case "kind":
		// A case is a case_<name> function, or a section "case_<name>" of a
		// scenario that runs its cases inline (Decision 5: an existing live
		// scenario is cited, never copied).
		q := regexp.QuoteMeta(name)
		return fileMatches(tree, "tests/acceptance/kind/"+file+".sh",
			regexp.MustCompile(`(?m)^\s*((function\s+)?case_`+q+`\s*\(|section\s+"case_`+q+`")`), name)
	case "chart":
		return fileMatches(tree, "integrations/kubernetes/charts/pacto-operator/"+file,
			regexp.MustCompile(regexp.QuoteMeta(name)), name)
	case "frontend":
		return fileMatches(tree, "pkg/dashboard/frontend/"+file,
			regexp.MustCompile(regexp.QuoteMeta(name)), name)
	}
	return goTestExists(tree, ref)
}

func fileMatches(tree fs.FS, file string, re *regexp.Regexp, name string) error {
	if name == "" {
		return fmt.Errorf("no case name after #")
	}
	data, err := fs.ReadFile(tree, file)
	if err != nil {
		return err
	}
	if !re.Match(data) {
		return fmt.Errorf("%s has no case %q", file, name)
	}
	return nil
}

// goTestExists resolves "pkg/path.TestName" to func TestName( in a Go file of
// that package directory.
func goTestExists(tree fs.FS, ref string) error {
	i := strings.LastIndex(ref, ".")
	if i <= 0 || i == len(ref)-1 {
		return fmt.Errorf("want <package dir>.<TestName>")
	}
	dir, name := ref[:i], ref[i+1:]
	files, err := fs.Glob(tree, path.Join(dir, "*.go"))
	if err != nil || len(files) == 0 {
		return fmt.Errorf("no Go files in %s", dir)
	}
	needle := []byte("func " + name + "(")
	for _, f := range files {
		if data, err := fs.ReadFile(tree, f); err == nil && bytes.Contains(data, needle) {
			return nil
		}
	}
	return fmt.Errorf("no func %s( in %s", name, dir)
}

// TestReleaseCSecurityLedgerIsClosed: the committed ledger is well formed and
// every test it cites exists; with SEC_C_FINAL=1 nothing is open and every
// kind-baseline finding is recorded.
func TestReleaseCSecurityLedgerIsClosed(t *testing.T) {
	root := repoRoot(t)
	data, err := os.ReadFile(filepath.Join(root, ledgerPath))
	if err != nil {
		t.Fatal(err)
	}
	rows, err := parseLedger(data)
	if err != nil {
		t.Fatalf("%s: %v", ledgerPath, err)
	}
	repo := ledgerRepo{
		tree: os.DirFS(root),
		isAncestor: func(sha string) bool {
			return exec.Command("git", "-C", root, "merge-base", "--is-ancestor", sha, "HEAD").Run() == nil
		},
		squashCarried: squashCarriedFixes(t, root),
	}
	for _, p := range ledgerProblems(rows, repo, os.Getenv("SEC_C_FINAL") == "1") {
		t.Error(p)
	}
}

// squashPR is the subject GitHub gives a squash merge: the PR title ending in
// "(#NNN)".
var squashPR = regexp.MustCompile(`\(#[1-9][0-9]*\)$`)

// squashCarriedFixes blames the ledger at HEAD: a fix SHA is carried when
// every "fix:" line citing it was last written by a squash-merge commit.
// ponytail: trusts the "(#NNN)" subject suffix; the cited tests stay the
// evidence, this only keeps squash merges from orphaning the reference.
func squashCarriedFixes(t *testing.T, root string) func(string) bool {
	t.Helper()
	out, err := exec.Command("git", "-C", root, "blame", "--line-porcelain", "HEAD", "--", ledgerPath).Output()
	if err != nil {
		t.Fatalf("git blame %s: %v", ledgerPath, err)
	}
	carried := map[string]bool{}
	var summary string
	for _, line := range strings.Split(string(out), "\n") {
		if s, ok := strings.CutPrefix(line, "summary "); ok {
			summary = s
			continue
		}
		content, ok := strings.CutPrefix(line, "\t")
		if !ok {
			continue
		}
		if fix, ok := strings.CutPrefix(strings.TrimSpace(content), "fix: "); ok {
			fix = strings.Trim(fix, `"'`)
			prev, seen := carried[fix]
			carried[fix] = squashPR.MatchString(summary) && (prev || !seen)
		}
	}
	return func(sha string) bool { return carried[sha] }
}

// TestReleaseCSecurityLedgerSelfTest feeds the checker in-memory ledgers, one
// per rule, and asserts each breaks exactly the rule it was built to break.
func TestReleaseCSecurityLedgerSelfTest(t *testing.T) {
	tree := fstest.MapFS{
		"pkg/delivery/gate_test.go":                                          {Data: []byte("package delivery\nfunc TestGateHolds(t *testing.T) {}\n")},
		"tests/acceptance/kind/security-attacks.sh":                          {Data: []byte("case_author_cannot_approve() {\n}\n")},
		"tests/acceptance/kind/producer-install.sh":                          {Data: []byte("section \"case_object_with_clusterrole_composes_nothing\"\nsection \"case_x_later\" # case_y\n")},
		"integrations/kubernetes/charts/pacto-operator/tests/rbac_test.yaml": {Data: []byte("  - it: installer only at platform\n")},
		"pkg/dashboard/frontend/src/x.test.ts":                               {Data: []byte("it('renders child names as text', () => {})\n")},
	}
	repo := ledgerRepo{
		tree:          tree,
		isAncestor:    func(sha string) bool { return sha == "abc123" },
		squashCarried: func(sha string) bool { return sha == "f00d" },
	}
	fixed := ledgerRow{
		ID: "SEC-C-001", Source: "threat-model:A2", Severity: "high", Actor: "A2",
		Scenario: "author approves own change -> unreviewed promotion", Owner: "511-S9",
		Files: []string{"pkg/delivery/gate.go"}, Status: "fixed", Fix: "abc123",
		Tests: []string{
			"pkg/delivery.TestGateHolds",
			"kind:security-attacks#author_cannot_approve",
			"chart:tests/rbac_test.yaml#installer only at platform",
			"frontend:src/x.test.ts#renders child names as text",
		},
		Mutation: "dropped the author check; TestGateHolds went red",
	}
	with := func(edit func(*ledgerRow)) ledgerRow {
		r := fixed
		r.Tests = slices.Clone(fixed.Tests)
		edit(&r)
		return r
	}
	allKB := func() []ledgerRow {
		var rows []ledgerRow
		for i := 1; i <= 28; i++ {
			rows = append(rows, with(func(r *ledgerRow) { r.ID = fmt.Sprintf("S-%02d", i); r.Source = "kind-baseline" }))
		}
		return rows
	}

	cases := []struct {
		name  string
		rows  []ledgerRow
		final bool
		want  string // substring of the only problem; "" means no problem
	}{
		{"empty ledger passes", nil, false, ""},
		{"well-formed fixed row passes", []ledgerRow{fixed}, false, ""},
		{"all kind-baseline rows closed pass final", allKB(), true, ""},
		{"duplicate id", []ledgerRow{fixed, fixed}, false, "duplicate id"},
		{"closed row without a test", []ledgerRow{with(func(r *ledgerRow) { r.Tests = nil })}, false, "at least one test"},
		{"closed row without a mutation", []ledgerRow{with(func(r *ledgerRow) { r.Mutation = "" })}, false, "mutation line"},
		{"unresolvable Go test", []ledgerRow{with(func(r *ledgerRow) { r.Tests[0] = "pkg/delivery.TestGone" })}, false, "no func TestGone("},
		{"unresolvable kind case", []ledgerRow{with(func(r *ledgerRow) { r.Tests[1] = "kind:security-attacks#nope" })}, false, `no case "nope"`},
		{"kind case run as a section", []ledgerRow{with(func(r *ledgerRow) { r.Tests[1] = "kind:producer-install#object_with_clusterrole_composes_nothing" })}, false, ""},
		{"kind case named in a comment only", []ledgerRow{with(func(r *ledgerRow) { r.Tests[1] = "kind:producer-install#y" })}, false, `no case "y"`},
		{"kind section prefix is no case", []ledgerRow{with(func(r *ledgerRow) { r.Tests[1] = "kind:producer-install#x" })}, false, `no case "x"`},
		{"unresolvable helm case", []ledgerRow{with(func(r *ledgerRow) { r.Tests[2] = "chart:tests/rbac_test.yaml#gone" })}, false, `no case "gone"`},
		{"missing test file", []ledgerRow{with(func(r *ledgerRow) { r.Tests[3] = "frontend:src/y.test.ts#a" })}, false, "y.test.ts"},
		{"fix neither reachable nor a PR", []ledgerRow{with(func(r *ledgerRow) { r.Fix = "deadbeef" })}, false, "neither a commit reachable from HEAD nor a merged PR"},
		{"squash-merged row cites its PR", []ledgerRow{with(func(r *ledgerRow) { r.Fix = "#646" })}, false, ""},
		{"branch commit a squash merge carried", []ledgerRow{with(func(r *ledgerRow) { r.Fix = "f00d" })}, false, ""},
		{"malformed PR reference", []ledgerRow{with(func(r *ledgerRow) { r.Fix = "#64a" })}, false, "neither a commit reachable from HEAD nor a merged PR"},
		{"refuted without refuter", []ledgerRow{with(func(r *ledgerRow) { r.Status = "refuted"; r.Fix = "" })}, false, "without a refuter"},
		{"missing owner", []ledgerRow{with(func(r *ledgerRow) { r.Owner = "" })}, false, "owner and files are required"},
		{"unknown severity", []ledgerRow{with(func(r *ledgerRow) { r.Severity = "urgent" })}, false, "unknown severity"},
		{"bad id", []ledgerRow{with(func(r *ledgerRow) { r.ID = "S-29" })}, false, "neither S-01..S-28"},
		{"open SEC-C-077 allowed before final", []ledgerRow{with(func(r *ledgerRow) { r.ID = "SEC-C-077"; r.Status = "open"; r.Tests = nil; r.Mutation = "" })}, false, ""},
		{"any other open row", []ledgerRow{with(func(r *ledgerRow) { r.Status = "open"; r.Tests = nil; r.Mutation = "" })}, false, "only SEC-C-077 may stay open"},
		{"open row under SEC_C_FINAL", append(allKB()[1:], with(func(r *ledgerRow) { r.ID = "S-01"; r.Status = "open" })), true, "still open"},
		{"missing S-xx under SEC_C_FINAL", allKB()[1:], true, "S-01: kind-baseline finding missing"},
		{"live check pending before final", []ledgerRow{with(func(r *ledgerRow) { r.Live = []string{"kind:security-attacks#later"} })}, false, ""},
		{"live check missing under SEC_C_FINAL", append(allKB()[1:], with(func(r *ledgerRow) { r.ID = "S-01"; r.Live = []string{"kind:security-attacks#later"} })), true, `live check "kind:security-attacks#later"`},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got := ledgerProblems(tc.rows, repo, tc.final)
			if tc.want == "" {
				if len(got) != 0 {
					t.Fatalf("want no problem, got %q", got)
				}
				return
			}
			if len(got) != 1 || !strings.Contains(got[0], tc.want) {
				t.Fatalf("want exactly one problem containing %q, got %q", tc.want, got)
			}
		})
	}
}

// TestSquashCarriedFixes: a row a squash-merge commit wrote carries its branch
// SHA; one a plain branch commit wrote, or one cited also by a plain commit,
// does not.
func TestSquashCarriedFixes(t *testing.T) {
	root := t.TempDir()
	git := func(args ...string) {
		t.Helper()
		cmd := exec.Command("git", append([]string{"-C", root, "-c", "user.name=t", "-c", "user.email=t@t", "-c", "commit.gpgsign=false"}, args...)...)
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("git %v: %v\n%s", args, err, out)
		}
	}
	commit := func(ledger, subject string) {
		t.Helper()
		if err := os.MkdirAll(filepath.Join(root, filepath.Dir(ledgerPath)), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(root, ledgerPath), []byte(ledger), 0o644); err != nil {
			t.Fatal(err)
		}
		git("add", ".")
		git("commit", "-q", "-m", subject)
	}
	git("init", "-q")
	commit("  fix: aaa111\n  fix: \"bbb222\"\n", "feat: wave (#452) (#700)")
	commit("  fix: aaa111\n  fix: \"bbb222\"\n  fix: ccc333\n  fix: bbb222\n", "fix: on a branch")
	carried := squashCarriedFixes(t, root)
	for sha, want := range map[string]bool{"aaa111": true, "bbb222": false, "ccc333": false} {
		if got := carried(sha); got != want {
			t.Errorf("carried(%s) = %v, want %v", sha, got, want)
		}
	}
}

// TestReleaseCSecurityLedgerRejectsUnknownFields: a typo in a field name is a
// parse error, never a silently empty field.
func TestReleaseCSecurityLedgerRejectsUnknownFields(t *testing.T) {
	if _, err := parseLedger([]byte("- id: S-01\n  stauts: fixed\n")); err == nil {
		t.Fatal("want an error for the unknown field stauts")
	}
}

// TestLedgerJobsCheckOutFullHistory: every CI job that runs tests/release
// (make ci-gates, make artifact-drift) checks out the whole history, or the
// ledger cannot find the fix commits.
func TestLedgerJobsCheckOutFullHistory(t *testing.T) {
	data, err := os.ReadFile(filepath.Join(repoRoot(t), ".github/workflows/ci.yml"))
	if err != nil {
		t.Fatal(err)
	}
	var wf struct {
		Jobs map[string]struct {
			Steps []struct {
				Uses string         `yaml:"uses"`
				Run  string         `yaml:"run"`
				With map[string]any `yaml:"with"`
			} `yaml:"steps"`
		} `yaml:"jobs"`
	}
	if err := yaml.Unmarshal(data, &wf); err != nil {
		t.Fatal(err)
	}
	found := 0
	for name, job := range wf.Jobs {
		runsLedger, full := false, false
		for _, s := range job.Steps {
			runsLedger = runsLedger || strings.Contains(s.Run, "make ci-gates") || strings.Contains(s.Run, "make artifact-drift")
			if strings.HasPrefix(s.Uses, "actions/checkout@") {
				full = fmt.Sprint(s.With["fetch-depth"]) == "0"
			}
		}
		if runsLedger {
			found++
			if !full {
				t.Errorf("job %s runs tests/release from a shallow checkout: set fetch-depth: 0", name)
			}
		}
	}
	if found < 2 {
		t.Fatalf("found %d jobs that run tests/release, want ci-gates and artifact-drift", found)
	}
}
