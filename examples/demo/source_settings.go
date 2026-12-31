package main

import (
	"context"
	"encoding/json"
	"maps"
	"slices"
	"strings"

	"gopkg.in/yaml.v3"

	"github.com/trianalab/pacto/v5/pkg/block"
	"github.com/trianalab/pacto/v5/pkg/contract"
	"github.com/trianalab/pacto/v5/pkg/dashboard"
	"github.com/trianalab/pacto/v5/pkg/delivery"
	"github.com/trianalab/pacto/v5/pkg/fleet"
	"github.com/trianalab/pacto/v5/pkg/oci"
	"github.com/trianalab/pacto/v5/pkg/refusal"
)

// The demo installation's settings history (511-S9): three signed settings
// declarations, newest first, as GET /api/block/list?kind=settings answers
// them on a real installation (pacto-settings:settings-<n>). Version 1 is
// what the install wrote, version 2 turned break-glass on and version 3
// widened the operator to two replicas. The history lives in the tab's
// block registry: nothing here is a published demo bundle. Its level and
// registry are what the installation detection reads (detected.json).

var demoSettingsDocs = []string{
	"profile: govern\nscope: cluster\nregistry: ghcr.io/acme\nreplicaCount: 2\nleaderElection:\n  enabled: true\n" +
		"dashboard:\n  auth:\n    oidc:\n      issuerURL: https://login.northwind.example/realms/production-engineering/protocol/openid-connect\n  mcp:\n    enabled: true\n  backstage:\n    url: https://backstage.northwind.example\n" +
		"delivery:\n  enabled: true\n  environments:\n    enabled: true\n  breakGlass:\n    enabled: true\n    windowMinutes: 60\n  admissionPolicies:\n    enabled: true\n" +
		"  gates:\n    providers:\n    - {name: security-scan, type: http, url: 'https://scan.acme.example/verdict'}\n" +
		"sources:\n  allowedHosts: ['*.acme.example']\n" +
		"crossplane:\n  offerings:\n    enabled: true\n" + demoApprovers,
	"profile: govern\nscope: cluster\nregistry: ghcr.io/acme\nreplicaCount: 1\nleaderElection:\n  enabled: true\n" +
		"dashboard:\n  auth:\n    oidc:\n      issuerURL: https://login.northwind.example/realms/production-engineering/protocol/openid-connect\n  mcp:\n    enabled: true\n  backstage:\n    url: https://backstage.northwind.example\n" +
		"delivery:\n  enabled: true\n  environments:\n    enabled: true\n  breakGlass:\n    enabled: true\n    windowMinutes: 60\n  admissionPolicies:\n    enabled: true\n" +
		"crossplane:\n  offerings:\n    enabled: true\n" + demoApprovers,
	"profile: govern\nscope: cluster\nregistry: ghcr.io/acme\nreplicaCount: 1\nleaderElection:\n  enabled: true\n" +
		"dashboard:\n  auth:\n    oidc:\n      issuerURL: https://login.northwind.example/realms/production-engineering/protocol/openid-connect\n  mcp:\n    enabled: true\n" +
		"delivery:\n  enabled: true\n  environments:\n    enabled: true\n  admissionPolicies:\n    enabled: true\n" +
		"crossplane:\n  offerings:\n    enabled: true\n" + demoApprovers,
}

// demoApprovers are the installation's default approvers, as the install wrote
// them: the people who may set a service owner before any team is declared.
const demoApprovers = "declare:\n  defaultApprovers:\n    bootstrap:\n" +
	"    - {name: alice, issuer: https://login.northwind.example/realms/production-engineering/protocol/openid-connect, subject: '^alice@example\\.com$'}\n" +
	"    - {name: carol, issuer: https://login.northwind.example/realms/production-engineering/protocol/openid-connect, subject: '^carol@example\\.com$'}\n"

var demoSettingsSigners = []string{"oidc:alice@example.com", "oidc:carol@example.com", "helm install (platform-ci)"}

