package main

import (
	"strings"
	"testing"
)

const auditLog = `{"verb":"create","stageTimestamp":"2026-01-01T00:00:05.5Z","user":{"username":"system:serviceaccount:ob:op"},"objectRef":{"resource":"pactos","namespace":"ob","name":"a"}}
{"verb":"get","user":{"username":"system:serviceaccount:ob:op"},"objectRef":{"resource":"pactos","namespace":"x"}}
{"verb":"create","user":{"username":"system:serviceaccount:ob:op"},"objectRef":{"resource":"subjectaccessreviews"}}
{"verb":"patch","stageTimestamp":"2026-01-01T00:00:01Z","user":{"username":"system:serviceaccount:ob:op"},"objectRef":{"resource":"pactos","namespace":"ob","name":"b"}}
{"verb":"delete","user":{"username":"system:serviceaccount:other:op"},"objectRef":{"resource":"pods","namespace":"x"}}
not json
`

func TestAuditWrites(t *testing.T) {
	f := (&fake{}).on("docker exec c-control-plane cat /var/log/kubernetes/kube-apiserver-audit.log", ok(auditLog))
	tr, msg := outcome(t, `      - auditWrites: {cluster: c, namespace: ob}
      - auditWrites: {cluster: c, namespace: ob, resource: pactos, since: "2026-01-01T00:00:02Z", min: 1, max: 1}
      - auditWrites: {cluster: c, namespace: ob, resource: pactos, min: 2}
      - auditWrites: {cluster: c, namespace: other, resource: pods, max: 0}
`, f)
	if msg != "" || !strings.Contains(tr.out.String(), "PASS: audit log: 3 writes by ServiceAccounts of ob examined, 0 outside ob") ||
		!strings.Contains(tr.out.String(), "1 writes on pactos by ServiceAccounts of ob after 2026-01-01T00:00:02Z") {
		t.Fatalf("%s %s", msg, tr.out.String())
	}
	for name, tc := range map[string]struct{ actions, log, want string }{
		"foreign": {"      - auditWrites: {cluster: c, namespace: other}\n", auditLog, "no ServiceAccount of other writes outside other: got system:serviceaccount:other:op delete pods x/"},
		"none":    {"      - auditWrites: {cluster: c, namespace: nobody}\n", auditLog, "holds a write by a ServiceAccount of nobody"},
		"min":     {"      - auditWrites: {cluster: c, namespace: ob, resource: pactos, since: '2026-01-01T00:00:06Z', min: 1}\n", auditLog, "wrote pactos after 2026-01-01T00:00:06Z within [1, any] times: got 0"},
		"max":     {"      - auditWrites: {cluster: c, namespace: ob, resource: pactos, max: 1}\n", auditLog, "within [any, 1] times: got 2"},
		"since":   {"      - auditWrites: {cluster: c, namespace: ob, resource: pactos, since: yesterday, min: 1}\n", auditLog, `since "yesterday"`},
		"no log":  {"      - auditWrites: {cluster: c, namespace: ob}\n", "", "holds an audit log"},
		"expand":  {"      - auditWrites: {cluster: '${NOPE}', namespace: ob}\n", auditLog, "undefined variable NOPE"},
	} {
		t.Run(name, func(t *testing.T) {
			f := (&fake{}).on("docker exec", ok(tc.log))
			if tc.log == "" {
				f = (&fake{}).on("docker exec", bad("No such container"))
			}
			if fl := newRawRunner(t, steps(tc.actions), f, nil).failure(t); fl == nil || !strings.Contains(fl.Error(), tc.want) {
				t.Fatalf("%v, want %q", fl, tc.want)
			}
		})
	}
	dir := t.TempDir()
	for body, want := range map[string]string{
		"      - auditWrites: {namespace: x}\n":                          "needs the cluster and the namespace",
		"      - auditWrites: {cluster: c, namespace: x, min: 1}\n":      "only the writes on a resource",
		"      - auditWrites: {cluster: c, namespace: x, resource: r}\n": "only the writes on a resource",
	} {
		if _, err := Load(writeScenario(t, dir, "s.yaml", steps(body))); err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("Load: %v, want %q", err, want)
		}
	}
}

func TestNoPactoRBAC(t *testing.T) {
	f := (&fake{}).on("get clusterrole,clusterrolebinding -o name", ok("clusterrole.rbac.authorization.k8s.io/admin\nclusterrole.rbac.authorization.k8s.io/pacto-operator-ns-dashboard-tokenreview\n"))
	tr, msg := outcome(t, "      - noPactoRBAC: {}\n      - noPactoRBAC: {release: r}\n", f)
	if msg != "" || !f.ran("-A -l app.kubernetes.io/instance=r -o name") || !f.ran("get rolebinding -A --field-selector metadata.name=pacto-dashboard") ||
		strings.Count(tr.out.String(), "PASS: release r left no Role") != 1 {
		t.Fatalf("%s %s", msg, tr.out.String())
	}
	for name, tc := range map[string]struct {
		actions string
		f       *fake
		want    string
	}{
		"release":   {"      - noPactoRBAC: {release: r}\n", (&fake{}).on("instance=r", ok("role.rbac.authorization.k8s.io/x\n")), "release r's RBAC is gone: got role"},
		"dashboard": {"      - noPactoRBAC: {release: r}\n", (&fake{}).on("get clusterrole -A --field-selector", ok("clusterrole/pacto-dashboard")), "no clusterrole named pacto-dashboard is left"},
		"list":      {"      - noPactoRBAC: {}\n", (&fake{}).on("get clusterrole,clusterrolebinding", bad("refused")), "kubectl lists the ClusterRoles and bindings: got refused"},
		"left":      {"      - noPactoRBAC: {}\n", (&fake{}).on("get clusterrole,clusterrolebinding", ok("clusterrole.rbac.authorization.k8s.io/pacto-dashboard\n")), "named pacto* is left but a dashboard's TokenReview grant: got clusterrole.rbac.authorization.k8s.io/pacto-dashboard"},
		"expand":    {"      - noPactoRBAC: {release: '${NOPE}'}\n", &fake{}, "undefined variable NOPE"},
	} {
		t.Run(name, func(t *testing.T) {
			if fl := newRawRunner(t, steps(tc.actions), tc.f, nil).failure(t); fl == nil || !strings.Contains(fl.Error(), tc.want) {
				t.Fatalf("%v, want %q", fl, tc.want)
			}
		})
	}
}
