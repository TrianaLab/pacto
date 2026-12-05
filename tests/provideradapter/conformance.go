// Package provideradapter checks that a provider adapter is replaceable: any
// adapter that reads the signed provision intents of its cluster from the
// registry and reports, signed with its own key, to the Evidence Server can
// run Run. It is importable (no build tag) so the operator module runs it
// against the Crossplane adapter through go.work, while the root module runs
// it against a fixture adapter that knows nothing about Crossplane.
package provideradapter

import (
	"bytes"
	"context"
	"crypto/ed25519"
	"crypto/rand"
	"crypto/x509"
	"encoding/base64"
	"encoding/json"
	"encoding/pem"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"testing/fstest"
	"time"

	"github.com/google/go-containerregistry/pkg/authn"
	"oras.land/oras-go/v2/registry/remote"

	"github.com/trianalab/pacto/v4/internal/app"
	"github.com/trianalab/pacto/v4/internal/testutil"
	"github.com/trianalab/pacto/v4/pkg/contract"
	"github.com/trianalab/pacto/v4/pkg/delivery"
	"github.com/trianalab/pacto/v4/pkg/deliveryrecord"
	"github.com/trianalab/pacto/v4/pkg/evidenceingest"
	"github.com/trianalab/pacto/v4/pkg/fleet"
	"github.com/trianalab/pacto/v4/pkg/oci"
	"github.com/trianalab/pacto/v4/pkg/ocireferrer"
	"github.com/trianalab/pacto/v4/pkg/ocireferrer/capabilities"
	"github.com/trianalab/pacto/v4/pkg/signing"
)

// The use every intent of Run is about: invoices' database in staging,
// served by the postgresql offering, whose XRD slug is postgresqlinstance.
const (
	Cluster       = "conformance-cluster"
	Environment   = "staging"
	Configuration = "database"
	Namespace     = "team-billing"
	Offering      = "postgresqlinstance"
	Consumer      = "invoices"
	Provider      = "postgresql"
)

// Adapter is the adapter under test. Handle applies every intent pushed to
// the cluster's stream since its last call and posts its reports before it
// returns.
type Adapter interface {
	Handle(ctx context.Context) error
}

// Env is what Run gives an adapter: the seams every adapter shares.
type Env struct {
	// Records is the records repository holding the cluster's intent stream.
	Records *remote.Repository
	Cluster string
	// RecorderTrust is the recorder's published identity, the
	// provision-signer.yaml the operator mounts: the only key an intent may
	// verify with.
	RecorderTrust []byte
	// Pull reads an offering bundle by its digest reference.
	Pull func(ctx context.Context, ref string) (*contract.Bundle, error)
	// EvidenceURL is the Evidence Server; Key signs the reports as KeyID.
	EvidenceURL string
	Key         ed25519.PrivateKey
	KeyID       string
}

// NewAdapter builds the adapter under test over env.
type NewAdapter func(t *testing.T, env Env) Adapter

// Run checks the adapter newAdapter builds, signing its reports as producer,
// against one registry and one Evidence Server whose trust is scoped like the
// operator's managed entry: a create intent ends with a verified, current
// Ready report about the consumer revision, its environment and the provider,
// which Resources read Ready; an unverified intent produces nothing; a delete
// intent ends with a report, Deleting or Insufficient; and a key the server
// does not trust for ResourceProvisioned gets no report accepted.
func Run(t *testing.T, producer string, newAdapter NewAdapter) {
	t.Run("create, unverified, delete", func(t *testing.T) { lifecycle(t, producer, newAdapter) })
	t.Run("key without ResourceProvisioned", func(t *testing.T) {
		w := NewWorld(t, producer, false)
		a := newAdapter(t, w.Env)
		w.Push(t, w.recorder, w.Intent(1, delivery.ProvisionCreate))
		_ = a.Handle(t.Context()) // an adapter may say the server refused it
		if got := w.Reports(t); len(got) != 0 {
			t.Fatalf("a key not trusted for ResourceProvisioned got %+v accepted", got)
		}
	})
}

