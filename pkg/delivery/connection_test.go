package delivery

import (
	"encoding/json"
	"reflect"
	"slices"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/trianalab/pacto/v5/pkg/refusal"

	"github.com/trianalab/pacto/v5/pkg/validation"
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

// pgOutputs is the producers file of an offering that declares its keys and
// the Secret they land in, as the postgresql starter does.
const pgOutputs = "outputs: {keys: [uri, password], secret: '{name}-app'}\n"

// conns are connections of configurations named like secrets, each giving
// its Secret's key password.
func conns(secrets ...string) []Connection {
	out := make([]Connection, len(secrets))
	for i, s := range secrets {
		out[i] = Connection{Secret: s, Keys: []ConnectionKey{{Name: "password", Key: "password", Env: EnvName(s, "password")}}}
	}
	return out
}

// podSpec is the pod spec, as ConnectionPatch encodes it, of container
// reading conns(secrets...).
func podSpec(container string, secrets ...string) string {
	env, volumes := make([]string, len(secrets)), make([]string, len(secrets))
	for i, s := range secrets {
		env[i] = `{"name":"` + EnvName(s, "password") + `","valueFrom":{"secretKeyRef":{"key":"password","name":"` + s + `"}}}`
		volumes[i] = `{"name":"` + s + `","secret":{"items":[{"key":"password","path":"password"}],"secretName":"` + s + `"}}`
	}
	return `{"containers":[{"env":[` + strings.Join(env, ",") + `],"name":"` + container + `"}],"volumes":[` + strings.Join(volumes, ",") + `]}`
}

// TestEnvName: the configuration, then the key, in upper snake case.
func TestEnvName(t *testing.T) {
	for _, tc := range [][3]string{
		{"database", "uri", "DATABASE_URI"},
		{"backups", "AWS_ENDPOINT_URL", "BACKUPS_AWS_ENDPOINT_URL"},
		{"jobs", "NATS_URL", "JOBS_NATS_URL"},
		{"edge-tls", "tls.crt", "EDGE_TLS_TLS_CRT"},
		{"login", "client-secret", "LOGIN_CLIENT_SECRET"},
		{"db", "cloudnativepg..arn", "DB_CLOUDNATIVEPG_ARN"},
	} {
		if got := EnvName(tc[0], tc[1]); got != tc[2] {
			t.Errorf("EnvName(%q, %q) = %q, want %q", tc[0], tc[1], got, tc[2])
		}
	}
}

// TestConnectionSecretInServiceNamespace: a claim gives its workload a
// connection only when its offering's outputs declare keys and the Secret
// they land in, named as they declare it beside the resource the plan
// creates; an offering that declares no outputs, an identity output or a
// control-plane offering gives none.
func TestConnectionSecretInServiceNamespace(t *testing.T) {
	svc := ServiceRef{Name: "invoices"}
	resource := ResourceName("", "invoices", "database", "staging")
	rev := consumer(c2, "", withProducers(offeringRef(c3, pgSchema, false), pgOutputs))
	want := []Connection{{Secret: resource + "-app", Keys: []ConnectionKey{
		{Name: "uri", Key: "uri", Env: "DATABASE_URI"}, {Name: "password", Key: "password", Env: "DATABASE_PASSWORD"}}}}
	if got, unread := Connections(svc, rev, "staging"); !reflect.DeepEqual(got, want) || unread != "" {
		t.Fatalf("got %v %q, want %v", got, unread, want)
	}
	c := planProvision(Revision{}, rev, nil).Changes[0]
	// A producers file that declares only outputs names no producer: a
	// catalog package the platform installs makes the offering.
	if c.Namespace != "team-billing" || c.Name != resource || !reflect.DeepEqual(c.Connection, &want[0]) || c.RendersOn != "" {
		t.Fatalf("the resource %s/%s does not give its Secret: %+v", c.Namespace, c.Name, c.Connection)
	}
	for _, file := range []string{
		"",
		"producers: {staging: " + pgProducer + "}\n",
		"producers: {staging: " + pgProducer + "}\noutputs: {keys: [host]}\n",
		"producers: {staging: " + pgProducer + "}\noutputs: {identity: {serviceAccountField: sa}}\n",
		"producers: {staging: " + pgProducer + "}\nrendersOn: control-plane\noutputs: {keys: [host], secret: '{name}', secretStore: oci://reg.example/offerings/vault@" + c1 + "}\n",
	} {
		r := offeringRef(c3, pgSchema, false)
		if file != "" {
			r = withProducers(r, file)
		}
		if got, unread := Connections(svc, consumer(c2, "", r), "staging"); got != nil || unread != "" {
			t.Errorf("%q: got %v %q", file, got, unread)
		}
	}
}

// TestConnectionsOfTwoClaims: two claims give two connections, sorted by
// Secret; the key password both give lands in two variables, each prefixed
// by its configuration. An unreadable revision gives none and says why.
func TestConnectionsOfTwoClaims(t *testing.T) {
	svc := ServiceRef{Name: "invoices"}
	two := withProducers(offeringRef(c3, pgSchema, false), "outputs: {keys: [password], secret: 'a-{name}'}\n")
	two.Name = "cache"
	both := consumer(c2, "", withProducers(offeringRef(c3, pgSchema, false), pgOutputs), two)
	if got, _ := Connections(svc, both, "staging"); len(got) != 2 || got[0].Secret != "a-"+ResourceName("", "invoices", "cache", "staging") ||
		got[0].Keys[0].Env != "CACHE_PASSWORD" || got[1].Keys[1].Env != "DATABASE_PASSWORD" {
		t.Fatalf("two claims: %+v", got)
	}
	if got, unread := Connections(svc, Revision{Digest: c1Digest, Err: "unreadable"}, "staging"); got != nil ||
		!strings.Contains(unread, "could not be read: unreadable") {
		t.Fatalf("unreadable: got %v %q", got, unread)
	}
}

// TestConnectionKeyMapRenamesKeys: an offering whose keyMap renames keys is
// read key by key: each key outputs.keys names, from the Secret key keyMap
// maps it from (itself otherwise), one env entry each in the patch.
func TestConnectionKeyMapRenamesKeys(t *testing.T) {
	svc := ServiceRef{Name: "invoices"}
	r := withProducers(offeringRef(c3, pgSchema, false), "outputs: {keys: [uri, password], secret: '{name}-app', keyMap: {uri: connection-string}}\n")
	got, _ := Connections(svc, consumer(c2, "", r), "staging")
	secret := ResourceName("", "invoices", "database", "staging") + "-app"
	want := []Connection{{Secret: secret, Keys: []ConnectionKey{{Name: "uri", Key: "connection-string", Env: "DATABASE_URI"},
		{Name: "password", Key: "password", Env: "DATABASE_PASSWORD"}}}}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("got %+v", got)
	}
	p, ref := ConnectionPatch(svc, WorkloadRef{Kind: "Deployment", Name: "invoices"}, []string{"app"}, append(got, conns("other")...))
	patch := `{"apiVersion":"apps/v1","kind":"Deployment","metadata":{"name":"invoices"},"spec":{"template":{"spec":{"containers":[{` +
		`"env":[{"name":"DATABASE_URI","valueFrom":{"secretKeyRef":{"key":"connection-string","name":"` + secret + `"}}},` +
		`{"name":"DATABASE_PASSWORD","valueFrom":{"secretKeyRef":{"key":"password","name":"` + secret + `"}}},` +
		`{"name":"OTHER_PASSWORD","valueFrom":{"secretKeyRef":{"key":"password","name":"other"}}}],"name":"app"}],` +
		`"volumes":[{"name":"` + secret + `","secret":{"items":[{"key":"connection-string","path":"uri"},{"key":"password","path":"password"}],"secretName":"` + secret + `"}},` +
		`{"name":"other","secret":{"items":[{"key":"password","path":"password"}],"secretName":"other"}}]}}}}`
	if ref != nil || p["patch"] != patch {
		t.Fatalf("got %v %v", p, ref)
	}
}

