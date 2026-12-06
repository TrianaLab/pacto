package delivery

import (
	"encoding/json"
	"slices"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/trianalab/pacto/v4/pkg/refusal"
	"github.com/trianalab/pacto/v4/pkg/validation"
)

// withProducers is r with file as its producers file.
func withProducers(r validation.ResolvedConfigRef, file string) validation.ResolvedConfigRef {
	fsys := fstest.MapFS{}
	for k, v := range r.OfferingFS.(fstest.MapFS) {
		fsys[k] = v
	}
	fsys["producers.yaml"] = &fstest.MapFile{Data: []byte(file)}
	r.OfferingFS = fsys
	return r
}

// placed is the succeeded provision of to, each change rendering on cid.
func placed(t *testing.T, to Revision) OperationObject {
	op := provisioned(t, to, Succeeded)
	for i := range op.Status.Plan.Provision.Changes {
		op.Status.Plan.Provision.Changes[i].Cluster = "cid"
	}
	op.Spec.Params.PlanDigest = ProvisionPlanDigest(op.Status.Plan.Provision.Changes)
	return op
}

// TestConnectionSecretInServiceNamespace: a claim's connection Secret is
// named like its resource and lives in the Stage's namespace, beside the
// resource the plan creates; an identity output or a control-plane offering
// gives none in it, and an unreadable revision gives none and says why.
func TestConnectionSecretInServiceNamespace(t *testing.T) {
	svc := ServiceRef{Name: "invoices"}
	rev := consumer(c2, "", offeringRef(c3, pgSchema, false))
	want := ResourceName("", "invoices", "database", "staging")
	if got, unread := ConnectionSecrets(svc, rev, "staging"); !slices.Equal(got, []string{want}) || unread != "" {
		t.Fatalf("got %v %q, want %s", got, unread, want)
	}
	c := planProvision(Revision{}, rev, nil).Changes[0]
	if c.Namespace != "team-billing" || c.Name != want {
		t.Fatalf("the resource %s/%s is not where its Secret is", c.Namespace, c.Name)
	}
	keys := withProducers(offeringRef(c3, pgSchema, false), "producers: {staging: "+pgProducer+"}\noutputs: {keys: [host]}\n")
	if got, _ := ConnectionSecrets(svc, consumer(c2, "", keys), "staging"); !slices.Equal(got, []string{want}) {
		t.Fatalf("keys output: got %v", got)
	}
	for _, file := range []string{
		"producers: {staging: " + pgProducer + "}\noutputs: {identity: {serviceAccountField: sa}}\n",
		"producers: {staging: " + pgProducer + "}\nrendersOn: control-plane\noutputs: {keys: [host], secretStore: oci://reg.example/offerings/vault@" + c1 + "}\n",
	} {
		r := withProducers(offeringRef(c3, pgSchema, false), file)
		if got, unread := ConnectionSecrets(svc, consumer(c2, "", r), "staging"); len(got) != 0 || unread != "" {
			t.Errorf("%q: got %v %q", file, got, unread)
		}
	}
	if got, unread := ConnectionSecrets(svc, Revision{Digest: c1Digest, Err: "unreadable"}, "staging"); got != nil ||
		!strings.Contains(unread, "could not be read: unreadable") {
		t.Fatalf("unreadable: got %v %q", got, unread)
	}
}