// demoSettingsHistory is the history, newest first.
func demoSettingsHistory() []block.Block {
	out := make([]block.Block, len(demoSettingsDocs))
	for i, doc := range demoSettingsDocs {
		tag := delivery.SettingsTagPrefix + string(rune('0'+len(demoSettingsDocs)-i))
		out[i] = block.Block{Ref: block.Ref{Repo: demoProducerRegistry + "/" + oci.SettingsRepository, Version: tag, Digest: makerDigest("settings " + tag)},
			Kind: block.KindSettings, Name: oci.SettingsRepository, Version: tag, Files: map[string][]byte{"settings.yaml": []byte(doc)},
			Provenance: block.Provenance{Signer: demoSettingsSigners[i]}}
	}
	return out
}

// demoAgentAccess is the installation's agent access (511-S9): one signed
// document per set of agent identities, as GET /api/block/list?kind=agent-access
// answers them. Settings lists each with its Revoke, which plans the
// document's removal through the kernel.
func demoAgentAccess() []block.Block {
	if smallWorld {
		return nil // the small team grants no agent access
	}
	docs := []struct{ name, doc string }{
		{"read-only", "identities: [agent:claude@example.com, agent:copilot@example.com]\ntools: [pacto_block_list, pacto_block_get, pacto_fleet_search]\nnamespaces: [\"*\"]\n"},
		{"authoring", "identities: [agent:claude@example.com]\ntools: [pacto_block_list, pacto_block_get, pacto_block_plan, pacto_fleet_search]\nnamespaces: [payments]\n"},
	}
	out := make([]block.Block, len(docs))
	for i, d := range docs {
		tag := d.name + "-1"
		out[i] = block.Block{Ref: block.Ref{Repo: demoProducerRegistry + "/" + oci.AgentAccessRepository, Version: tag, Digest: makerDigest("agent-access " + tag)},
			Kind: block.KindAgentAccess, Name: d.name, Version: tag, Files: map[string][]byte{"agent-access.yaml": []byte(d.doc)},
			Provenance: block.Provenance{Signer: "oidc:alice@example.com"}}
	}
	return out
}

// demoPlatformMap is the installation's published platform map (ladder
// document platform-map), as GET /api/block/list?kind=ladder answers it: the
// offerings each environment of the Stages offers, which the Build map counts
// on its stations. An environment it does not list stays unknown there.
func demoPlatformMap() block.Block {
	if smallWorld {
		return smallPlatformMap()
	}
	return block.Block{Ref: block.Ref{Repo: demoProducerRegistry + "/" + oci.LadderRepository, Version: demoPlatformMapTag, Digest: makerDigest("ladder " + demoPlatformMapTag)},
		Kind: block.KindLadder, Name: "platform-map", Version: demoPlatformMapTag, Files: map[string][]byte{"ladder.yaml": []byte(demoPlatformMapDoc)},
		Provenance: block.Provenance{Signer: "oidc:alice@example.com"}}
}

// demoPlatformMapFacts is the platform map the tab's kernel reads, so a gate
// it places on a step is in use there (BlockInUse) as an installation's is.
func demoPlatformMapFacts() *block.PlatformMap {
	if smallWorld {
		m, _ := smallLadder() // embedded: it decodes (TestDemoSmallFleet)
		return m
	}
	var v map[string]any
	_ = yaml.Unmarshal([]byte(demoPlatformMapDoc), &v) // the demo's own document decodes
	m, _ := block.ParsePlatformMap(v)
	return &m
}

// demoPlatformMapTag is version 4: version 3 named no progressive gate block.
const demoPlatformMapTag = delivery.LadderTagPrefix + "4"