// TestConnectionEnvNamesKeys: a configuration's env names the variable the
// workload reads each key as, so a Secret read whole is read key by key
// instead: a mapped key under its env name, every other under its own, each
// from the Secret key keyMap maps it from; the plan's connection says the
// same, and the patch gives one env entry each.
func TestConnectionEnvNamesKeys(t *testing.T) {
	svc := ServiceRef{Name: "invoices"}
	rev := consumer(c2, "", withProducers(offeringRef(c3, pgSchema, false), "outputs: {keys: [uri, password], secret: '{name}-app', keyMap: {password: pass}}\n"))
	rev.Bundle.Contract.Configurations[0].Env = map[string]string{"uri": "DB_URL"}
	secret := ResourceName("", "invoices", "database", "staging") + "-app"
	want := []Connection{{Secret: secret, Keys: []ConnectionKey{{Name: "uri", Key: "uri", Env: "DB_URL"}, {Name: "password", Key: "pass", Env: "DATABASE_PASSWORD"}}}}
	if got, unread := Connections(svc, rev, "staging"); !reflect.DeepEqual(got, want) || unread != "" {
		t.Fatalf("got %+v %q", got, unread)
	}
	if c := planProvision(Revision{}, rev, nil).Changes[0]; !reflect.DeepEqual(c.Connection, &want[0]) {
		t.Fatalf("plan: %+v", c.Connection)
	}
	p, _ := ConnectionPatch(svc, WorkloadRef{Kind: "Deployment", Name: "invoices"}, []string{"app"}, want)
	if s, _ := p["patch"].(string); !strings.Contains(s, `{"name":"DB_URL","valueFrom":{"secretKeyRef":{"key":"uri","name":"`+secret+`"}}}`) {
		t.Fatalf("patch: %s", s)
	}
}

