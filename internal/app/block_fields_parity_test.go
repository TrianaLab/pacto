package app

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"testing/fstest"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/santhosh-tekuri/jsonschema/v6"
	"oras.land/oras-go/v2/registry/remote"

	"github.com/trianalab/pacto/v5/pkg/block"
	"github.com/trianalab/pacto/v5/pkg/contract"
	"github.com/trianalab/pacto/v5/pkg/delivery"
	"github.com/trianalab/pacto/v5/pkg/fleet"
	"github.com/trianalab/pacto/v5/pkg/refusal"
	"github.com/trianalab/pacto/v5/pkg/validation"
)

// fieldCheckCasesFile is the table of invalid field inputs and the verdict
// the server's plan check gives each: the dashboard's field validator shows
// exactly that verdict at that field (kit/fieldCheck.parity.test.ts), so
// the client and the plan check never disagree (R15-09).
// PACTO_UPDATE_FIELD_CASES=1 rewrites it from the plan check.
var fieldCheckCasesFile = filepath.Join("..", "..", "pkg", "dashboard", "frontend", "src", "app", "kit", "testdata", "fieldcheck-cases.json")

// routeCase is the refusal the kernel's plan of service svc's contract
// gives on a fleet snap where its route's host web.example.com is held.
func routeCase(t *testing.T, name string, snap *fleet.FleetSnapshot, svc string) fieldCase {
	t.Helper()
	a := newAttachEnv(t)
	a.fleet = snap
	_, err := a.svc.BlockKernel().PlanChange(a.ctx(t), block.Change{Kind: block.KindService, Name: svc, Registry: a.registry, Edit: &block.Edit{Set: map[string]any{"summary": svc}}})
	r, ok := refusal.As(err)
	if !ok {
		t.Fatalf("%s: want a refusal, got %v", name, err)
	}
	return fieldCase{Name: name, Form: "route", Input: map[string]any{"host": "web.example.com"}, Code: string(r.Code), Path: r.Path, Message: r.Message}
}

