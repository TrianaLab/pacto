package cli

import (
	"net/http"
	"path/filepath"
	"strings"
	"testing"

	"github.com/trianalab/pacto/v5/internal/testutil"
)

// argoKubeAt is argoKube whose Deployment runs image and whose Application's
// source is repoURL at deploy.
func argoKubeAt(t *testing.T, image, repoURL string) {
	t.Helper()
	list := func(items ...string) string {
		return `{"kind":"List","apiVersion":"v1","metadata":{},"items":[` + strings.Join(items, ",") + `]}`
	}
	srv := testutil.NewServer(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch r.URL.Path {
		case "/api":
			_, _ = w.Write([]byte(`{"kind":"APIVersions","versions":["v1"]}`))
		case "/apis":
			_, _ = w.Write([]byte(`{"kind":"APIGroupList","groups":[{"name":"apps","versions":[{"groupVersion":"apps/v1","version":"v1"}],` +
				`"preferredVersion":{"groupVersion":"apps/v1","version":"v1"}},{"name":"argoproj.io","versions":[{"groupVersion":"argoproj.io/v1alpha1",` +
				`"version":"v1alpha1"}],"preferredVersion":{"groupVersion":"argoproj.io/v1alpha1","version":"v1alpha1"}}]}`))
		case "/apis/apps/v1/namespaces/billing/deployments":
			_, _ = w.Write([]byte(list(`{"apiVersion":"apps/v1","kind":"Deployment","metadata":{"name":"invoices","namespace":"billing",` +
				`"annotations":{"argocd.argoproj.io/tracking-id":"invoices:apps/Deployment:billing/invoices"}},` +
				`"spec":{"template":{"spec":{"containers":[{"name":"invoices","image":"` + image + `"}]}}}}`)))
		case "/apis/argoproj.io/v1alpha1/namespaces/argocd/applications":
			_, _ = w.Write([]byte(list(`{"apiVersion":"argoproj.io/v1alpha1","kind":"Application","metadata":{"name":"invoices","namespace":"argocd"},` +
				`"spec":{"source":{"repoURL":"` + repoURL + `","path":"deploy"}},` +
				`"status":{"resources":[{"group":"apps","kind":"Deployment","namespace":"billing","name":"invoices"}]}}`)))
		default:
			if r.Method == http.MethodGet && strings.HasSuffix(r.URL.Path, "s") && strings.Contains(r.URL.Path, "/namespaces/") {
				_, _ = w.Write([]byte(list()))
				return
			}
			w.WriteHeader(http.StatusNotFound)
			_, _ = w.Write([]byte(`{"kind":"Status","apiVersion":"v1","status":"Failure","reason":"NotFound","code":404}`))
		}
	}))
	cfg := filepath.Join(t.TempDir(), "kubeconfig")
	mustWriteFile(t, cfg, "apiVersion: v1\nkind: Config\ncurrent-context: own\nclusters:\n- name: own\n  cluster:\n    server: "+srv.URL+
		"\ncontexts:\n- name: own\n  context:\n    cluster: own\n    user: own\nusers:\n- name: own\n  user: {}\n")
	t.Setenv("KUBECONFIG", cfg)
}