// TestConnectionPatchExact: the patch is one exact strategic-merge entry
// adding each Secret to a container the workload has: the only one whatever
// its name, else the one named like the service. The same input gives the
// same bytes; no Secret, or containers Pacto could not read, give nothing.
func TestConnectionPatchExact(t *testing.T) {
	svc, w := ServiceRef{Name: "invoices"}, WorkloadRef{Kind: "Deployment", Name: "invoices"}
	p, r := ConnectionPatch(svc, w, []string{"app"}, []string{"a", "b"})
	want := `{"apiVersion":"apps/v1","kind":"Deployment","metadata":{"name":"invoices"},"spec":{"template":{"spec":{"containers":` +
		`[{"envFrom":[{"secretRef":{"name":"a","optional":true}},{"secretRef":{"name":"b","optional":true}}],"name":"app"}]}}}}`
	if r != nil || p["patch"] != want || p["target"].(map[string]any)["kind"] != "Deployment" || p["target"].(map[string]any)["name"] != "invoices" {
		t.Fatalf("one container: got %v %v", p, r)
	}
	p, r = ConnectionPatch(svc, w, []string{"proxy", "invoices", "log"}, []string{"a"})
	want = `{"apiVersion":"apps/v1","kind":"Deployment","metadata":{"name":"invoices"},"spec":{"template":{"spec":{"containers":` +
		`[{"envFrom":[{"secretRef":{"name":"a","optional":true}}],"name":"invoices"}]}}}}`
	if r != nil || p["patch"] != want {
		t.Fatalf("one of several matches: got %v %v", p, r)
	}
	if p, r := ConnectionPatch(svc, w, []string{"app"}, nil); p != nil || r != nil {
		t.Errorf("no Secret: got %v %v", p, r)
	}
	// A Job and a CronJob are patched at their own pod template.
	p, r = ConnectionPatch(svc, WorkloadRef{Kind: "Job", Name: "migrate"}, []string{"run"}, []string{"a"})
	want = `{"apiVersion":"batch/v1","kind":"Job","metadata":{"name":"migrate"},"spec":{"template":{"spec":{"containers":` +
		`[{"envFrom":[{"secretRef":{"name":"a","optional":true}}],"name":"run"}]}}}}`
	if r != nil || p["patch"] != want || p["target"].(map[string]any)["kind"] != "Job" {
		t.Fatalf("Job: got %v %v", p, r)
	}
	p, r = ConnectionPatch(svc, WorkloadRef{Kind: "CronJob", Name: "nightly"}, []string{"run"}, []string{"a"})
	want = `{"apiVersion":"batch/v1","kind":"CronJob","metadata":{"name":"nightly"},"spec":{"jobTemplate":{"spec":{"template":{"spec":` +
		`{"containers":[{"envFrom":[{"secretRef":{"name":"a","optional":true}}],"name":"run"}]}}}}}}`
	if r != nil || p["patch"] != want || p["target"].(map[string]any)["name"] != "nightly" {
		t.Fatalf("CronJob: got %v %v", p, r)
	}
}

// TestConnectionPatchUnreadIsNeverOmitted: no container, or a kind whose pod
// template Pacto does not know, is ConnectionContainersUnread naming the
// workload and why, never a patch left out in silence.
func TestConnectionPatchUnreadIsNeverOmitted(t *testing.T) {
	svc := ServiceRef{Name: "invoices"}
	for w, why := range map[WorkloadRef]string{
		{Kind: "Deployment", Name: "invoices"}: "it lists no container",
		{Kind: "Rollout", Name: "invoices"}:    "Pacto does not know where a Rollout holds its pod template",
	} {
		p, r := ConnectionPatch(svc, w, nil, []string{"a"})
		if p != nil || r == nil || r.Code != refusal.ConnectionContainersUnread || r.CLI == "" ||
			r.Message != "Pacto cannot read the containers of "+w.Kind+" invoices, so it cannot tell which one takes the connection Secrets: "+why {
			t.Errorf("%v: got %v %+v", w, p, r)
		}
	}
}

// TestConnectionPatchRefusesAmbiguousContainer: several containers and none
// named like the service is ConnectionContainerAmbiguous, naming the
// containers and what to rename, and no patch.
func TestConnectionPatchRefusesAmbiguousContainer(t *testing.T) {
	p, r := ConnectionPatch(ServiceRef{Name: "invoices"}, WorkloadRef{Kind: "Deployment", Name: "invoices"}, []string{"app", "proxy"}, []string{"a"})
	if p != nil || r == nil || r.Code != refusal.ConnectionContainerAmbiguous || r.CLI == "" ||
		r.Message != "Deployment invoices has containers app, proxy and none is named invoices, so Pacto cannot tell which one "+
			"takes the connection Secrets a: rename that container to invoices" {
		t.Fatalf("got %v %+v", p, r)
	}
}