// templateCase (R16-08) is the refusal for the template a golden path points
// to, by the rule the plan reads it with before the catalog (its form) and
// the catalog's answer at url (not there).
func templateCase(t *testing.T, name, ref, url string) fieldCase {
	t.Helper()
	_, err := (&Service{}).InferredTemplate(t.Context(), url, "", fleet.TemplateSubjectPrefix+ref)
	r, ok := refusal.As(err)
	if !ok {
		t.Fatalf("%s: want a refusal, got %v", name, err)
	}
	// the stub's address changes per run: the case names the catalog by a fixed host
	msg := strings.ReplaceAll(r.Message, strings.TrimPrefix(url, "http://"), "catalog.acme.io")
	return fieldCase{Name: name, Form: "goldenpath", Input: map[string]any{"ref": ref}, Code: string(r.Code), Path: r.Path, Message: msg}
}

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
	ten := 10
	got := []fieldCase{
		gate("a provider Settings does not list", e, map[string]any{"prov": "zzz-nobody"}, map[string]any{"type": "external", "provider": "zzz-nobody"}),
		gate("a provider while Settings cannot be read", dark, map[string]any{"prov": "secur"}, map[string]any{"type": "external", "provider": "secur"}),
		gate("no provider", e, map[string]any{"prov": ""}, map[string]any{"type": "external"}),
		scaleCase(t, now, "replicas past the operation's bound", 99999, nil),
		scaleCase(t, now, "replicas past the pod quota's room", 15, &ten),
		// R15-hosts: a route's public address, through the kernel's plan of the service's contract, as POST /api/block/plan
		// answers the builder
		routeCase(t, "a host another environment holds on the cluster", heldFleet("web.example.com", "staging"), "web"),
		// R16-08: a gate type's own parameters, through the same plan: a change window that holds nothing
		gate("a change window that holds nothing", e, map[string]any{"t": "window", "days": []any{}, "hours": ""}, map[string]any{"type": "window", "timezone": "UTC"}),
		gate("an approval nobody gives", e, map[string]any{"t": "approval", "who": "", "n": 1}, map[string]any{"type": "approval", "approvers": []any{}, "count": 1}),
		gate("a readiness above the scale", e, map[string]any{"t": "readiness", "min": 150}, map[string]any{"type": "readiness", "minScore": 150}),
		gate("a policy bundle by a tag", e, map[string]any{"t": "policy", "bundle": "oci://ghcr.io/acme/policies/prod:1.0.0"}, map[string]any{"type": "policy", "bundle": "oci://ghcr.io/acme/policies/prod:1.0.0"}),
		gate("waves whose first covers nothing", e, map[string]any{"t": "progressive", "waves": "0,100", "wait": ""}, map[string]any{"type": "progressive", "waves": 2, "sizes": []any{"0%"}}),
		// R16-08: a service that runs in test and prod on one cluster, its route's host set once for both
		routeCase(t, "a host the service's two environments on one cluster both ask for", &fleet.FleetSnapshot{GeneratedAt: time.Now()}, "web2"),
	}
	// R16-08: the template a golden path points to, by the rule the plan reads it with before the catalog (its form) and
	// the catalog's answer (not there)
	got = append(got,
		templateCase(t, "a template that is no namespace/name", "My Template!", "https://catalog.acme.io"),
		templateCase(t, "a template the catalog does not hold", "default/payments-api-template", backstageStub(t, 200, templatePage)),
	)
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
	// D2 (W3 P3): an offering's default past its interface's limit, by the binding planner's overlay check, as Edit defaults
	// and Offer to teams' Choices plan it (edit.overlay)
	canon := newCanonEnv(t)
	wide := map[string]any{"properties": map[string]any{"storageGi": map[string]any{"default": 2000}}}
	op, _ := offeringPlanner{canon.svc}.Plan(canon.bindingCtx(t, nil), bindingChange("pg", map[string]any{implementsPath: ociPinned(canon.iface), "adapter": ociPinned(canon.adapter), "overlay": wide}))
	if len(op.Refusals) != 1 {
		t.Fatalf("a widening overlay: want one refusal, got %+v", op.Refusals)
	}
	got = append(got, fieldCase{Name: "a default past the interface's limit", Form: "overlay", Input: map[string]any{"field": "storageGi", "default": "2000"},
		Code: string(op.Refusals[0].Code), Path: op.Refusals[0].Path, Message: op.Refusals[0].Message})
	got = append(got, fieldCase{Name: "a default past the interface's limit, edited on the offering", Form: "defaults", Input: map[string]any{"field": "storageGi", "default": "2000"},
		Code: string(op.Refusals[0].Code), Path: op.Refusals[0].Path, Message: op.Refusals[0].Message})
	long := strings.Repeat("x", validation.MaxReason+1)
	got = append(got,
		ruleCase(t, "a cluster name that is no name", "addcluster", map[string]any{"name": "EU West"}, validation.RuleName, "nm", "cluster", "EU West"),
		ruleCase(t, "a rejection with no reason", "reject", map[string]any{"reason": " "}, validation.RuleReason, "reason", "why you reject it", " "),
		ruleCase(t, "a VEX reason past the bound", "vex", map[string]any{"why": long}, validation.RuleReason, "why", "the owner's reason", long),
		ruleCase(t, "an agent access name that is no name", "agentaccess", map[string]any{"name": "Agents!"}, validation.RuleName, "name", "agent access", "Agents!"),
		ruleCase(t, "an environment name that is no name", "envcreate", map[string]any{"name": "Pr 42"}, validation.RuleName, "name", "environment", "Pr 42"),
		ruleCase(t, "a Runs on that is no selector", "envsel", map[string]any{"sel": "region"}, validation.RuleSelector, "sel", "the clusters it runs on", "region"),
		exceptionCase(t, now, "an expiry past the ceiling", map[string]any{"until": "2027-02-01", "reason": "not reachable"}, delivery.AcceptedVulnerability{ID: "CVE-1", Until: "2027-02-01", Reason: "not reachable"}),
		exceptionCase(t, now, "an exception with no reason", map[string]any{"until": "2027-01-01", "reason": ""}, delivery.AcceptedVulnerability{ID: "CVE-1", Until: "2027-01-01", Reason: ""}),
		freezeCase(t, now, "a Freeze with no reason", ""),
	)
	// R15-forms (adversarial review): every editable form the verdict detector finds (kit/verdicts.testkit.ts) has its
	// case. The field rules each write applies, as POST /api/field-check serves them; the plan of a values form, the
	// builder's rename, a restore's moment and a presence the server refuses as ParameterRequired.
	policyRequired := gate("no provider", e, map[string]any{"prov": ""}, map[string]any{"type": "external"})
	as := func(c fieldCase, form string, input map[string]any) fieldCase {
		c.Form, c.Input = form, input
		return c
	}
	got = append(got,
		// R17-12: a found offering is offered in the offer wizard; the declaration drawer keeps an outside system's owner team
		ruleCase(t, "an outside system's owner team Pacto does not read", "declare", map[string]any{"owner": "nope", "known": []string{"payments"}}, validation.RuleEntity, "owner", "team", "nope", "payments"),
		ruleCase(t, "a team Pacto does not read", "entity", map[string]any{"value": "nope", "known": []string{"payments"}}, validation.RuleEntity, "v", "team", "nope", "payments"),
		as(policyRequired, "schemaform", map[string]any{"provider": ""}),
		as(policyRequired, "signin", map[string]any{"token": ""}),
		as(policyRequired, "impledit", map[string]any{"region": ""}),
		ruleCase(t, "an import reference with no registry", "importref", map[string]any{"ref": "acme/postgres"}, validation.RuleOCIRef, "ref", "the adapter", "acme/postgres"),
		ruleCase(t, "a combined block named with a space", "combine", map[string]any{"name": "shop blocks"}, validation.RuleName, "name", "offering", "shop blocks"),
		ruleCase(t, "a block renamed to a name the drawing holds", "rename", map[string]any{"name": "db", "held": []string{"db"}}, validation.RuleName, "name", "block", "db", "db"),
		ruleCase(t, "a chart repository with a tag", "chartrepo", map[string]any{"repo": "oci://ghcr.io/acme/charts:1.0.0"}, validation.RuleChartRepo, "repo", "the chart", "oci://ghcr.io/acme/charts:1.0.0"),
		ruleCase(t, "a saved view name another view holds", "savedview", map[string]any{"name": "prod", "held": []string{"prod"}}, validation.RuleLabel, "name", "saved view", "prod", "prod"),
		ruleCase(t, "a new offering under a name the catalog holds", "create", map[string]any{"name": "cache", "held": []string{"cache"}}, validation.RuleName, "name", "offering", "cache", "cache"),
		restoreMoment(t, "a moment before the database existed", "2026-12-17T05:00:00Z"),
	)
	// R15-forms: the builder's start fields (ServiceBuilder), by the kernel's plan of the new service's start, as POST
	// /api/block/plan answers the builder's live check
	builder := func(name string, input map[string]any, start *block.Start) fieldCase {
		d := newDeclareEnv(t)
		_, err := d.svc.BlockKernel().PlanChange(kernelCtx(t.Context(), claimBase(d)), block.Change{Kind: block.KindService, Name: "shop", Registry: d.host + "/acme", Start: start})
		r, ok := refusal.As(err)
		if !ok {
			t.Fatalf("%s: want a refusal, got %v", name, err)
		}
		return fieldCase{Name: name, Form: "builder", Input: input, Code: string(r.Code), Path: r.Path, Message: r.Message}
	}
	empty := ""
	got = append(got, builder("a running workload left unnamed", map[string]any{"start": "workload", "workload": ""}, &block.Start{Workload: &empty}))
	// R15-forms (H4): the write forms whose fields reach a plan with no verdict site of their own (only bind:value beside a
	// ChangeFlow): each field states the plan's refusal, so each form has its case, through the kernel's plan of its change
	planned := func(name, form string, input map[string]any, env *settingsEnv, c block.Change) fieldCase {
		c.Registry = env.registry
		p, _ := env.svc.BlockKernel().PlanChange(WithBlockCaller(t.Context(), env.person), c)
		if len(p.Refusals) == 0 {
			t.Fatalf("%s: want a refusal, got none", name)
		}
		r := p.Refusals[0]
		return fieldCase{Name: name, Form: form, Input: input, Code: string(r.Code), Path: r.Path, Message: r.Message}
	}
	issuer := "https://token.actions.githubusercontent.com"
	got = append(got,
		planned("a catalog reference that is no OCI reference", "catalog", map[string]any{"name": "acme", "ref": "not a ref", "identity": "x", "issuer": issuer}, e,
			block.Change{Kind: block.KindCatalog, Name: "acme", Edit: &block.Edit{Values: map[string]any{"name": "acme", "ref": "not a ref", "identity": "x", "issuer": issuer}}}),
		planned("an adoption step there is none of", "adopt", map[string]any{"step": "bogus"}, e,
			block.Change{Kind: block.KindAdoption, Name: "web", Edit: &block.Edit{Values: map[string]any{"kind": "Application", "step": "bogus"}}}),
		planned("a producer package whose tag is no version", "producer", map[string]any{"ref": "xpkg.upbound.io/upbound/provider-aws:v1"}, e,
			block.Change{Kind: block.KindProducer, Name: "provider-aws", Edit: &block.Edit{Values: map[string]any{"type": "provider", "package": "xpkg.upbound.io/upbound/provider-aws:v1"}}}),
		planned("a platform map with no environments", "advanced", map[string]any{"src": "ladders: []\n"}, e,
			block.Change{Kind: block.KindLadder, Name: "platform-map", Edit: &block.Edit{Values: map[string]any{"ladders": []any{}}}}),
	)
	// the platform map panels' fields: each by the field rule POST /api/field-check serves, at the field (a ladder's path is
	// the platform map plan's, views/delivery/draftVerdicts.test.ts)
	got = append(got,
		ruleCase(t, "a limit that is no quantity", "envpanel", map[string]any{"field": "pods", "value": "lots"}, validation.RuleQuantity, "lim.pods", "pods", "lots"),
		ruleCase(t, "a ladder renamed to a name another ladder holds", "ladderpanel", map[string]any{"name": "main", "held": []string{"main"}}, validation.RuleName, "#name", "ladder", "main", "main"),
		ruleCase(t, "a Runs on offering named by a tag", "envpanel", map[string]any{"field": "sel", "value": "ghcr.io/acme/offerings/vcluster:1.0.0"}, validation.RuleRunsOn, "sel", "where it runs", "ghcr.io/acme/offerings/vcluster:1.0.0"),
	)
	// a step's gates (GateDialog): a second gate of one kind there, by the ladder planner's plan of the platform map
	stepMap := block.PlatformMap{Environments: []block.MapEnvironment{{Name: "dev"}, {Name: "prod"}},
		Ladders: []block.MapLadder{{Name: "web", Path: []string{"dev", "prod"}, Gates: map[string][]string{"dev>prod": {"approval", "managers"}}}}}
	sp, _ := ladderPlanner{documentPlanner{block.KindLadder}, nil, nil}.Plan(WithBlockCaller(t.Context(), BlockCaller{Gates: map[string]string{"approval": "approval", "managers": "approval"}}),
		block.Change{Kind: block.KindLadder, Edit: &block.Edit{Values: stepMap.Values()}})
	if len(sp.Refusals) == 0 {
		t.Fatal("a second gate of one kind on a step: want a refusal, got none")
	}
	got = append(got, fieldCase{Name: "a second gate of one kind on a step", Form: "gatedialog", Input: map[string]any{"kind": "window"}, Code: string(sp.Refusals[0].Code), Path: sp.Refusals[0].Path, Message: sp.Refusals[0].Message})
	// a Fix of a dependency's range, by the service's own lifecycle plan of the next version
	pay := "pactoVersion: \"2.6\"\nservice:\n  name: pay\n  version: 1.0.0\n  owner: {team: billing}\ndependencies:\n  - name: invoices\n    ref: oci://" + rev.registry + "/invoices\n    compatibility: \"^0.3.0\"\n"
	rev.pushBundle(t, rev.registry+"/pay", "1.0.0", pay, rev.vendor)
	fp, _ := rev.svc.BlockKernel().PlanChange(rev.ctx(t, nil), block.Change{Kind: block.KindService, Name: "pay", Registry: rev.registry, Edit: &block.Edit{Set: map[string]any{"dependencies.invoices.compatibility": "not a range"}}})
	if len(fp.Refusals) == 0 {
		t.Fatal("a range that is no range: want a refusal, got none")
	}
	got = append(got, fieldCase{Name: "a range that is no semver range", Form: "fix", Input: map[string]any{"to": "not a range"}, Code: string(fp.Refusals[0].Code), Path: fp.Refusals[0].Path, Message: fp.Refusals[0].Message})
	// a published service's edit that sets a domain beside a responsible person, by the service planner (the owner form
	// sets service.owner.dri, which only the contract's next version sets); a first offering with no owner, by the
	// offering planner's plan of a wrapped draft; a chart reference, by the chart rule POST /api/field-check serves
	kernelCase := func(name, form string, input map[string]any, c block.Change) fieldCase {
		_, err := rev.svc.BlockKernel().PlanChange(rev.ctx(t, nil), c)
		r, ok := refusal.As(err)
		if !ok {
			t.Fatalf("%s: want a refusal, got %v", name, err)
		}
		return fieldCase{Name: name, Form: form, Input: input, Code: string(r.Code), Path: r.Path, Message: r.Message}
	}
	firstOffering := objectsWrapChange(2)
	firstOffering.Owner = ""
	got = append(got,
		kernelCase("a domain and a responsible person in one change", "owner", map[string]any{"domain": "billing", "dri": "ana@acme.example"},
			block.Change{Kind: block.KindService, Name: "invoices", Registry: rev.registry, Edit: &block.Edit{Set: map[string]any{"domain": "billing", "service.owner.dri": "ana@acme.example"}}}),
		kernelCase("a first offering with no owner", "create", map[string]any{"owner": ""}, firstOffering),
		ruleCase(t, "a chart reference Pacto cannot read", "chart", map[string]any{"ref": "not a chart"}, validation.RuleChartRef, "ownRef", "the chart", "not a chart"),
		ruleCase(t, "a chart reference with no version", "chart", map[string]any{"ref": "bitnami/redis"}, validation.RuleChartRef, "ownRef", "the chart", "bitnami/redis"),
	)
	checkFieldCases(t, got)
}