// TestUndeclaredOutputsNoted: a configuration whose offering declares
// nothing it gives the workload wires no connection, and the provision plan
// says so with ConnectionOutputsUndeclared and how to declare outputs.
func TestUndeclaredOutputsNoted(t *testing.T) {
	p := planProvision(Revision{}, consumer(c2, "", offeringRef(c3, pgSchema, false)), nil)
	if len(p.Notes) != 1 || p.Changes[0].Connection != nil {
		t.Fatalf("got %+v", p)
	}
	n := p.Notes[0]
	if n.Code != string(refusal.ConnectionOutputsUndeclared) || n.Configuration != "database" || !strings.Contains(n.Next, "outputs.secret") ||
		n.Message != "configuration database names offering postgresql, which gives the workload no keys, so Pacto wires no connection for it: it ships no producers.yaml" {
		t.Fatalf("got %+v", n)
	}
	if p := planProvision(Revision{}, consumer(c2, "", withProducers(offeringRef(c3, pgSchema, false), pgOutputs)), nil); len(p.Notes) != 0 {
		t.Fatalf("declared outputs note nothing: %+v", p.Notes)
	}
}

// TestConnectionPatchExact: the patch is one exact strategic-merge entry
// adding each Secret to a container the workload has: the only one whatever
// its name, else the one named like the service. The same input gives the
// same bytes; no Secret, or containers Pacto could not read, give nothing.
func TestConnectionPatchExact(t *testing.T) {
	svc, w := ServiceRef{Name: "invoices"}, WorkloadRef{Kind: "Deployment", Name: "invoices"}
	p, r := ConnectionPatch(svc, w, []string{"app"}, conns("a", "b"))
	want := `{"apiVersion":"apps/v1","kind":"Deployment","metadata":{"name":"invoices"},"spec":{"template":{"spec":` + podSpec("app", "a", "b") + `}}}`
	if r != nil || p["patch"] != want || p["target"].(map[string]any)["kind"] != "Deployment" || p["target"].(map[string]any)["name"] != "invoices" {
		t.Fatalf("one container: got %v %v", p, r)
	}
	p, r = ConnectionPatch(svc, w, []string{"proxy", "invoices", "log"}, conns("a"))
	want = `{"apiVersion":"apps/v1","kind":"Deployment","metadata":{"name":"invoices"},"spec":{"template":{"spec":` + podSpec("invoices", "a") + `}}}`
	if r != nil || p["patch"] != want {
		t.Fatalf("one of several matches: got %v %v", p, r)
	}
	if p, r := ConnectionPatch(svc, w, []string{"app"}, nil); p != nil || r != nil {
		t.Errorf("no Secret: got %v %v", p, r)
	}
	// A Job and a CronJob are patched at their own pod template.
	p, r = ConnectionPatch(svc, WorkloadRef{Kind: "Job", Name: "migrate"}, []string{"run"}, conns("a"))
	want = `{"apiVersion":"batch/v1","kind":"Job","metadata":{"name":"migrate"},"spec":{"template":{"spec":` + podSpec("run", "a") + `}}}`
	if r != nil || p["patch"] != want || p["target"].(map[string]any)["kind"] != "Job" {
		t.Fatalf("Job: got %v %v", p, r)
	}
	p, r = ConnectionPatch(svc, WorkloadRef{Kind: "CronJob", Name: "nightly"}, []string{"run"}, conns("a"))
	want = `{"apiVersion":"batch/v1","kind":"CronJob","metadata":{"name":"nightly"},"spec":{"jobTemplate":{"spec":{"template":{"spec":` +
		podSpec("run", "a") + `}}}}}`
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
		p, r := ConnectionPatch(svc, w, nil, conns("a"))
		if p != nil || r == nil || r.Code != refusal.ConnectionContainersUnread || r.CLI == "" ||
			r.Message != "Pacto cannot read the containers of "+w.Kind+" invoices, so it cannot tell which one takes the connection Secrets: "+why+"." {
			t.Errorf("%v: got %v %+v", w, p, r)
		}
	}
}

