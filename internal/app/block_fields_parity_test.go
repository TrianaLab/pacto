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
