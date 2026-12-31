// Command ciselect picks the CI jobs a pull request needs: the Go packages it
// affects (the reverse closure of `go list` over both modules), the kind
// scenarios whose inputs it touches, the frontend unit tests related to it and
// the browser shards it needs. ci.yml's changes job pipes the changed files in
// and passes the result to every job through GITHUB_OUTPUT.
//
//	git diff --name-only HEAD^1 HEAD | go run ./tests/ciselect
//	go run ./tests/ciselect -gen   # regenerate .github/ci-selection{,-dashboard}.json
//
// Run it from the repository root.
package main

import (
	"bufio"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"log"
	"os"
	"os/exec"
	"strconv"
	"strings"
)

const txnFile = "release/release-transaction.json"

func main() {
	log.SetFlags(0)
	gen := flag.Bool("gen", false, "regenerate "+mapFile+" and "+dashFile+" and exit")
	flag.Parse()
	if *gen {
		m, err := generate(".")
		if err == nil {
			err = writeMap(".", m)
		}
		if err != nil {
			log.Fatal(err)
		}
		return
	}
	m, err := readMap(".")
	if err != nil {
		log.Fatal(err)
	}
	changed := readLines(os.Stdin)
	if spec := os.Getenv("PACTO_CI_SCENARIOS"); spec != "" {
		r, err := targeted(spec, m)
		if err != nil {
			log.Fatal(err)
		}
		emit(changed, r)
		return
	}
	name := os.Getenv("GITHUB_EVENT_NAME")
	var headTxn, baseTxn []byte
	if name == "merge_group" {
		// A missing file reads as no transaction, as in detect.mjs.
		headTxn, _ = os.ReadFile(txnFile)
		baseTxn, _ = exec.Command("git", "show", os.Getenv("MQ_BASE")+":"+txnFile).Output()
	}
	ev := event{Name: name, VersionPR: versionPR(name, os.Getenv("GITHUB_HEAD_REF"), headTxn, baseTxn), PR: prNumber(os.Getenv("GITHUB_REF"))}
	idx := &index{}
	if fullReason(changed, ev, m) == "" {
		if idx, err = loadIndex("."); err != nil {
			log.Fatal(err)
		}
	}
	emit(changed, sample(selectJobs(changed, ev, idx, m), ev))
}

// prNumber is n of refs/pull/<n>/merge, 0 for any other ref.
func prNumber(ref string) int {
	n, _ := strconv.Atoi(strings.TrimSuffix(strings.TrimPrefix(ref, "refs/pull/"), "/merge"))
	return n
}

// emit writes the outputs to GITHUB_OUTPUT (stdout outside Actions) and the
// summary to the log.
func emit(changed []string, r result) {
	var b strings.Builder
	writeOutputs(&b, r)
	if p := os.Getenv("GITHUB_OUTPUT"); p != "" {
		f, err := os.OpenFile(p, os.O_APPEND|os.O_WRONLY|os.O_CREATE, 0o644)
		if err == nil {
			_, err = f.WriteString(b.String())
			err = errors.Join(err, f.Close())
		}
		if err != nil {
			log.Fatal(err)
		}
	} else {
		fmt.Print(b.String())
	}
	summary(changed, r)
}

func readLines(r io.Reader) []string {
	var out []string
	sc := bufio.NewScanner(r)
	for sc.Scan() {
		if l := strings.TrimSpace(sc.Text()); l != "" {
			out = append(out, l)
		}
	}
	return out
}