// lifecycle pushes a create, an intent signed by a key nobody trusts and a
// delete, handling each.
func lifecycle(t *testing.T, producer string, newAdapter NewAdapter) {
	w := NewWorld(t, producer, true)
	a := newAdapter(t, w.Env)

	w.Push(t, w.recorder, w.Intent(1, delivery.ProvisionCreate))
	handle(t, a)
	ready := w.readyReport(t, producer)

	_, rogue, _ := ed25519.GenerateKey(rand.Reader)
	w.Push(t, rogue, w.Intent(2, delivery.ProvisionDelete))
	handle(t, a)
	if got := w.Report(t); !got.AcceptedAt.Equal(ready.AcceptedAt) || got.Phase != "Ready" {
		t.Fatalf("an unverified intent produced %+v, want nothing new", got)
	}

	w.Push(t, w.recorder, w.Intent(3, delivery.ProvisionDelete))
	handle(t, a)
	if got := w.Report(t); got.AcceptedAt.Equal(ready.AcceptedAt) || (got.Phase != "Deleting" && got.Outcome != "Insufficient") {
		t.Fatalf("after a delete intent the report = %+v, want a new Deleting or Insufficient one", got)
	}
}

// readyReport is the report after a create: Observed Ready about the
// consumer revision, in its environment, from the provider, signed by
// producer, which Resources read as a verified, current Ready.
func (w *World) readyReport(t *testing.T, producer string) evidenceingest.ProvisioningDTO {
	t.Helper()
	r := w.Report(t)
	if r.Phase != "Ready" || r.Outcome != "Observed" || r.Environment != Environment ||
		r.Provider != Provider || r.Digest != w.ConsumerDigest || r.Producer != producer {
		t.Fatalf("after a create intent the report = %+v, want Observed Ready in %s from %s about %s by %s",
			r, Environment, Provider, w.ConsumerDigest, producer)
	}
	if st := w.Status(t); st.Phase != "Ready" || !st.Verified || st.Stale || st.Revision == nil {
		t.Fatalf("Resources for %s read %+v, want a verified current Ready", Consumer, st)
	}
	return r
}

func handle(t *testing.T, a Adapter) {
	t.Helper()
	if err := a.Handle(t.Context()); err != nil {
		t.Fatalf("Handle: %v", err)
	}
}

// World is one registry holding the offering, the consumer and the records
// repository, and one Evidence Server over it.
type World struct {
	Env
	// ConsumerRef and OfferingRef are the two revisions, host/path@digest.
	ConsumerRef, OfferingRef string
	ConsumerDigest           string
	Host                     string
	store                    oci.BundleStore
	recorder                 ed25519.PrivateKey
}

// NewWorld starts the registry and the Evidence Server. With provisioning
// false the adapter's key is trusted for runtime kinds only.
func NewWorld(t *testing.T, producer string, provisioning bool) *World {
	t.Helper()
	srv := httptest.NewServer(testutil.NewReferrersRegistry(testutil.ReferrersOptions{}))
	t.Cleanup(srv.Close)
	w := &World{Host: strings.TrimPrefix(srv.URL, "http://")}
	t.Setenv("PACTO_INSECURE_REGISTRIES", w.Host)
	t.Setenv("DOCKER_CONFIG", t.TempDir())
	client := oci.NewClient(authn.NewMultiKeychain(), oci.WithInsecureRegistries(w.Host))
	w.store = client
	ctx := t.Context()

	offering := w.Host + "/acme/" + Provider // one domain with the consumer, so the reference resolves
	d, err := client.Push(ctx, offering+":1.0.0", bundle(t, offeringYAML, map[string]string{"configuration/schema.json": offeringSchema}))
	must(t, err)
	w.OfferingRef = offering + "@" + d
	consumer := w.Host + "/acme/" + Consumer
	w.ConsumerDigest, err = client.Push(ctx, consumer+":1.0.0", bundle(t, strings.ReplaceAll(consumerYAML, "OFFERING", w.OfferingRef),
		map[string]string{"environments/staging.yaml": "database: {}\n"}))
	must(t, err)
	w.ConsumerRef = consumer + "@" + w.ConsumerDigest

	w.Records, err = ocireferrer.Open(w.Host+"/acme/records", ocireferrer.Options{})
	must(t, err)
	must(t, ocireferrer.Push(ctx, w.Records, deliveryrecord.Anchor(delivery.ProvisionIntentStream(Cluster))))
	_, w.recorder, _ = ed25519.GenerateKey(rand.Reader)
	der, _ := x509.MarshalPKIXPublicKey(w.recorder.Public())
	w.RecorderTrust, _ = json.Marshal(delivery.TrustConfig{Keys: []delivery.TrustedKey{{
		PublicKey: string(pem.EncodeToMemory(&pem.Block{Type: "PUBLIC KEY", Bytes: der}))}}})

	_, w.Key, _ = ed25519.GenerateKey(rand.Reader)
	w.KeyID, w.Cluster, w.Pull = producer+"-key", Cluster, client.Pull
	w.EvidenceURL = serve(t, client, w.trust(t, producer, provisioning), producer, "oci://"+w.ConsumerRef)
	return w
}

