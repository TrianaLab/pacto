package architecture

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// sharedHarness sources lib.sh with the cluster stubbed: the objects listed
// are the file now (kubectl delete drops a line unless its name holds
// "stuck"), the record is the directory st, and every kubectl write and
// cluster deletion is logged.
const sharedHarness = `source "$1"; T="$2"; PACTO_KIND_SHARED=1; CLUSTER=pacto-g
_shared_state() { echo "$T/st"; }
_shared_objects() { cat "$T/now"; }
_shared_kube_system() { cat "$T/ks"; }
_shared_node_dirs() { :; }
_kubeconfig_for_cluster() { :; }
_delete_cluster() { echo "cluster deleted" >> "$T/log"; }
sleep() { :; }
kubectl() {
  echo "kubectl $*" >> "$T/log"
  local ns=-
  if [ "$1" = -n ]; then ns="$2"; shift 2; fi
  [ "$1" = delete ] && [[ "$2" != *stuck* ]] || return 0
  # A namespace takes its objects with it.
  grep -vxF -- "$ns|$2" "$T/now" | { [[ "$2" == namespaces/* ]] && grep -v "^${2#namespaces/}|" || cat; } > "$T/now.tmp"
  mv "$T/now.tmp" "$T/now"
}
`

func runShared(t *testing.T, files map[string]string, call string) string {
	t.Helper()
	dir := t.TempDir()
	if err := os.MkdirAll(filepath.Join(dir, "st"), 0o755); err != nil {
		t.Fatal(err)
	}
	for name, body := range files {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	out, err := exec.Command("bash", "-c", sharedHarness+call, "t", filepath.Join(kindDir(t), "lib.sh"), dir).CombinedOutput() //nolint:gosec // fixed args
	if err != nil {
		t.Fatalf("bash: %v\n%s", err, out)
	}
	log, _ := os.ReadFile(filepath.Join(dir, "log"))
	return string(out) + string(log)
}

const sharedRecord = "-|namespaces/default\n-|namespaces/kube-system\ndefault|configmaps/kube-root-ca.crt\n"

// TestSharedResetDeletesWhatTheRecordLacks: after a scenario of a CI group,
// shared_reset deletes what the fresh cluster did not hold, webhooks first and
// the namespaces before the objects added to recorded ones, and keeps the
// cluster once all of it is gone.
func TestSharedResetDeletesWhatTheRecordLacks(t *testing.T) {
	now := sharedRecord + "-|namespaces/shop\nshop|deployments.apps/web\ndefault|secrets/left\n" +
		"-|customresourcedefinitions.apiextensions.k8s.io/xs.e2e.io\n-|validatingwebhookconfigurations.admissionregistration.k8s.io/hook\n"
	out := runShared(t, map[string]string{
		"st/objects": sharedRecord, "st/config": "none\n", "st/kube-system": "cm\n", "ks": "cm\n", "now": now,
	}, `shared_reset`)
	var order []string
	for line := range strings.SplitSeq(out, "\n") {
		if strings.HasPrefix(line, "kubectl") && strings.Contains(line, " delete ") {
			order = append(order, line)
		}
	}
	want := []string{
		"kubectl delete validatingwebhookconfigurations.admissionregistration.k8s.io/hook --ignore-not-found --wait=false",
		"kubectl delete namespaces/shop --ignore-not-found --wait=false",
		"kubectl -n default delete secrets/left --ignore-not-found --wait=false",
		"kubectl delete customresourcedefinitions.apiextensions.k8s.io/xs.e2e.io --ignore-not-found --wait=false",
	}
	if strings.Join(order, "\n") != strings.Join(want, "\n") {
		t.Errorf("deletes\n%s\nwant\n%s", strings.Join(order, "\n"), strings.Join(want, "\n"))
	}
	if strings.Contains(out, "cluster deleted") || !strings.Contains(out, "reset to fresh") {
		t.Errorf("a cluster brought back to its record was not kept:\n%s", out)
	}
}

// TestSharedResetDeletesWhatItCannotReset: an object that will not go, a
// changed kube-system ConfigMap, a cluster with no record or with an audit log
// is deleted, so the next scenario creates its own.
func TestSharedResetDeletesWhatItCannotReset(t *testing.T) {
	for name, files := range map[string]map[string]string{
		"an object that will not go": {"st/objects": sharedRecord, "st/config": "none\n", "st/kube-system": "cm\n", "ks": "cm\n",
			"now": sharedRecord + "-|clusterroles.rbac.authorization.k8s.io/stuck\n"},
		"a changed kube-system ConfigMap": {"st/objects": sharedRecord, "st/config": "none\n", "st/kube-system": "cm\n", "ks": "coredns hosts\n", "now": sharedRecord},
		"no record":                       {"now": sharedRecord},
		"an audit log":                    {"st/objects": sharedRecord, "st/config": "none\n", "st/audit": "", "st/kube-system": "cm\n", "ks": "cm\n", "now": sharedRecord},
	} {
		t.Run(name, func(t *testing.T) {
			if out := runShared(t, files, `shared_reset`); !strings.Contains(out, "cluster deleted") {
				t.Errorf("the cluster was kept:\n%s", out)
			}
		})
	}
}

// TestSharedClusterReusedOnlyWhenItFits: the next scenario reuses the group's
// cluster unless it asks for another kind config or the cluster writes an
// audit log; a cluster with no record is the scenario's own and is kept.
func TestSharedClusterReusedOnlyWhenItFits(t *testing.T) {
	for name, c := range map[string]struct {
		files   map[string]string
		config  string
		deleted bool
	}{
		"same config":    {map[string]string{"st/config": "none\n"}, "", false},
		"another config": {map[string]string{"st/config": "none\n", "cfg": "kind: Cluster\n"}, "cfg", true},
		"an audit log":   {map[string]string{"st/config": "none\n", "st/audit": ""}, "", true},
		"no record":      {map[string]string{}, "", false},
	} {
		t.Run(name, func(t *testing.T) {
			call := `_shared_drop_unfit`
			if c.config != "" {
				call += ` "$T/` + c.config + `"`
			}
			if out := runShared(t, c.files, call); strings.Contains(out, "cluster deleted") != c.deleted {
				t.Errorf("deleted = %v, want %v:\n%s", !c.deleted, c.deleted, out)
			}
		})
	}
}