// outputs are the step outputs, in the order they are written.
func outputs(r result) [][2]string {
	js := func(v any) string { b, _ := json.Marshal(v); return string(b) }
	if r.KindOwn == nil {
		r.KindOwn = []string{}
	}
	if r.KindGroups == nil {
		r.KindGroups = []group{}
	}
	if r.Functional == nil {
		r.Functional = []legShard{}
	}
	if r.Paths == nil {
		r.Paths = []legShard{}
	}
	return [][2]string{
		{"all", fmt.Sprint(r.All)},
		{"go_root", pkgs(r.All || r.PostMerge, r.GoRoot)},
		{"go_k8s", pkgs(r.All || r.PostMerge, r.GoK8s)},
		{"engine_shards", js(r.EngineShards)},
		{"kind_groups", js(r.KindGroups)},
		{"kind_delivery", fmt.Sprint(len(r.KindOwn) > 0)},
		{"vitest_related", strings.Join(r.VitestRelated, " ")},
		{"dashboard_e2e", js(r.DashboardE2E)},
		{"dashboard_journeys", journeyGrep(r.DashboardJourneys)},
		{"functional", js(r.Functional)},
		{"paths", js(r.Paths)},
		{"version_pr", fmt.Sprint(r.VersionPR)},
		{"targeted", fmt.Sprint(r.Targeted)},
	}
}

// journeyGrep is the Playwright --grep over the journey titles ("[<use case>] happy: ..."): "" runs every journey,
// "none" none.
func journeyGrep(ucs []string) string {
	switch {
	case ucs == nil:
		return ""
	case len(ucs) == 0:
		return "none"
	}
	return `\[(` + strings.Join(ucs, "|") + `)\]`
}

// pkgs is a GO_AFFECTED value: empty runs every package, so a selection that
// affects none says "none", which matches no package.
func pkgs(all bool, p []string) string {
	switch {
	case all:
		return ""
	case len(p) == 0:
		return "none"
	}
	return strings.Join(p, " ")
}

func writeOutputs(b *strings.Builder, r result) {
	for _, kv := range outputs(r) {
		fmt.Fprintf(b, "%s=%s\n", kv[0], kv[1])
	}
}

// summary says what was picked and why, in the job log.
func summary(changed []string, r result) {
	log.Printf("%d changed files", len(changed))
	if r.Sampled {
		log.Printf("a pull request runs a sample of its heavy suites; the merge queue runs them whole: %d kind groups, %d dashboard-e2e shards, %d dashboard-functional shards, %d path-graph parts",
			len(r.KindGroups), len(r.DashboardE2E), len(r.Functional), len(r.Paths))
	}
	if md := skippedJourneys(r.Skipped); md != "" {
		log.Print(md)
		if p := os.Getenv("GITHUB_STEP_SUMMARY"); p != "" {
			f, err := os.OpenFile(p, os.O_APPEND|os.O_WRONLY|os.O_CREATE, 0o644)
			if err == nil {
				_, err = f.WriteString(md + "\n")
				err = errors.Join(err, f.Close())
			}
			if err != nil {
				log.Fatal(err)
			}
		}
	}
	if r.All || r.PostMerge {
		log.Printf("running everything: %s", r.Reason)
		return
	}
	if r.Targeted {
		log.Print(r.Reason)
	}
	log.Printf("affected Go packages: %d core, %d kubernetes; engine shards %v", len(r.GoRoot), len(r.GoK8s), r.EngineShards)
	for _, g := range r.KindGroups {
		log.Printf("kind %s: %v", g.Name, g.Scenarios)
	}
	log.Printf("kind own jobs: %v; vitest related: %v; dashboard-e2e shards: %d", r.KindOwn, r.VitestRelated, len(r.DashboardE2E))
}

// skippedJourneys is the run summary's line naming each journeys shard the
// pull request's sample does not run, or "" when it runs them all: their specs
// gate only in the merge queue and the nightly run, and a spec there that lags
// the product shows up here before the queue refuses the merge.
func skippedJourneys(skipped []legShard) string {
	var names []string
	for _, x := range skipped {
		if x.Leg == "journeys" {
			names = append(names, fmt.Sprintf("%d/%d", x.Shard, x.Of))
		}
	}
	if len(names) == 0 {
		return ""
	}
	return "**Journey shards this pull request does not run** (the merge queue and the nightly run run them): " + strings.Join(names, ", ")
}