// trust writes the Evidence Server's trust: the adapter key, scoped like the
// operator's managed entry (Decision 14) or, without provisioning, trusted
// for runtime kinds only.
func (w *World) trust(t *testing.T, producer string, provisioning bool) string {
	t.Helper()
	dir := t.TempDir()
	must(t, os.WriteFile(filepath.Join(dir, "adapter.pub"), []byte(base64.StdEncoding.EncodeToString(w.Key.Public().(ed25519.PublicKey))), 0o600))
	scope := ""
	if provisioning {
		scope = "    allowedObservationKinds: [ResourceProvisioned]\n    allowedProviderRepos: [" + w.Host + "/acme]\n"
	}
	path := filepath.Join(dir, "trust.yaml")
	must(t, os.WriteFile(path, []byte("apiVersion: pacto.dev/evidence-trust/v1\nkeys:\n  - keyId: "+w.KeyID+"\n    producerId: "+producer+
		"\n    publicKeyFile: adapter.pub\n    allowedContractRepos: ["+w.Host+"/acme]\n"+scope), 0o600))
	return path
}

// Intent is the intent at seq with one action on invoices' database in
// staging; Record is its record id.
func (w *World) Intent(seq int64, action string) delivery.ProvisionIntent {
	repo, digest, _ := strings.Cut(w.OfferingRef, "@")
	c := delivery.ProvisionChange{Action: action, Namespace: Namespace, Name: delivery.ResourceName("", Consumer, Configuration, Environment),
		Configuration: Configuration, Offering: Offering, OfferingRepository: repo, OfferingDigest: digest, Class: "small",
		Stateful: true, DeletionPolicy: delivery.DeletionOrphan}
	var values map[string]any
	if action != delivery.ProvisionDelete {
		values = map[string]any{"class": "small", "storageGB": 20}
	}
	return delivery.ProvisionIntent{Cluster: Cluster, Seq: seq, Stage: Consumer + "-" + Environment, Namespace: Namespace,
		Environment: Environment, Service: delivery.ServiceRef{Name: Consumer}, Revision: w.ConsumerRef,
		PlanDigest: delivery.ProvisionPlanDigest([]delivery.ProvisionChange{c}),
		Changes:    []delivery.ProvisionIntentChange{{ProvisionChange: c, Values: values}}, Record: "rec-" + string(rune('0'+seq))}
}

// Push signs p with key and pushes it on the cluster's intent stream.
func (w *World) Push(t *testing.T, key ed25519.PrivateKey, p delivery.ProvisionIntent) {
	t.Helper()
	kp, err := signing.FromPrivateKey(key)
	must(t, err)
	b, _, err := delivery.SignProvisionIntent(t.Context(), signing.Keyed(kp, ""), delivery.NewProvisionIntentStatement(p))
	must(t, err)
	_, err = deliveryrecord.PushProvisionIntent(t.Context(), w.Records, capabilities.ReferrersNative, b)
	must(t, err)
}

// Reports are the provisioning reports the Evidence Server lists.
func (w *World) Reports(t *testing.T) []evidenceingest.ProvisioningDTO {
	t.Helper()
	resp, err := http.Get(w.EvidenceURL + "/api/evidence/v1/targets")
	must(t, err)
	defer func() { _ = resp.Body.Close() }()
	var body evidenceingest.TargetsResponse
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("/targets answered %d", resp.StatusCode)
	}
	must(t, json.NewDecoder(resp.Body).Decode(&body))
	return body.Provisioning
}