// checkFieldCases holds the cases to the sentence rule and to the committed
// file the dashboard's parity test reads.
func checkFieldCases(t *testing.T, got []fieldCase) {
	// maintainer decision 2: every message a form shows at a field is a sentence, a capital letter first and a full stop
	// last, the rule the field rules hold to (validation TestFieldMessagesAreSentences)
	for _, c := range got {
		if !isFieldSentence(c.Message) {
			t.Errorf("%s (%s at %s): %q is no sentence: reword it where it is built", c.Name, c.Form, c.Path, c.Message)
		}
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

// isFieldSentence is m as a field shows it: a capital letter first and a
// full stop last.
func isFieldSentence(m string) bool {
	r, _ := utf8.DecodeRuneInString(m)
	return unicode.IsUpper(r) && strings.HasSuffix(m, ".")
}

// scaleCase is a Scale override past a replica bound, by the delivery plan
// the dialog asks.
func scaleCase(t *testing.T, now time.Time, name string, replicas int32, room *int) fieldCase {
	spec := delivery.OperationSpec{Type: delivery.TypeScaleOverride, Reason: "the sale tonight", Params: delivery.Params{Replicas: &replicas, ExpiresAt: now.Add(4 * time.Hour).Format(time.RFC3339)}}
	p := delivery.PlanFor(t.Context(), delivery.PlanInput{Spec: spec, Class: delivery.ClassHuman, Now: now, ReplicaMax: room})
	if p.Predicted != delivery.PredictRejected || len(p.Conflicts) != 1 {
		t.Fatalf("%s: want one conflict, got %+v", name, p)
	}
	r := delivery.PlanRefusals(p)[0] // the served refusal (R15-fields)
	return fieldCase{Name: name, Form: "scale", Input: map[string]any{"replicas": replicas, "max": room}, Code: string(r.Code), Path: r.Path, Message: r.Message}
}

// ruleCase is a form whose own write plans nothing, by the field rule the
// write applies (POST /api/field-check serves validation.CheckField).
func ruleCase(t *testing.T, name, form string, input map[string]any, r validation.FieldRule, path, what, value string, held ...string) fieldCase {
	rs := validation.CheckField(r, path, what, value, held...)
	if len(rs) != 1 {
		t.Fatalf("%s: want one refusal, got %+v", name, rs)
	}
	return fieldCase{Name: name, Form: form, Input: input, Code: string(rs[0].Code), Path: rs[0].Path, Message: rs[0].Message}
}

// exceptionCase is a vulnerability exception, by its own check, the one its
// plan runs (pacto block plan --accept-vulnerability).
func exceptionCase(t *testing.T, now time.Time, name string, input map[string]any, v delivery.AcceptedVulnerability) fieldCase {
	r, ok := refusal.As(checkException(v, now))
	if !ok {
		t.Fatalf("%s: want a refusal", name)
	}
	return fieldCase{Name: name, Form: "exception", Input: input, Code: string(r.Code), Path: r.Path, Message: r.Message}
}

// freezeCase is a Freeze's reason, by the delivery plan the dialog's field
// check asks.
func freezeCase(t *testing.T, now time.Time, name, reason string) fieldCase {
	spec := delivery.OperationSpec{Type: delivery.TypeFreeze, Reason: reason}
	p := delivery.PlanFor(t.Context(), delivery.PlanInput{Spec: spec, Class: delivery.ClassHuman, Now: now})
	if p.Predicted != delivery.PredictRejected || len(p.Conflicts) != 1 {
		t.Fatalf("%s: want one conflict, got %+v", name, p)
	}
	r := delivery.PlanRefusals(p)[0] // the served refusal (R15-fields)
	return fieldCase{Name: name, Form: "freeze", Input: map[string]any{"reason": reason}, Code: string(r.Code), Path: r.Path, Message: r.Message}
}

// restoreMoment is the restore gate's verdict on a point in time the box's
// recovery record cannot return to (pacto.restore Fail, its message naming
// pointInTime first), as the day-2 dialog's field check plans it.
func restoreMoment(t *testing.T, name, at string) fieldCase {
	t.Helper()
	const schema = `{"type":"object","x-pacto-restore":["pointInTime","snapshot"],"properties":{"class":{"type":"string","x-pacto-tier":"contract"}}}`
	doc, _ := jsonschema.UnmarshalJSON(strings.NewReader(schema))
	c := jsonschema.NewCompiler()
	_ = c.AddResource("mem:///schema.json", doc)
	compiled, _ := c.Compile("mem:///schema.json")
	off := &contract.Contract{Service: contract.Service{Name: "postgresql", Version: "1.0.0", Offering: "postgresql"}, State: &contract.State{Type: contract.StateStateful}}
	fsys := fstest.MapFS{"configuration/schema.json": {Data: []byte(schema)}}
	const digest = "sha256:3333333333333333333333333333333333333333333333333333333333333333"
	ref := validation.ResolvedConfigRef{Name: "database", Ref: "oci://reg.example/offerings/postgresql@" + digest, Provider: off, Offering: off, OfferingFS: fsys, ProviderFS: fsys, SchemaPath: "configuration/schema.json", Schema: compiled}
	b := &contract.Bundle{Contract: &contract.Contract{PactoVersion: "2.6", Service: contract.Service{Name: "invoices", Version: "0.3.0", Owner: contract.Owner{Team: "team-invoices"}},
		Configurations: []contract.Configuration{{Name: "database", Ref: ref.Ref, Values: map[string]any{"class": "small"}}}}}
	to := delivery.Revision{Digest: digest, ContractRef: "oci://reg.example/pactos/invoices@" + digest, Bundle: b, ConfigRefs: validation.ConfigRefs{"database": ref}}
	r := delivery.RestoreParams{Configuration: "database", PointInTime: at}
	in := delivery.PlanInput{
		Spec:  delivery.OperationSpec{Type: delivery.TypeRestore, Stage: "invoices-staging", Facet: delivery.FacetRestore, Params: delivery.Params{To: to.ContractRef, Restore: &r}, Actor: delivery.Actor{User: "ana"}},
		Stage: delivery.StageSpec{Service: delivery.ServiceRef{Name: "invoices"}, Environment: "staging", ApplyRef: delivery.ApplyRef{Name: "invoices"}}, Status: delivery.StageStatus{Level: delivery.LevelAutonomous},
		Namespace: "team-billing", To: to, Class: delivery.ClassHuman, Running: to.ContractRef, RestoreTarget: &delivery.NamespaceView{Exists: true},
		Backups: &delivery.BackupInventory{Logs: []fleet.ContinuousLog{{Name: "invoices-database-staging", Days: 7, Since: "2026-12-18T04:00:00Z"}}},
		Now:     time.Date(2026, 12, 18, 8, 0, 0, 0, time.UTC),
	}
	p := delivery.PlanFor(t.Context(), in)
	for _, v := range p.Verdicts {
		if v.Gate == delivery.GateRestore && v.Result == delivery.Fail {
			for _, r := range delivery.PlanRefusals(p) { // the served refusal of that verdict (R15-fields)
				if r.Path == "pointInTime" && strings.Contains(v.Message, strings.TrimSuffix(r.Message, ".")) {
					return fieldCase{Name: name, Form: "pitr", Input: map[string]any{"pitr": at}, Code: string(r.Code), Path: r.Path, Message: r.Message}
				}
			}
		}
	}
	t.Fatalf("%s: the restore gate admitted %s", name, at)
	return fieldCase{}
}