// TestConnectionPatchRefusesAmbiguousContainer: several containers and none
// named like the service is ConnectionContainerAmbiguous, naming the
// containers and what to rename, and no patch.
func TestConnectionPatchRefusesAmbiguousContainer(t *testing.T) {
	p, r := ConnectionPatch(ServiceRef{Name: "invoices"}, WorkloadRef{Kind: "Deployment", Name: "invoices"}, []string{"app", "proxy"}, conns("a"))
	if p != nil || r == nil || r.Code != refusal.ConnectionContainerAmbiguous || r.CLI == "" ||
		r.Message != "The Deployment invoices has containers app, proxy and none is named invoices, so Pacto cannot tell which one "+
			"takes the connection Secrets a: rename that container to invoices." {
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
		p, _ := ConnectionPatch(svc, w, containers, conns("s"))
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
		if got != nil || r == nil || r.Code != refusal.ConnectionContainersUnread || !strings.HasSuffix(r.Message, ": "+tc.why+".") ||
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
		!strings.HasSuffix(r.Message, " gives Deployment invoices: the revision sha256:"+c1Digest[7:19]+"… could not be read: the registry did not answer.") {
		t.Errorf("unreadable: %v %+v", p, r)
	}
	ins := inspectFlux(t, map[string]string{"deploy.yaml": strings.ReplaceAll(twoContainers, "payments", "invoices")})
	if p, r := ConnectionPatchOf(svc, w, consumer(c2, "", withProducers(offeringRef(c3, pgSchema, false), pgOutputs)), "staging", func() ManifestInspection { return ins }); r == nil ||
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
// ServiceAccount only for an identity output, and the connection Secret only
// one its outputs declare; an offering with no producers file carries none.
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
	if p.Changes[0].Creates != nil || p.Changes[0].ServiceAccount != "" || p.Changes[0].ConnectionSecret != "" {
		t.Fatalf("no producers file: got %+v", p.Changes[0])
	}
	// Declared outputs hand the adapter the Secret they name.
	to = consumer(c2, "", withProducers(offeringRef(c3, pgSchema, false), pgOutputs))
	p, err := ProvisionIntentOf("cid", svc, placed(t, to), to, "invoices-sa")
	if err != nil || p.Changes[0].ConnectionSecret != ResourceName("", "invoices", "database", "staging")+"-app" {
		t.Fatalf("declared outputs: got %+v %v", p.Changes, err)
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
	if got, unread := Connections(ServiceRef{Name: "invoices"}, to, "staging"); got != nil || unread != "" {
		t.Fatalf("got %+v %v", p, err)
	}
}

// TestBrownfieldAdapterKeyMap: an adapter whose platform Secret says
// username for the interface's user maps it in the environment it is
// bound in, reading the Secret its outputs declare; an adapter with no
// keyMap reads each of its keys as itself, and one that declares no Secret gives no
// connection (ConnectionOutputsUndeclared).
func TestBrownfieldAdapterKeyMap(t *testing.T) {
	cnpg := cnpgFixture(t)
	cnpg.Files["producers.yaml"] = []byte(strings.Replace(string(cnpg.Files["producers.yaml"]),
		"outputs: {keys: [host, port, user, password, cloudnativepg.arn]}", "outputs: {keys: [host, port, password, cloudnativepg.arn], secret: '{name}-app', keyMap: {user: username}}", 1))
	cnpg = bundleOf(t, cnpg.Files)
	to := consumer(c2, "", cnpgByDefault(t, c3, cnpg))
	svc := ServiceRef{Name: "invoices"}
	got, unread := Connections(svc, to, "staging")
	want := []ConnectionKey{{"host", "host", "DATABASE_HOST"}, {"port", "port", "DATABASE_PORT"}, {"password", "password", "DATABASE_PASSWORD"},
		{"cloudnativepg.arn", "cloudnativepg.arn", "DATABASE_CLOUDNATIVEPG_ARN"}, {"user", "username", "DATABASE_USER"}}
	if unread != "" || len(got) != 1 || got[0].Secret != ResourceName("", "invoices", "database", "staging")+"-app" || !slices.Equal(got[0].Keys, want) {
		t.Fatalf("staging: %+v %q", got, unread)
	}
	whole := cnpgFixture(t)
	whole.Files["producers.yaml"] = []byte(strings.Replace(string(whole.Files["producers.yaml"]),
		"outputs: {keys: [host, port, user, password, cloudnativepg.arn]}", "outputs: {keys: [host, port, user, password, cloudnativepg.arn], secret: '{name}-app'}", 1))
	if got, _ := Connections(svc, consumer(c2, "", cnpgByDefault(t, c3, bundleOf(t, whole.Files))), "staging"); len(got) != 1 || len(got[0].Keys) != 5 || got[0].Keys[2] != (ConnectionKey{"user", "user", "DATABASE_USER"}) {
		t.Fatalf("no keyMap: %+v", got)
	}
	if got, _ := Connections(svc, consumer(c2, "", cnpgByDefault(t, c3, cnpgFixture(t))), "staging"); got != nil {
		t.Fatalf("no secret: %+v", got)
	}
}

// TestConnectionVolumeNameIsALabel: a renamed connection's volume is named
// like its Secret, shortened with a hash past 63 characters.
func TestConnectionVolumeNameIsALabel(t *testing.T) {
	long := strings.Repeat("a", 60) + "-app"
	if got := volumeName(long); len(got) != 63 || !strings.HasPrefix(got, strings.Repeat("a", 54)+"-") || volumeName("db-app") != "db-app" {
		t.Fatalf("got %q", got)
	}
}
