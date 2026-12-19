package cli

import (
	"net/http"
	"path/filepath"
	"strings"
	"testing"

	"github.com/trianalab/pacto/v5/internal/app"
	"github.com/trianalab/pacto/v5/internal/testutil"
	"github.com/trianalab/pacto/v5/pkg/contract"
	"github.com/trianalab/pacto/v5/pkg/dashboard"
	"github.com/trianalab/pacto/v5/pkg/fleet"
)

// trapKube points KUBECONFIG at a cluster that fails the test on any
// request: a plan that read the cluster with the server's own identity
// for the repository would reach it.
func trapKube(t *testing.T) {
	t.Helper()
	srv := testutil.NewServer(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		t.Errorf("the server's own kubeconfig was read: %s %s", r.Method, r.URL.Path)
		w.WriteHeader(http.StatusForbidden)
	}))
	cfg := filepath.Join(t.TempDir(), "kubeconfig")
	mustWriteFile(t, cfg, "apiVersion: v1\nkind: Config\ncurrent-context: own\nclusters:\n- name: own\n  cluster:\n    server: "+srv.URL+
		"\ncontexts:\n- name: own\n  context:\n    cluster: own\n    user: own\nusers:\n- name: own\n  user: {}\n")
	t.Setenv("KUBECONFIG", cfg)
}

func TestDashboardPlanNeverCallsNewK8s(t *testing.T) {
	h := newDeclareHost(t, true, true)
	trapKube(t)
	w := wl
	w.Repositories = []fleet.InferredRepository{{URL: "git@github.com:acme/invoices.git"}}
	ans, err := h.d.Plan(h.req(), w, dashboard.DeclareInput{})
	if err != nil || ans.Plan == nil || ans.Plan.Repository == nil || ans.Plan.Repository.URL != "https://github.com/acme/invoices" ||
		!strings.Contains(ans.Plan.Record.Text, "rung: gitops") {
		t.Fatalf("%v %+v", err, ans)
	}
	// What the view hides never answers; why reaches the panel.
	ans, _ = h.d.Plan(h.req(), wl, dashboard.DeclareInput{})
	if ans.Plan.Repository != nil || len(ans.Plan.RepositoryTried) != 4 || ans.Plan.RepositoryTried[1].Reason != "no GitOps source lists this workload" {
		t.Fatalf("%+v", ans.Plan)
	}
}

func TestDeclarePlanPrintsRepositoryLine(t *testing.T) {
	noKube(t)
	var got app.DeclareRequest
	p := declarePlanFixture()
	p.Repository = &contract.InferredSourceRepository{URL: "https://github.com/acme/invoices", Rung: contract.RepositoryRungSigned,
		Signer: "https://github.com/acme/invoices/.github/workflows/ci.yml@refs/heads/main", Folder: "deploy", FolderRung: contract.RepositoryRungGitOps}
	out, _, err := runRoot(t, declareDeps(t, &got, p, nil, nil), nil, "block", "plan", "service", "--start", "workload:invoices")
	want := "inferredFrom k8s:billing/Deployment/invoices (cluster 3f1c)\n" +
		"repository: github.com/acme/invoices (signed provenance, workflow ci.yml@refs/heads/main), folder: deploy/ (GitOps source)\n"
	if err != nil || !strings.Contains(out, want) || strings.Contains(out, "tried") {
		t.Fatalf("%v\n%s", err, out)
	}
}

func TestDeclarePlanPrintsTriedRungs(t *testing.T) {
	noKube(t)
	var got app.DeclareRequest
	p := declarePlanFixture()
	p.RepositoryTried = []app.RungNote{{Rung: "signed-provenance", Reason: "2 signed repositories"}, {Rung: "gitops", Reason: "no GitOps source lists this workload"}}
	out, _, err := runRoot(t, declareDeps(t, &got, p, nil, nil), nil, "block", "plan", "service", "--start", "workload:invoices")
	want := "repository: unknown\n  tried signed-provenance: 2 signed repositories\n  tried gitops: no GitOps source lists this workload\n"
	if err != nil || !strings.Contains(out, want) {
		t.Fatalf("%v\n%s", err, out)
	}
	// A plan that tried nothing (an accepted draft's) prints no repository line.
	p.RepositoryTried = nil
	if out, _, _ = runRoot(t, declareDeps(t, &got, p, nil, nil), nil, "block", "plan", "service", "--start", "workload:invoices"); strings.Contains(out, "repository:") {
		t.Fatalf("%s", out)
	}
}

func TestDeclareFlagsPR(t *testing.T) {
	noKube(t)
	var got app.DeclareRequest
	prEnv(t, "tok")
	_, _, err := runRoot(t, declareDeps(t, &got, prPlanFixture(), nil, nil), nil, "block", "plan", "service", "--start", "workload:invoices",
		"--pr", "--repository", "https://github.com/acme/invoices", "--folder", "deploy", "--repo-map", "repos.yaml")
	if err != nil || !got.PR || got.Repository != "https://github.com/acme/invoices" || got.Folder != "deploy" || got.RepoMap != "repos.yaml" {
		t.Fatalf("%v %+v", err, got)
	}
	cmd := newBlockPlanCommand(app.NewService(nil, nil), nil, defaultDeps())
	for _, f := range []string{"pr", "repository", "folder", "repo-map"} {
		if !strings.Contains(cmd.Flags().FlagUsages(), "--"+f) {
			t.Errorf("--help lists no --%s", f)
		}
	}
}