// Report is the one provisioning report the Evidence Server lists.
func (w *World) Report(t *testing.T) evidenceingest.ProvisioningDTO {
	t.Helper()
	got := w.Reports(t)
	if len(got) != 1 {
		t.Fatalf("the Evidence Server lists %d provisioning reports, want 1: %+v", len(got), got)
	}
	return got[0]
}

// Snapshot is the fleet built from the two revisions and what the Evidence
// Server accepted, as `pacto fleet` builds it.
func (w *World) Snapshot(t *testing.T) *fleet.FleetSnapshot {
	t.Helper()
	snap, err := app.NewService(w.store, nil).Fleet(t.Context(), app.FleetOptions{
		OCIRefs: []string{w.ConsumerRef, w.OfferingRef}, EvidenceURLs: []string{w.EvidenceURL}})
	must(t, err)
	return snap
}

// Status is Resources' status of invoices' database in staging.
func (w *World) Status(t *testing.T) fleet.ProvisioningStatus {
	t.Helper()
	d, err := fleet.NewQuery(w.Snapshot(t)).EntityDetail(fleet.KindService, Consumer)
	must(t, err)
	for _, u := range d.Service.ConsumedOfferings.Items {
		i := slices.IndexFunc(u.Provisioning, func(s fleet.ProvisioningStatus) bool { return s.Environment == Environment })
		if i >= 0 {
			return u.Provisioning[i]
		}
	}
	t.Fatalf("Resources of %s hold no status in %s: %+v", Consumer, Environment, d.Service.ConsumedOfferings)
	return fleet.ProvisioningStatus{}
}

// serve starts an Evidence Server over the registry client reaches, storing
// evidence on subjects, and returns its base URL once it is ready.
func serve(t *testing.T, client oci.BundleStore, trust, producer string, subjects ...string) string {
	t.Helper()
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	must(t, err)
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan error, 1)
	go func() {
		done <- app.NewService(client, nil).ServeEvidenceOnListener(ctx, ln, app.ServeOptions{
			TrustPath: trust, Subjects: subjects, Producers: []string{producer}})
	}()
	t.Cleanup(func() {
		cancel()
		if err := <-done; err != nil {
			t.Errorf("evidence server: %v", err)
		}
	})
	base := "http://" + ln.Addr().String()
	for deadline := time.Now().Add(10 * time.Second); ; time.Sleep(50 * time.Millisecond) {
		if resp, err := http.Get(base + "/api/evidence/v1/ready"); err == nil {
			_ = resp.Body.Close()
			if resp.StatusCode == http.StatusOK {
				return base
			}
		}
		if time.Now().After(deadline) {
			t.Fatalf("the Evidence Server at %s never became ready", base)
		}
	}
}

const offeringYAML = `pactoVersion: '2.4'
service:
  name: postgresql
  version: 1.0.0
  offering: postgresql
  owner:
    team: infra-data
configurations:
  - name: provisioning
    schema: configuration/schema.json
    required: true
workload: service
`

const offeringSchema = `{"type":"object","properties":{
  "class":{"type":"string","enum":["small","large"]},
  "storageGB":{"type":"integer"}}}`

const consumerYAML = `pactoVersion: '2.4'
service:
  name: invoices
  version: 1.0.0
  owner:
    team: billing
configurations:
  - name: database
    ref: oci://OFFERING
    required: true
environments:
  - name: staging
    file: environments/staging.yaml
workload: service
`

// bundle is the bundle of y with files.
func bundle(t *testing.T, y string, files map[string]string) *contract.Bundle {
	t.Helper()
	c, err := contract.Parse(bytes.NewReader([]byte(y)))
	must(t, err)
	fsys := fstest.MapFS{"pacto.yaml": {Data: []byte(y)}}
	for name, data := range files {
		fsys[name] = &fstest.MapFile{Data: []byte(data)}
	}
	return &contract.Bundle{Contract: c, RawYAML: []byte(y), FS: fsys}
}

func must(t *testing.T, err error) {
	t.Helper()
	if err != nil {
		t.Fatal(err)
	}
}
