package block

import (
	"context"
	"errors"
	"slices"
	"strings"
	"testing"

	"github.com/trianalab/pacto/v5/pkg/refusal"
	"github.com/trianalab/pacto/v5/pkg/schemax"
)

// stackParams is the schema of a stack head: ten needs, nested and flat,
// and a title.
var stackParams = schemax.Doc{"title": "LGTM stack", "properties": map[string]any{
	"database": map[string]any{schemax.DependencyKeyword: "postgresql"},
	"storage":  map[string]any{schemax.DependencyKeyword: "bucket"},
	"ui": map[string]any{"properties": map[string]any{
		"route": map[string]any{schemax.DependencyKeyword: "http-route"}, "tls": map[string]any{schemax.DependencyKeyword: "certificate"},
		"hostname": map[string]any{schemax.DependencyKeyword: "dns-record"}, "login": map[string]any{schemax.DependencyKeyword: "oidc-auth"}}},
	"ingest": map[string]any{"properties": map[string]any{
		"route": map[string]any{schemax.DependencyKeyword: "grpc-route"}, "tls": map[string]any{schemax.DependencyKeyword: "certificate"},
		"hostname": map[string]any{schemax.DependencyKeyword: "dns-record"}}},
}}

// stackParts are the ten parts of the stack: grafana-db reaches backups
// through its own need.
var stackParts = []string{"backups", "grafana-db", "ingest-cert", "ingest-dns", "ingest-route", "telemetry", "ui-cert", "ui-dns", "ui-login", "ui-route"}

// stackDecl is obs-platform with lgtm (when head) and its parts, plus
// extra configuration lines.
func stackDecl(head bool, extra string) string {
	out := "pactoVersion: \"2.6\"\nservice: {name: obs-platform, version: 1.0.0, domain: platform}\nconfigurations:\n"
	if head {
		out += "  - {name: lgtm, required: true, ref: 'oci://reg.io/acme/stack-iface:1.0.0@sha256:si', values: {database: grafana-db, storage: telemetry, " +
			"ui: {route: ui-route, tls: ui-cert, hostname: ui-dns, login: ui-login}, ingest: {route: ingest-route, tls: ingest-cert, hostname: ingest-dns}}}\n"
	}
	for _, p := range stackParts {
		values := "{}"
		if p == "grafana-db" {
			values = "{backupBucket: backups}"
		}
		out += "  - {name: " + p + ", required: true, ref: 'oci://reg.io/acme/part:1.0.0@sha256:part', values: " + values + "}\n"
	}
	return out + extra
}

// retireRegistry holds the stack interface (serving otlp), the part
// offering and obs-platform's head at head.
func retireRegistry(head string) *fakeRegistry {
	iface := strings.Replace(obsIface, "name: telemetry-store", "name: lgtm", 1)
	return (&fakeRegistry{}).
		add(Block{Ref: Ref{Repo: "reg.io/acme/stack-iface", Digest: "sha256:si"}, Kind: KindInterface, Name: "lgtm", Params: stackParams, Files: map[string][]byte{"pacto.yaml": []byte(iface)}}).
		add(Block{Ref: Ref{Repo: "reg.io/acme/part", Digest: "sha256:part"}, Kind: KindOffering, Name: "part",
			Params: schemax.Doc{"properties": map[string]any{"backupBucket": map[string]any{schemax.DependencyKeyword: "bucket"}, "other": map[string]any{schemax.DependencyKeyword: "bucket"}}}}).
		add(Block{Ref: Ref{Repo: "reg.io/acme/obs-platform", Digest: "sha256:head"}, Kind: KindService, Name: "obs-platform", Files: map[string][]byte{"pacto.yaml": []byte(head)}})
}

// planRetire plans obs-platform declaring decl over a head of head, with
// the uses given.
func planRetire(t *testing.T, head, decl string, uses []Use, err error) (Plan, error) {
	t.Helper()
	k := NewKernel(Options{Planners: map[Kind]Planner{KindService: contractPlanner{decl: decl}}, Registry: retireRegistry(head),
		Uses: func(context.Context, Kind, Ref) ([]Use, error) { return uses, err }})
	return k.PlanChange(t.Context(), Change{Kind: KindService, Name: "obs-platform", Registry: "reg.io/acme"})
}

func TestRemovingAHeadInUseIsBlockInUse(t *testing.T) {
	checkout := Use{Service: "checkout", Environment: "dev", Cluster: "B", Serves: "otlp", Via: "telemetry.backend", Place: "payments/checkout (dev, cluster B)"}
	p, err := planRetire(t, stackDecl(true, ""), stackDecl(false, ""), []Use{checkout}, nil)
	var r *refusal.Refusal
	if !errors.As(err, &r) || r.Code != refusal.BlockInUse || !strings.Contains(r.Message, "1 configuration still uses obs-platform") ||
		!strings.Contains(r.Message, "payments/checkout (dev, cluster B)") {
		t.Fatalf("%v", err)
	}
	if p.RemoveParts != nil {
		t.Fatalf("a head in use proposes its parts: %+v", p.RemoveParts)
	}
	if p, _ := planRetire(t, stackDecl(true, ""), stackDecl(false, ""), nil, errors.New("down")); p.RemoveParts != nil {
		t.Fatalf("uses unread propose parts: %+v", p.RemoveParts)
	}
}

func TestRemovingAHeadProposesItsOnlyParts(t *testing.T) {
	p, err := planRetire(t, stackDecl(true, ""), stackDecl(false, ""), []Use{{Service: "billing", Serves: "logs", Via: "a.b"}}, nil)
	if err != nil || p.RemoveParts == nil || p.RemoveParts.Heading != "Remove the LGTM stack and the parts only it uses" ||
		!slices.Equal(p.RemoveParts.Configurations, stackParts) {
		t.Fatalf("%+v %v", p.RemoveParts, err)
	}
	// telemetry is shared with another head, so it is not listed.
	other := "  - {name: archive, required: true, ref: 'oci://reg.io/acme/part:1.0.0@sha256:part', values: {other: telemetry}}\n"
	p, err = planRetire(t, stackDecl(true, other), stackDecl(false, other), nil, nil)
	if err != nil || p.RemoveParts == nil || slices.Contains(p.RemoveParts.Configurations, "telemetry") || len(p.RemoveParts.Configurations) != 9 {
		t.Fatalf("%+v %v", p.RemoveParts, err)
	}
	// Keeping the head, or dropping its parts already, proposes nothing.
	if p, err := planRetire(t, stackDecl(true, ""), stackDecl(true, ""), nil, nil); err != nil || p.RemoveParts != nil {
		t.Fatalf("%+v %v", p.RemoveParts, err)
	}
	if p, err := planRetire(t, stackDecl(true, ""), "pactoVersion: \"2.6\"\nservice: {name: obs-platform, version: 1.1.0}\n", nil, nil); err != nil || p.RemoveParts != nil {
		t.Fatalf("%+v %v", p.RemoveParts, err)
	}
}
