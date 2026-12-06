package provideradapter

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"path"
	"strings"
	"testing"
	"time"

	mcpsdk "github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/trianalab/pacto/v4/internal/app"
	"github.com/trianalab/pacto/v4/internal/cli"
	"github.com/trianalab/pacto/v4/internal/mcp"
	"github.com/trianalab/pacto/v4/pkg/delivery"
	"github.com/trianalab/pacto/v4/pkg/deliveryrecord"
	"github.com/trianalab/pacto/v4/pkg/evidence"
	"github.com/trianalab/pacto/v4/pkg/evidenceenvelope"
	"github.com/trianalab/pacto/v4/pkg/evidenceingest"
	"github.com/trianalab/pacto/v4/pkg/fleet"
	"github.com/trianalab/pacto/v4/pkg/signing"
)

const fixtureProducer = "fixture-adapter"

// fixtureAdapter is the smallest adapter there is: it verifies the intents
// with the recorder's key, provisions nothing and reports every change done,
// signed with its own key. It knows no provider.
type fixtureAdapter struct {
	env    Env
	verify delivery.Verifier
	reader deliveryrecord.Reader
	last   int64
	seq    uint64
}

func newFixture(t *testing.T, env Env) Adapter {
	tc, err := delivery.ProvisionTrust(env.RecorderTrust, nil, env.Cluster)
	must(t, err)
	v, err := signing.TrustVerifier(tc)
	must(t, err)
	return &fixtureAdapter{env: env, verify: v}
}

func (a *fixtureAdapter) Handle(ctx context.Context) error {
	intents, _, err := a.reader.ListProvisionIntents(ctx, a.env.Records, delivery.ProvisionIntentStream(a.env.Cluster), a.verify, a.last)
	for _, si := range intents {
		for _, c := range si.Intent.Changes {
			if err := a.report(ctx, si.Intent, c); err != nil {
				return err
			}
		}
		a.last = si.Intent.Seq
	}
	return err
}

func (a *fixtureAdapter) report(ctx context.Context, p delivery.ProvisionIntent, c delivery.ProvisionIntentChange) error {
	phase := evidence.PhaseReady
	if c.Action == delivery.ProvisionDelete {
		phase = evidence.PhaseDeleting
	}
	now := time.Now().UTC()
	repo, _, _ := strings.Cut(p.Revision, "@")
	obs := evidence.NewResourceProvisioned(evidence.SubjectRef{Kind: "configuration", Name: c.Configuration},
		evidence.ProvisionedObservation{Provider: path.Base(c.OfferingRepository), Phase: phase, Environment: p.Environment,
			ExternalRef: fleet.ManagedObjectRef("Database", c.Namespace, c.Name)}, evidence.Provenance{Collector: fixtureProducer, DetectedAt: now})
	a.seq++
	env, err := evidenceenvelope.Sign(evidenceenvelope.Envelope{ID: fmt.Sprintf("%s-%d", fixtureProducer, a.seq), Sequence: a.seq, IssuedAt: now,
		Producer: evidenceenvelope.Producer{ID: fixtureProducer, KeyID: a.env.KeyID},
		EvidenceSet: evidence.EvidenceSet{Subject: evidence.SubjectRef{Kind: "resource", Name: repo + "/" + p.Environment + "/configuration/" + c.Configuration},
			ContractRef: "oci://" + p.Revision, Source: fixtureProducer, ObservedAt: now, Observations: []evidence.Observation{obs}}}, a.env.Key)
	if err != nil {
		return err
	}
	body, _ := json.Marshal(env)
	resp, err := http.Post(a.env.EvidenceURL+evidenceingest.EnvelopesPath, "application/json", bytes.NewReader(body))
	if err != nil {
		return err
	}
	_ = resp.Body.Close()
	if resp.StatusCode != http.StatusAccepted {
		return fmt.Errorf("the Evidence Server answered %d", resp.StatusCode)
	}
	return nil
}

func TestProviderAdapterConformanceFixture(t *testing.T) {
	Run(t, fixtureProducer, newFixture)
}

// TestFixtureAdapterResourcesNameNoProvider: what the fixture adapter
// reported reads Ready on every surface, and no surface names Crossplane.
func TestFixtureAdapterResourcesNameNoProvider(t *testing.T) {
	w := NewWorld(t, fixtureProducer, true)
	a := newFixture(t, w.Env)
	w.Push(t, w.recorder, w.Intent(1, delivery.ProvisionCreate))
	handle(t, a)

	t.Setenv("PACTO_NO_UPDATE_CHECK", "1")
	t.Setenv("HOME", t.TempDir())
	t.Setenv("XDG_CACHE_HOME", t.TempDir())
	args := []string{"fleet", "entity", "service", Consumer, "--local", "", "--evidence-url", w.EvidenceURL, "--oci", w.ConsumerRef, "--oci", w.OfferingRef}
	text := pacto(t, w, args...)
	if !strings.Contains(text, "Resources:") || !strings.Contains(text, "Ready") {
		t.Fatalf("the Resources block reads no Ready:\n%s", text)
	}
	answers := map[string]string{"text": text, "json": pacto(t, w, append(args, "--output-format", "json")...), "mcp": fleetEntity(t, w)}
	for surface, out := range answers {
		if !strings.Contains(out, "Ready") {
			t.Errorf("the %s answer reads no Ready:\n%s", surface, out)
		}
		if strings.Contains(strings.ToLower(out), "crossplane") {
			t.Errorf("the %s answer names Crossplane for an adapter that knows nothing of it:\n%s", surface, out)
		}
	}
}

// pacto runs the CLI in process.
func pacto(t *testing.T, w *World, args ...string) string {
	t.Helper()
	root := cli.NewRootCommand(app.NewService(w.store, nil), cli.VersionInfo{Version: "test"})
	var out bytes.Buffer
	root.SetArgs(args)
	root.SetOut(&out)
	root.SetErr(&out)
	if err := root.Execute(); err != nil {
		t.Fatalf("pacto %s: %v\n%s", strings.Join(args, " "), err, out.String())
	}
	return out.String()
}

// fleetEntity is the MCP Resources answer for the consumer: pacto_fleet_entity,
// whose service answer carries each use's provisioning (pacto_fleet_get
// carries none).
func fleetEntity(t *testing.T, w *World) string {
	t.Helper()
	snap := w.Snapshot(t)
	server, err := mcp.New("test", mcp.Authoring{}, mcp.Modes{Fleet: &mcp.FleetMode{
		Src: func(context.Context) (*fleet.Query, error) { return fleet.NewQuery(snap), nil }}})
	must(t, err)
	st, ct := mcpsdk.NewInMemoryTransports()
	_, err = server.Connect(t.Context(), st, nil)
	must(t, err)
	session, err := mcpsdk.NewClient(&mcpsdk.Implementation{Name: "test", Version: "1"}, nil).Connect(t.Context(), ct, nil)
	must(t, err)
	t.Cleanup(func() { _ = session.Close() })
	res, err := session.CallTool(t.Context(), &mcpsdk.CallToolParams{Name: "pacto_fleet_entity", Arguments: map[string]any{"kind": "service", "key": Consumer, "detail": "full"}})
	must(t, err)
	var b strings.Builder
	for _, c := range res.Content {
		if tc, ok := c.(*mcpsdk.TextContent); ok {
			b.WriteString(tc.Text)
		}
	}
	if res.IsError || !strings.Contains(b.String(), "Ready") {
		t.Fatalf("pacto_fleet_entity service %s = %s, want a Ready resource", Consumer, b.String())
	}
	return b.String()
}