// demoCatalogBlocks are the catalogs the installation imported as catalog
// blocks: acme-platform, the catalog postgresql-ha was imported from, and
// the starter catalog every starter offering names as its import (round 3
// W40: Share a catalog lists both, so Where your platform lives and Share
// name the same catalogs other pages say offerings came from).
func demoCatalogBlocks() []block.Block {
	cat := func(name, ref, identity string) block.Block {
		tag := name + "-1"
		doc := "name: " + name + "\nref: " + ref + "\nidentity: " + identity + "\nissuer: https://token.actions.githubusercontent.com\n"
		return block.Block{Ref: block.Ref{Repo: demoProducerRegistry + "/" + oci.CatalogsRepository, Version: tag, Digest: makerDigest("catalog " + tag)},
			Kind: block.KindCatalog, Name: name, Version: tag, Files: map[string][]byte{"catalog.yaml": []byte(doc)},
			Provenance: block.Provenance{Signer: "oidc:alice@example.com"}}
	}
	starterBlock := cat(starterCatalog, "ghcr.io/trianalab/pacto/starter-catalog:"+selfVersion, "https://github.com/trianalab/pacto/.github/workflows/release.yml@refs/heads/main")
	if smallWorld {
		return []block.Block{starterBlock} // the small team imported the starter catalog alone
	}
	return []block.Block{
		cat(demoImportCatalog, "registry.acme-platform.example/catalogs/platform:1.4.0", "https://github.com/acme-platform/catalog/.github/workflows/release.yml@refs/heads/main"),
		starterBlock,
	}
}

// demoRolloutTag is the rollout gate block's version.
const demoRolloutTag = "rollout-1"

// demoGateBlocks are the gate blocks the platform map names that are
// published as blocks: rollout, a progressive gate on test → prod that moves
// a promote in three waves of 10%, 50% and every Stage, ten minutes apart,
// and holds it while less than 20% of the error budget remains. The Delivery
// map draws it as the waves gate the map sets, which Edit gate and Remove
// gate change.
// The approval gate block person asks a person of team payments-leads
// (gateApprovers).
func demoGateBlocks() []block.Block {
	if smallWorld {
		return smallGateBlocks()
	}
	doc := "type: progressive\nwaves: 3\nsizes: [\"10%\", \"50%\"]\nwait: 10m\nbudget: 20\n"
	gate := func(name, tag, doc string) block.Block {
		return block.Block{Ref: block.Ref{Repo: demoProducerRegistry + "/" + oci.GatesRepository, Version: tag, Digest: makerDigest("gate " + tag)},
			Kind: block.KindPolicy, Name: name, Version: tag, Files: map[string][]byte{"policy.yaml": []byte(doc)},
			Provenance: block.Provenance{Signer: "oidc:alice@example.com"}}
	}
	return []block.Block{gate("rollout", demoRolloutTag, doc), gate("person", demoApprovalTag, "type: approval\napprovers: [\""+contract.Owner{Team: gateApprovers}.KeyString()+"\"]\n")}
}

// gateApprovers is the team the approval gate block person asks.
const gateApprovers = "payments-leads"

// demoApprovalTag is the approval gate block's version.
const demoApprovalTag = "person-1"

// demoPlatformMapDoc is the enterprise platform map. Test and prod serve
// every canonical interface as the starter ladder does (starterInterfaces),
// so a golden path resolves its offerings by the one resolver in every demo
// fleet (cold test W8: worker-queue bundled messaging, agent-service
// nothing); the platform's own Redis serves cache, the one Redis answer: a
// service that uses Redis asks for cache.
var demoPlatformMapDoc = strings.NewReplacer("OFFERINGS", starterOfferings(demoOwnOfferings), "INTERFACES", starterInterfaces(demoOwnInterfaces)).Replace(demoPlatformMapBase)

// demoOwnOfferings and demoOwnInterfaces are what the platform offers of
// its own in test and prod, before the starter ladder's.
var (
	demoOwnOfferings  = []string{"postgresql", "redis", "messaging", "objectstore"}
	demoOwnInterfaces = map[string]string{"postgresql": "postgresql", "cache": "redis"}
)

// starterLadderEnv is the first environment of the starter ladder.
func starterLadderEnv() block.MapEnvironment {
	m, _ := smallLadder() // embedded: it decodes (TestDemoSmallFleet)
	return m.Environments[0]
}

