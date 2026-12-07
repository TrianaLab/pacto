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
# The real _shared_objects and the records it writes are sorted (C order):
# comm and diff read them so, and GNU comm refuses unsorted input.
_shared_objects() { LC_ALL=C sort -u "$T/now"; }
for f in "$T/st/objects" "$T/st/install/objects" "$T/st/install/fingerprint"; do
  [ ! -f "$f" ] || LC_ALL=C sort -u -o "$f" "$f"
done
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
		if err := os.MkdirAll(filepath.Dir(filepath.Join(dir, name)), 0o755); err != nil {
			t.Fatal(err)
		}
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

// installStubs stand in for helm (the release now at revision 3) and for the
// pods' readiness, so shared_reset can bring back an install recorded at
// revision 2.
const installStubs = `helm() { echo "helm $*" >> "$T/log"; [ "$1" != history ] || echo '[{"revision":3}]'; }
_shared_pods_ready() { :; }
`

const installRecord = sharedRecord + "-|namespaces/pacto\npacto|secrets/sh.helm.release.v1.op.v1\npacto|secrets/sh.helm.release.v1.op.v2\n"

// installFiles is a cluster recorded fresh, then with the install op at
// revision 2 in pacto, and now holding what a scenario added to it.
func installFiles(now string) map[string]string {
	return map[string]string{
		"st/objects": sharedRecord, "st/config": "none\n", "st/kube-system": "cm\n", "ks": "cm\n", "st/certs.d": "",
		"st/install/objects": installRecord, "st/install/fingerprint": sharedRecord + "-|namespaces/pacto\n",
		"st/install/release": "op pacto 2\n", "st/install/restart": "pacto\n", "st/install/key": "k1\n",
		"st/install/work/keys/ca.crt": "ca\n", "now": now,
	}
}

// TestSharedResetBringsTheInstallBack: after a scenario on an install the
// group shares, shared_reset rolls the release back to the recorded revision,
// deletes what the scenario added but the release's own records, restarts the
// pods of the recorded namespaces and keeps the install.
func TestSharedResetBringsTheInstallBack(t *testing.T) {
	now := installRecord + "pacto|secrets/sh.helm.release.v1.op.v3\npacto|configmaps/added\n-|namespaces/shop\n"
	out := runShared(t, installFiles(now), installStubs+`shared_reset; [ -d "$T/st/install" ] && echo "install kept"`)
	for _, want := range []string{
		"helm rollback op 2 -n pacto",
		"kubectl -n pacto delete configmaps/added",
		"kubectl delete namespaces/shop",
		"kubectl -n pacto delete pod -l app notin (crossplane,crossplane-rbac-manager)",
		"reset to its install", "install kept",
	} {
		if !strings.Contains(out, want) {
			t.Errorf("missing %q:\n%s", want, out)
		}
	}
	if strings.Contains(out, "delete secrets/sh.helm.release") || strings.Contains(out, "cluster deleted") {
		t.Errorf("the release's records or the cluster went:\n%s", out)
	}
}

// TestSharedResetDropsAnInstallItCannotBringBack: an object of the install a
// scenario changed drops the install and deletes the cluster: a profile
// platform install reset to fresh does not install again on it.
func TestSharedResetDropsAnInstallItCannotBringBack(t *testing.T) {
	files := installFiles(installRecord + "default|secrets/changed\n")
	files["st/install/objects"] = installRecord + "default|secrets/changed\n"
	out := runShared(t, files, installStubs+`shared_reset; [ -d "$T/st/install" ] || echo "install gone"`)
	for _, want := range []string{"deleted, install dropped, default|secrets/changed changed", "cluster deleted", "install gone"} {
		if !strings.Contains(out, want) {
			t.Errorf("missing %q:\n%s", want, out)
		}
	}
}

// TestSharedInstallReusedOnlyForItsKey: the next scenario reuses the install
// it keys, with a copy of the scratch directory the install left; another key
// resets the cluster to fresh and installs, as does sharing turned off.
func TestSharedInstallReusedOnlyForItsKey(t *testing.T) {
	for name, c := range map[string]struct {
		call   string
		reused bool
	}{
		"same key":       {`shared_install k1 && cat "$WORK/keys/ca.crt"`, true},
		"another key":    {`shared_install k2 || echo "installs"`, false},
		"sharing is off": {`PACTO_KIND_SHARE_INSTALL=0 shared_install k1 || echo "installs"`, false},
	} {
		t.Run(name, func(t *testing.T) {
			out := runShared(t, installFiles(installRecord), installStubs+c.call)
			if c.reused != strings.Contains(out, "install reused") || c.reused != strings.Contains(out, "ca\n") || c.reused == strings.Contains(out, "installs") {
				t.Errorf("reused = %v wanted:\n%s", c.reused, out)
			}
			if name == "another key" && !strings.Contains(out, "kubectl delete namespaces/pacto") {
				t.Errorf("another install was not reset to fresh:\n%s", out)
			}
		})
	}
}

// TestSharedInstallRecorded: the first scenario records its install on the
// shared cluster, with the release's revision, the namespaces to restart and
// its scratch directory; with sharing off it records nothing.
func TestSharedInstallRecorded(t *testing.T) {
	files := map[string]string{"st/config": "none\n", "now": installRecord, "w/keys/ca.crt": "ca\n"}
	rec := `WORK="$T/w"; shared_install_record k9 op pacto pacto pacto-delivery; cat "$T/st/install/key" "$T/st/install/release" "$T/st/install/restart" "$T/st/install/work/keys/ca.crt"`
	out := runShared(t, files, installStubs+rec)
	if !strings.Contains(out, "k9\nop pacto 3\npacto pacto-delivery\nca\n") {
		t.Errorf("the install was not recorded:\n%s", out)
	}
	out = runShared(t, files, installStubs+`PACTO_KIND_SHARE_INSTALL=0; `+rec+` 2>/dev/null || echo "none"`)
	if !strings.Contains(out, "none") {
		t.Errorf("an install was recorded with sharing off:\n%s", out)
	}
}