// TestConnectionPatchNeverAddsAContainer: the merge is keyed on the
// container name, so it adds a container, one with no image, exactly when
// the name it patches is not one the workload has. Whatever the containers,
// every patch names one of them.
func TestConnectionPatchNeverAddsAContainer(t *testing.T) {
	svc, w := ServiceRef{Name: "invoices"}, WorkloadRef{Kind: "Deployment", Name: "invoices"}
	for _, containers := range [][]string{nil, {"invoices"}, {"app"}, {"app", "invoices"}, {"app", "proxy"}, {"a", "b", "c"}} {
		p, _ := ConnectionPatch(svc, w, containers, []string{"s"})
		if p == nil {
			continue
		}
		var doc struct {
			Spec struct {
				Template struct {
					Spec struct {
						Containers []map[string]any `json:"containers"`
					} `json:"spec"`
				} `json:"template"`
			} `json:"spec"`
		}
		if err := json.Unmarshal([]byte(p["patch"].(string)), &doc); err != nil {
			t.Fatal(err)
		}
		got := doc.Spec.Template.Spec.Containers
		if len(got) != 1 || !slices.Contains(containers, got[0]["name"].(string)) {
			t.Errorf("%v: the patch adds a container: %v", containers, got)
		}
	}
}

// TestWorkloadContainers: the container names of the workload as the
// version renders it, in order, at the pod template of its kind; why Pacto
// reads none when it cannot.
func TestWorkloadContainers(t *testing.T) {
	cron := "apiVersion: batch/v1\nkind: CronJob\nmetadata: {name: nightly}\n" +
		"spec: {jobTemplate: {spec: {template: {spec: {containers: [{name: run, image: r}]}}}}}\n"
	ins := inspectFlux(t, map[string]string{"deploy.yaml": twoContainers, "cron.yaml": cron})
	for w, want := range map[WorkloadRef][]string{
		{Kind: "Deployment", Name: "payments"}: {"app", "proxy"},
		{Kind: "CronJob", Name: "nightly"}:     {"run"},
	} {
		if got, r := WorkloadContainers(ins, w); r != nil || !slices.Equal(got, want) {
			t.Errorf("%v: got %v %v", w, got, r)
		}
	}
	twice := inspectFlux(t, map[string]string{"a.yaml": twoContainers, "b.yaml": twoContainers})
	unreadable := ManifestInspection{Namespace: "prod", Unread: []string{"the registry did not answer"}}
	noName := inspectFlux(t, map[string]string{"deploy.yaml": strings.Replace(twoContainers, "name: app, ", "", 1)})
	notAMap := inspectFlux(t, map[string]string{"deploy.yaml": strings.Replace(twoContainers, "{name: app, image: a}", "x", 1)})
	payments := WorkloadRef{Kind: "Deployment", Name: "payments"}
	for _, tc := range []struct {
		ins ManifestInspection
		w   WorkloadRef
		why string
	}{
		{ins, WorkloadRef{Kind: "Deployment", Name: "other"}, "the version does not apply it in prod"},
		{ins, WorkloadRef{Kind: "Rollout", Name: "payments"}, "Pacto does not know where a Rollout holds its pod template"},
		{twice, payments, "the version templates it, transforms it in a kustomization or writes it twice"},
		{unreadable, payments, "Pacto cannot read all the version applies"},
		{noName, payments, "a container has no name"},
		{notAMap, payments, "a container has no name"},
	} {
		got, r := WorkloadContainers(tc.ins, tc.w)
		if got != nil || r == nil || r.Code != refusal.ConnectionContainersUnread || !strings.HasSuffix(r.Message, ": "+tc.why) ||
			!strings.Contains(r.Message, "containers of "+tc.w.Kind+" "+tc.w.Name) {
			t.Errorf("%v: got %v %+v", tc.w, got, r)
		}
	}
}