// starterOfferings is own, then every offering the starter ladder makes
// available that own does not name, as a flow list.
func starterOfferings(own []string) string {
	out := slices.Clone(own)
	for _, o := range starterLadderEnv().Offerings {
		if !slices.Contains(out, o) {
			out = append(out, o)
		}
	}
	return "[" + strings.Join(out, ", ") + "]"
}

// starterInterfaces is the starter ladder's interfaces with own's in their
// place, as a flow map in key order.
func starterInterfaces(own map[string]string) string {
	m := maps.Clone(starterLadderEnv().Interfaces)
	maps.Copy(m, own)
	var kv []string
	for _, k := range slices.Sorted(maps.Keys(m)) {
		kv = append(kv, k+": "+m[k])
	}
	return "{" + strings.Join(kv, ", ") + "}"
}

const demoPlatformMapBase = `environments:
- name: test
  offerings: OFFERINGS
  interfaces: INTERFACES
- name: prod
  upstreams: [test, staging]
  offerings: OFFERINGS
  interfaces: INTERFACES
- name: prod-eu
  upstreams: [test]
  offerings: [postgresql, messaging]
- name: prod-us
  upstreams: [prod-eu]
  offerings: [postgresql]
- name: staging
  offerings: [redis]
ladders:
- name: main
  path: [test, prod]
  gates:
    test>prod: [check, impact, readiness, vuln, person, rollout]
- name: eu
  path: [test, prod-eu]
- name: eu-us
  path: [test, prod-eu, prod-us]
- name: edge
  path: [staging, prod]
assignments:
- ladder: main
  default: true
- ladder: eu
  domain: loyalty
- ladder: eu-us
  team: growth-team
- ladder: edge
  label: tier=edge
`

// demoDocumentNoPublish is why the tab publishes no settings or agent access
// for an agent: an agent's draft needs a person to sign it, and nobody signs
// in the demo.
const demoDocumentNoPublish = "the demo publishes the installation's own documents only with a person's signature, and nobody signs in the demo"

// demoDocumentPlanner plans one of the installation's own documents in the
// tab (settings, agent access) as a real installation does: the document's
// own checks, the keys it changes against the newest one in the tab's
// history and those only a person changes (SettingNeedsPerson); a removal
// the kernel lets through plans the empty declaration. The tab signs nothing.
// tab holds what a person published in the tab, the newest of each name.
type demoDocumentPlanner struct {
	kind block.Kind
	tab  *tabPublished
	q    func() *fleet.Query // the tab's fleet, who follows a ladder (the ladder planner's)
}

// demoDocDetail is the plan detail the dashboard reads by its JSON shape.
type demoDocDetail struct {
	Changed     []string `json:"changed"`
	NeedsPerson []string `json:"needsPerson,omitempty"`
}

func (p demoDocumentPlanner) Plan(ctx context.Context, c block.Change) (block.Plan, error) {
	if c.Action == block.ActionDelete || c.Action == block.ActionRetire {
		return block.Plan{Name: c.Name, IntentDigest: digestOf("removed " + string(p.kind) + "/" + c.Name), Detail: demoDocDetail{Changed: []string{}}}, nil
	}
	if c.Edit == nil || c.Edit.Values == nil {
		return block.Plan{}, block.DocumentRefused(refusal.ArgumentInvalid, "values", p.kind, c.Registry, block.A(p.kind)+" plan takes its whole document as values, nothing else")
	}
	doc := block.DocumentOf(p.kind)
	changed := block.ChangedKeys(p.was(c.Name), c.Edit.Values)
	who := block.Covered(block.SensitiveKeys(doc), changed)
	decl, _ := yaml.Marshal(c.Edit.Values) // decoded values always marshal
	out := block.Plan{Name: c.Name, Declarations: decl, IntentDigest: digestOf(string(p.kind) + "\n" + string(decl)),
		Refusals: block.CheckDocument(ctx, doc, c.Edit.Values), Detail: demoDocDetail{Changed: changed, NeedsPerson: who}}
	if len(who) > 0 {
		out.NeedsPerson = []refusal.Code{refusal.SettingNeedsPerson}
	}
	// the names a field gives are resolved against the installation's Settings, the one reference check (R15-09)
	out.Refusals = append(out.Refusals, block.CheckReferences(doc, c.Edit.Values, func() (map[string]any, string) { return demoSettingsNow(), "" })...)
	if p.kind == block.KindLadder {
		// the map checks the installation's ladder planner runs once the shape is accepted
		if m, err := block.ParsePlatformMap(c.Edit.Values); err == nil && len(out.Refusals) == 0 {
			out.Refusals = m.Check()
		}
		out.Refusals = append(out.Refusals, demoEnvironmentsUsed(p.was(c.Name), c.Edit.Values)...)
		out.Refusals = append(out.Refusals, demoLaddersUsed(p.was(c.Name), c.Edit.Values, p.q)...)
	}
	return out, nil
}

