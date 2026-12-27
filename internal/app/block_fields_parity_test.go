package app

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"oras.land/oras-go/v2/registry/remote"

	"github.com/trianalab/pacto/v5/pkg/block"
	"github.com/trianalab/pacto/v5/pkg/delivery"
	"github.com/trianalab/pacto/v5/pkg/refusal"
	"github.com/trianalab/pacto/v5/pkg/validation"
)

// fieldCheckCasesFile is the table of invalid field inputs and the verdict
// the server's plan check gives each: the dashboard's field validator shows
// exactly that verdict at that field (kit/fieldCheck.parity.test.ts), so
// the client and the plan check never disagree (R15-09).
// PACTO_UPDATE_FIELD_CASES=1 rewrites it from the plan check.
var fieldCheckCasesFile = filepath.Join("..", "..", "pkg", "dashboard", "frontend", "src", "app", "kit", "testdata", "fieldcheck-cases.json")

// fieldCase is one invalid input of one form and the server's verdict:
// the refusal's code, the path it names and its message.
type fieldCase struct {
	Name    string         `json:"name"`
	Form    string         `json:"form"`
	Input   map[string]any `json:"input"`
	Code    string         `json:"code"`
	Path    string         `json:"path"`
	Message string         `json:"message"`
}

func TestFieldCheckCasesAreThePlanCheck(t *testing.T) {
	e := newSettingsEnv(t)
	settings := map[string]any{"delivery": map[string]any{"gates": map[string]any{"providers": []any{map[string]any{"name": "security-scan", "type": "http", "url": "https://scan.acme.example/verdict"}}}}}
	if _, _, err := e.publish(t, e.person, block.Approval{}, settingsValues(settings)); err != nil {
		t.Fatal(err)
	}
	dark := newSettingsEnv(t)
	dark.svc.sys.refusalRepo = func(string) (*remote.Repository, error) { return nil, errors.New("no credentials") }
	gate := func(name string, env *settingsEnv, input map[string]any, values map[string]any) fieldCase {
		// through the kernel, as POST /api/block/plan answers the dashboard
		p, _ := env.svc.BlockKernel().PlanChange(WithBlockCaller(t.Context(), env.person), block.Change{Kind: block.KindPolicy, Name: "external-into-prod", Registry: env.registry, Edit: &block.Edit{Values: values}})
		if len(p.Refusals) != 1 {
			t.Fatalf("%s: want one refusal, got %+v", name, p.Refusals)
		}
		r := p.Refusals[0]
		return fieldCase{Name: name, Form: "gate", Input: input, Code: string(r.Code), Path: r.Path, Message: r.Message}
	}
	now := time.Date(2026, 12, 26, 12, 0, 0, 0, time.UTC)
	scale := func(name string, replicas int32, room *int) fieldCase {
		spec := delivery.OperationSpec{Type: delivery.TypeScaleOverride, Reason: "the sale tonight", Params: delivery.Params{Replicas: &replicas, ExpiresAt: now.Add(4 * time.Hour).Format(time.RFC3339)}}
		p := delivery.PlanFor(t.Context(), delivery.PlanInput{Spec: spec, Class: delivery.ClassHuman, Now: now, ReplicaMax: room})
		if p.Predicted != delivery.PredictRejected || len(p.Conflicts) != 1 {
			t.Fatalf("%s: want one conflict, got %+v", name, p)
		}
		code, msg, _ := strings.Cut(p.Conflicts[0], ": ")
		return fieldCase{Name: name, Form: "scale", Input: map[string]any{"replicas": replicas, "max": room}, Code: code, Message: msg}
	}
	// R15-hosts: a route's public address, through the kernel's plan of the
	// service's contract, as POST /api/block/plan answers the builder
	route := func(name, env string) fieldCase {
		a := newAttachEnv(t)
		a.fleet = heldFleet("web.example.com", env)
		_, err := a.svc.BlockKernel().PlanChange(a.ctx(t), block.Change{Kind: block.KindService, Name: "web", Registry: a.registry, Edit: &block.Edit{Set: map[string]any{"summary": "web"}}})
		r, ok := refusal.As(err)
		if !ok {
			t.Fatalf("%s: want a refusal, got %v", name, err)
		}
		return fieldCase{Name: name, Form: "route", Input: map[string]any{"host": "web.example.com"}, Code: string(r.Code), Path: r.Path, Message: r.Message}
	}
	ten := 10
	got := []fieldCase{
		gate("a provider Settings does not list", e, map[string]any{"prov": "zzz-nobody"}, map[string]any{"type": "external", "provider": "zzz-nobody"}),
		gate("a provider while Settings cannot be read", dark, map[string]any{"prov": "secur"}, map[string]any{"type": "external", "provider": "secur"}),
		gate("no provider", e, map[string]any{"prov": ""}, map[string]any{"type": "external"}),
		scale("replicas past the operation's bound", 99999, nil),
		scale("replicas past the pod quota's room", 15, &ten),
		route("a host another environment holds on the cluster", "staging"),
	}
	// R15-forms: Connect's field validator is the source check, planned through the kernel as POST /api/block/plan
	// answers a new connection (action create)
	connect := func(name string, input map[string]any, src string, values map[string]any) fieldCase {
		p, _ := e.svc.BlockKernel().PlanChange(WithBlockCaller(t.Context(), e.person), block.Change{Kind: block.KindSource, Name: src, Registry: e.registry, Action: block.ActionCreate, Edit: &block.Edit{Values: values}})
		if len(p.Refusals) == 0 {
			t.Fatalf("%s: want a refusal, got none", name)
		}
		r := p.Refusals[0]
		return fieldCase{Name: name, Form: "connect", Input: input, Code: string(r.Code), Path: r.Path, Message: r.Message}
	}
	got = append(got,
		connect("a registry that is no registry and path", map[string]any{"kind": "oci", "name": "registry", "ep": "https://ghcr.io"}, "registry", map[string]any{"type": "registry", "ref": "https://ghcr.io"}),
		connect("a name that is no name", map[string]any{"kind": "oci", "name": "Bad_Name", "ep": "ghcr.io/acme"}, "Bad_Name", map[string]any{"type": "registry", "ref": "ghcr.io/acme"}),
		connect("a trusted publisher identity left empty", map[string]any{"kind": "ci", "name": "ci", "ep": "https://token.actions.githubusercontent.com"}, "ci", map[string]any{"type": "ci", "issuer": "https://token.actions.githubusercontent.com"}),
	)
	// R15-forms: the forms whose own write plans nothing first take their verdict from the field rules
	// (POST /api/field-check serves validation.CheckField), the rule each write applies
	rule := func(name, form string, input map[string]any, r validation.FieldRule, path, what, value string) fieldCase {
		rs := validation.CheckField(r, path, what, value)
		if len(rs) != 1 {
			t.Fatalf("%s: want one refusal, got %+v", name, rs)
		}
		return fieldCase{Name: name, Form: form, Input: input, Code: string(rs[0].Code), Path: rs[0].Path, Message: rs[0].Message}
	}
	// the exception's own check, the one its plan runs (pacto block plan --accept-vulnerability)
	exception := func(name string, input map[string]any, v delivery.AcceptedVulnerability) fieldCase {
		r, ok := refusal.As(checkException(v, now))
		if !ok {
			t.Fatalf("%s: want a refusal", name)
		}
		return fieldCase{Name: name, Form: "exception", Input: input, Code: string(r.Code), Path: r.Path, Message: r.Message}
	}
	// a Freeze's reason, by the delivery plan the dialog's field check asks
	freeze := func(name, reason string) fieldCase {
		spec := delivery.OperationSpec{Type: delivery.TypeFreeze, Reason: reason}
		p := delivery.PlanFor(t.Context(), delivery.PlanInput{Spec: spec, Class: delivery.ClassHuman, Now: now})
		if p.Predicted != delivery.PredictRejected || len(p.Conflicts) != 1 {
			t.Fatalf("%s: want one conflict, got %+v", name, p)
		}
		code, msg, _ := strings.Cut(p.Conflicts[0], ": ")
		return fieldCase{Name: name, Form: "freeze", Input: map[string]any{"reason": reason}, Code: code, Message: msg}
	}
	// an interface's new field, by the interface's own check (edit.core.properties.<field>), as Add a field plans it
	rev := newRevisionEnv(t)
	rev.pushFiles(t, rev.registry+"/cache", "1.0.0", dirFiles(t, starterDir("interfaces/cache")), rev.vendor)
	iface := func(name string, input map[string]any, key string, node map[string]any) fieldCase {
		p, _ := rev.svc.BlockKernel().PlanChange(rev.ctx(t, nil), block.Change{Kind: block.KindInterface, Name: "cache", Edit: &block.Edit{Set: map[string]any{"core.properties." + key: node}}})
		if len(p.Refusals) == 0 {
			t.Fatalf("%s: want a refusal, got none", name)
		}
		r := p.Refusals[0]
		return fieldCase{Name: name, Form: "iface", Input: input, Code: string(r.Code), Path: r.Path, Message: r.Message}
	}
	got = append(got,
		iface("a field name that is no parameter name", map[string]any{"name": "retention-days", "default": "7"}, "retention-days", map[string]any{"type": "integer", "default": 7, "x-pacto-tier": "contract"}),
		iface("a default its type does not hold", map[string]any{"name": "retentionDays", "default": "seven"}, "retentionDays", map[string]any{"type": "integer", "default": "seven", "x-pacto-tier": "contract"}),
	)
	long := strings.Repeat("x", validation.MaxReason+1)
	got = append(got,
		rule("a cluster name that is no name", "addcluster", map[string]any{"name": "EU West"}, validation.RuleName, "nm", "cluster", "EU West"),
		rule("a rejection with no reason", "reject", map[string]any{"reason": " "}, validation.RuleReason, "reason", "why you reject it", " "),
		rule("a VEX reason past the bound", "vex", map[string]any{"why": long}, validation.RuleReason, "why", "the owner's reason", long),
		rule("an agent access name that is no name", "agentaccess", map[string]any{"name": "Agents!"}, validation.RuleName, "name", "agent access", "Agents!"),
		rule("an environment name that is no name", "envcreate", map[string]any{"name": "Pr 42"}, validation.RuleName, "name", "environment", "Pr 42"),
		rule("a Runs on that is no selector", "envsel", map[string]any{"sel": "region"}, validation.RuleSelector, "sel", "the clusters it runs on", "region"),
		exception("an expiry past the ceiling", map[string]any{"until": "2027-02-01", "reason": "not reachable"}, delivery.AcceptedVulnerability{ID: "CVE-1", Until: "2027-02-01", Reason: "not reachable"}),
		exception("an exception with no reason", map[string]any{"until": "2027-01-01", "reason": ""}, delivery.AcceptedVulnerability{ID: "CVE-1", Until: "2027-01-01", Reason: ""}),
		freeze("a Freeze with no reason", ""),
	)
	body, _ := json.MarshalIndent(got, "", "  ")
	body = append(body, '\n')
	if os.Getenv("PACTO_UPDATE_FIELD_CASES") == "1" {
		if err := os.WriteFile(fieldCheckCasesFile, body, 0o644); err != nil {
			t.Fatal(err)
		}
	}
	want, err := os.ReadFile(fieldCheckCasesFile)
	if err != nil || string(want) != string(body) {
		t.Fatalf("%s is not what the plan check answers; run PACTO_UPDATE_FIELD_CASES=1 go test ./internal/app -run TestFieldCheckCasesAreThePlanCheck (%v)\n%s", fieldCheckCasesFile, err, body)
	}
}