// TestConnectionPatchOfNeverDropsOnAFailedRead: a revision that gives no
// Secret gives no patch and reads no inspection; one Pacto cannot read is
// ConnectionContainersUnread naming the revision and why, never no patch.
func TestConnectionPatchOfNeverDropsOnAFailedRead(t *testing.T) {
	svc, w := ServiceRef{Name: "invoices"}, WorkloadRef{Kind: "Deployment", Name: "invoices"}
	inspect := func() ManifestInspection { t.Fatal("no Secret reads no inspection"); return ManifestInspection{} }
	if p, r := ConnectionPatchOf(svc, w, consumer(c2, ""), "staging", inspect); p != nil || r != nil {
		t.Errorf("no Secret: %v %v", p, r)
	}
	p, r := ConnectionPatchOf(svc, w, Revision{Digest: c1Digest, Err: "the registry did not answer"}, "staging", inspect)
	if p != nil || r == nil || r.Code != refusal.ConnectionContainersUnread ||
		!strings.HasPrefix(r.Message, "Pacto cannot tell the connection Secrets sha256:") ||
		!strings.HasSuffix(r.Message, " gives Deployment invoices: the revision sha256:"+c1Digest[7:19]+" could not be read: the registry did not answer") {
		t.Errorf("unreadable: %v %+v", p, r)
	}
	ins := inspectFlux(t, map[string]string{"deploy.yaml": strings.ReplaceAll(twoContainers, "payments", "invoices")})
	if p, r := ConnectionPatchOf(svc, w, consumer(c2, "", offeringRef(c3, pgSchema, false)), "staging", func() ManifestInspection { return ins }); r == nil ||
		r.Code != refusal.ConnectionContainerAmbiguous || p != nil {
		t.Errorf("Secrets and containers read: %v %+v", p, r)
	}
}

// twoContainers is payments' Deployment with two containers, neither named
// like the service.
const twoContainers = "apiVersion: apps/v1\nkind: Deployment\nmetadata: {name: payments}\n" +
	"spec: {template: {spec: {containers: [{name: app, image: a}, {name: proxy, image: p}]}}}\n"

// TestIntentCarriesAllowlist: the intent of an offering naming its
// producers carries its allowlist as group/kind, and the workload's
// ServiceAccount only for an identity output; an offering with no
// producers file carries neither.
func TestIntentCarriesAllowlist(t *testing.T) {
	svc := ServiceRef{Name: "invoices"}
	for _, tc := range []struct {
		file, sa string
		creates  []string
	}{
		{"producers: {staging: " + pgProducer + "}\ncreates: [{group: rds.aws.upbound.io, version: v1beta1, kind: Instance}, {version: v1, kind: ConfigMap}]\n", "", []string{"rds.aws.upbound.io/Instance", "ConfigMap"}},
		{"producers: {staging: " + pgProducer + "}\noutputs: {identity: {serviceAccountField: sa}}\n", "invoices-sa", nil},
	} {
		to := consumer(c2, "", withProducers(offeringRef(c3, pgSchema, false), tc.file))
		p, err := ProvisionIntentOf("cid", svc, placed(t, to), to, "invoices-sa")
		if err != nil || !slices.Equal(p.Changes[0].Creates, tc.creates) || p.Changes[0].ServiceAccount != tc.sa {
			t.Errorf("%q: got %+v %v", tc.file, p.Changes, err)
		}
	}
	to := invoicesRevision()
	p, _ := ProvisionIntentOf("cid", svc, provisioned(t, to, Succeeded), to, "invoices-sa")
	if p.Changes[0].Creates != nil || p.Changes[0].ServiceAccount != "" ||
		p.Changes[0].ConnectionSecret != ResourceName("", "invoices", p.Changes[0].Configuration, p.Environment) {
		t.Fatalf("no producers file: got %+v", p.Changes[0])
	}
}

// TestIdentityOutputBindsServiceAccount: an identity output hands the
// adapter the workload's ServiceAccount, and no connection Secret is wired.
func TestIdentityOutputBindsServiceAccount(t *testing.T) {
	to := consumer(c2, "", withProducers(offeringRef(c3, pgSchema, false), "producers: {staging: "+pgProducer+"}\noutputs: {identity: {serviceAccountField: spec.sa}}\n"))
	p, err := ProvisionIntentOf("cid", ServiceRef{Name: "invoices"}, placed(t, to), to, "invoices")
	if err != nil || p.Changes[0].ServiceAccount != "invoices" || p.Changes[0].ConnectionSecret != "" {
		t.Fatalf("got %+v %v", p, err)
	}
	if got, unread := ConnectionSecrets(ServiceRef{Name: "invoices"}, to, "staging"); got != nil || unread != "" {
		t.Fatalf("got %+v %v", p, err)
	}
}