// demoEnvironmentsUsed is the installation's EnvironmentInUse for the tab: an
// environment of the published platform map that the next one drops while
// it still offers something, which the tab counts as used there (an
// installation asks who requests each offering in it).
func demoEnvironmentsUsed(was, next map[string]any) []refusal.Refusal {
	w, _ := block.ParsePlatformMap(was)
	n, _ := block.ParsePlatformMap(next)
	var out []refusal.Refusal
	for _, e := range w.Environments {
		if len(e.Offerings) == 0 || slices.ContainsFunc(n.Environments, func(x block.MapEnvironment) bool { return x.Name == e.Name }) {
			continue
		}
		out = append(out, *refusal.New(refusal.EnvironmentInUse, "environments."+e.Name,
			"The environment "+e.Name+" offers "+strings.Join(e.Offerings, ", ")+": move what requests them there first"))
	}
	return out
}

// demoLaddersUsed is the installation's LadderInUse for the tab: a ladder of
// the published platform map that the next one drops while a service of the
// tab's fleet still follows it (fleet.LadderFollowers, as the installation's
// ladder planner reads it).
func demoLaddersUsed(was, next map[string]any, q func() *fleet.Query) []refusal.Refusal {
	if q == nil {
		return nil
	}
	w, _ := block.ParsePlatformMap(was)
	n, _ := block.ParsePlatformMap(next)
	var out []refusal.Refusal
	for _, l := range w.Ladders {
		if slices.ContainsFunc(n.Ladders, func(x block.MapLadder) bool { return x.Name == l.Name }) {
			continue
		}
		if uses := fleet.LadderFollowers(w, q().SnapshotForSerialization(), l.Name); len(uses) > 0 {
			out = append(out, *refusal.New(refusal.LadderInUse, "ladders."+l.Name, "ladder "+l.Name+" is followed by "+block.Places(uses)+": assign them another ladder first"))
		}
	}
	return out
}

// demoSettingsNow is the demo installation's newest settings declaration,
// decoded as a plan reads it: the one source of its gate providers and its
// allowed source hosts.
func demoSettingsNow() map[string]any { return demoDocumentPlanner{kind: block.KindSettings}.was("") }

// was is the newest document of the kind named name in the tab's history.
func (p demoDocumentPlanner) was(name string) map[string]any {
	var out map[string]any
	for _, b := range append(p.tab.newest(), append(append(append(append(demoSettingsHistory(), demoAgentAccess()...), demoGateBlocks()...), demoCatalogBlocks()...), demoPlatformMap())...) {
		if b.Kind == p.kind && (p.kind == block.KindSettings || b.Name == name) {
			// decoded as the values a plan carries (JSON numbers), so an unchanged number is not a change
			var doc map[string]any
			_ = yaml.Unmarshal(b.Files[string(p.kind)+".yaml"], &doc) // the demo's own documents decode
			raw, _ := json.Marshal(doc)
			_ = json.Unmarshal(raw, &out)
			return out
		}
	}
	return nil
}

// Publish writes nothing: the tab signs nothing.
func (demoDocumentPlanner) Publish(context.Context, block.Plan, block.Approval) (block.Ref, error) {
	return block.Ref{}, refusal.New(refusal.PersonSigningUnavailable, dashboard.RequestPath, demoDocumentNoPublish)
}
