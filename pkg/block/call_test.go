package block

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/trianalab/pacto/v5/pkg/refusal"
)

// TestCorrectedNextIsTheCallersOwnCall (unified audit V20): every refusal of
// the parameters family whose next step is still the catalog's generic one
// is given the caller's own call with the field it names set, on the CLI
// and over MCP; a document kind's message names its kind, never an
// offering; a refusal with a concrete next keeps it.
func TestCorrectedNextIsTheCallersOwnCall(t *testing.T) {
	c := Change{Kind: KindLadder, Name: "main", Registry: "reg.io/acme", Edit: &Edit{Set: map[string]any{"environments.prod.offerings": []any{"postgresql"}}}}
	for _, code := range refusal.CodesOf(refusal.FamilyParameters) {
		r := refusal.New(code, "values.ladders", "values.ladders is outside this offering's parameters")
		p := Plan{Refusals: []refusal.Refusal{*r}}
		corrected(c, &p, &p.Refusals[0])
		if got := p.Refusals[0]; !correctedNextHolds(code, got) {
			t.Errorf("%s: %+v", code, got)
		}
	}
	kept := refusal.New(refusal.ParameterRequired, "values.x", "x").WithCLI("pacto block get x --detail schema")
	p := Plan{Refusals: []refusal.Refusal{*kept}}
	corrected(c, &p, nil)
	if p.Refusals[0].CLI != "pacto block get x --detail schema" {
		t.Errorf("a concrete next was replaced: %+v", p.Refusals[0])
	}
}

// correctedNextHolds reports whether got, the corrected refusal of code, is
// the caller's own call for it.
func correctedNextHolds(code refusal.Code, got refusal.Refusal) bool {
	switch code {
	case refusal.ParameterNotDeclared:
		// a field the block does not declare is removed from the call,
		// never set again (unified audit R4-37)
		return got.Corrected && !strings.Contains(got.CLI, "ladders") && !strings.Contains(got.MCP, `"ladders"`)
	case refusal.SchemaFileMissing:
		// the package lacks the schema, so no value fixes it: the next
		// step reads what the block takes (unified audit R16-13)
		return got.CLI == "pacto block get ladder/main --detail input_schema"
	case refusal.ParameterSensitive:
		// a literal on a sensitive field reads a Secret reference the
		// person names, never the literal nor <redacted> (R12-34)
		return got.Corrected && strings.Contains(got.MCP, `"ladders":{"secretKeyRef":{"key":"<key in the Secret>","name":"<Secret name>"}}`) && !strings.Contains(got.CLI+got.MCP, refusal.Redacted)
	}
	return strings.HasPrefix(got.CLI, "pacto block plan ladder/main ") && strings.Contains(got.CLI, "--set 'ladders=<value>'") &&
		strings.Contains(got.MCP, `"ladders":"<value>"`) && !strings.Contains(got.Message, "offering")
}

// TestCorrectedCallFixesTheCallersOwnValue: a refused field inside a value
// the caller set is fixed in that value, never added as a second path, and
// a service edit's environments[i] is its add_environments[i].
func TestCorrectedCallFixesTheCallersOwnValue(t *testing.T) {
	c := Change{Kind: KindOffering, Name: "pg", Edit: &Edit{Set: map[string]any{"adapterValues.securityGroups": []any{"sg-1"}}}}
	if got := CallOf(c, map[string]any{"adapterValues.securityGroups.0": "<value>"}); !strings.Contains(got.CLI, `--set 'adapterValues.securityGroups=["<value>"]'`) || strings.Contains(got.CLI, "securityGroups.0") {
		t.Errorf("%s", got.CLI)
	}
	if c.Edit.Set["adapterValues.securityGroups"].([]any)[0] != "sg-1" {
		t.Error("the caller's change was changed")
	}
	svc := Change{Kind: KindService, Name: "pay", Edit: &Edit{Set: map[string]any{"add_environments": []any{map[string]any{"name": "pr-1", "offering": map[string]any{"ref": "x"}}}}}}
	if got := CallOf(svc, map[string]any{"environments[0].offering.values.class": "<value>"}); !strings.Contains(got.MCP, `"offering":{"ref":"x","values":{"class":"<value>"}}`) {
		t.Errorf("%s", got.MCP)
	}
}

// TestCallOfStart: every start reads as the --start flag pacto block plan
// takes and the start argument pacto_block_plan takes, references as
// strings, the skeleton as the language and without as repeated flags.
func TestCallOfStart(t *testing.T) {
	w := "deploy/api"
	ref := &Ref{Repo: "r/x", Version: "1.0.0"}
	for name, tc := range map[string]struct {
		start   Start
		cli     string
		mcpPart string
	}{
		"scratch":        {Start{Scratch: &Scratch{Dir: "svc"}, Skeleton: "go", Without: []string{"db", "queue"}}, "--start scratch:svc --language go --without db --without queue", `"language":"go","name":"n","start":{"scratch":{"dir":"svc"}}`},
		"scratch no dir": {Start{Scratch: &Scratch{}}, "--start scratch", `"start":{"scratch":{}}`},
		"workload":       {Start{Workload: &w}, "--start workload:deploy/api", `"start":{"workload":"deploy/api"}`},
		"inferred":       {Start{Inferred: ref}, "--start inferred:r/x:1.0.0", `"start":{"inferred":"r/x:1.0.0"}`},
		"golden path":    {Start{GoldenPath: ref, Variables: map[string]any{"a": 1}}, "--start golden-path:r/x:1.0.0", `"start":{"golden_path":"r/x:1.0.0"}`},
		"catalog":        {Start{Catalog: ref}, "--start catalog:r/x:1.0.0", `"start":{"catalog":"r/x:1.0.0"}`},
		"import":         {Start{Import: ref}, "--start import:r/x:1.0.0", `"start":{"import":"r/x:1.0.0"}`},
		"external":       {Start{External: &ExternalRef{Identity: "stripe", Offering: "payments"}}, "--start external:stripe --offering payments", `"start":{"external":{"identity":"stripe","offering":"payments"}}`},
		"upgrade origin": {Start{UpgradeOrigin: ref}, "--start upgrade-origin:r/x:1.0.0", `"start":{"upgradeOrigin":"r/x:1.0.0"}`},
		"revision":       {Start{Revision: &Ref{Repo: "r/x", Digest: "sha256:1"}}, "--start revision:sha256:1", `"start":{"revision":"r/x@sha256:1"}`},
		"adopt live":     {Start{AdoptLive: true}, "--start adopt-live", `"start":{"adoptLive":true}`},
		"wrap":           {Start{Wrap: &WrapSource{Kind: "helm"}}, "--start 'wrap:<file>'", `"start":{"wrap":{"kind":"helm"}}`},
	} {
		s := tc.start
		got := CallOf(Change{Kind: KindService, Name: "n", Start: &s}, nil)
		if !strings.HasPrefix(got.CLI, "pacto block plan service/n "+tc.cli) || !strings.Contains(got.MCP, tc.mcpPart) || strings.Contains(got.MCP, "variables") {
			t.Errorf("%s: %+v", name, got)
		}
	}
	// A start that does not marshal is left out of the call, never a broken one.
	got := CallOf(Change{Kind: KindService, Name: "n", Start: &Start{GoldenPath: ref, Variables: map[string]any{"f": func() {}}}}, nil)
	if strings.Contains(got.MCP, "start") || !strings.Contains(got.CLI, "--start golden-path:r/x:1.0.0") {
		t.Errorf("an unmarshalable start: %+v", got)
	}
}

// TestCallOfEdit: every part of an edit reads as its flag and argument:
// the block, values, an environment's values, attaches, implements, the
// set paths and the resets (a reset alone still sends edit).
func TestCallOfEdit(t *testing.T) {
	c := Change{Kind: KindOffering, Name: "pg", Edit: &Edit{Block: &Ref{Repo: "r/pg", Version: "1.0.0"}, Values: map[string]any{"a": 1},
		Environments: map[string]map[string]any{"prod": {"x": 1}},
		Set:          map[string]any{AttachPath: []any{map[string]any{"attachable": "cert", "target": "route"}}, "implements": "r/i:1.0.0", "k": "v"},
		Reset:        []string{"old"}}}
	got := CallOf(c, nil)
	for _, want := range []string{"--block r/pg:1.0.0", `--values-json '{"a":1}'`, `--environment-values 'prod=<file of {"x":1}>'`, "--attach cert=route",
		"--implements r/i:1.0.0", "--set k=v", "--reset old"} {
		if !strings.Contains(got.CLI, want) {
			t.Errorf("CLI lacks %s: %s", want, got.CLI)
		}
	}
	for _, want := range []string{`"block":"r/pg:1.0.0"`, `"values":{"a":1}`, `"environments":{"prod":{"x":1}}`, `"reset":["old"]`, `"k":"v"`} {
		if !strings.Contains(got.MCP, want) {
			t.Errorf("MCP lacks %s: %s", want, got.MCP)
		}
	}
	if got := CallOf(Change{Kind: KindOffering, Name: "pg", Edit: &Edit{Reset: []string{"old"}}}, nil); !strings.Contains(got.MCP, `"edit":{"reset":["old"]}`) {
		t.Errorf("a reset alone: %s", got.MCP)
	}
}

// TestCallOfSetsEachPathWhereTheCallerGaveIt: owner, version and registry
// set the change's own fields; values.<field> its values (in place, the
// caller's own untouched); environments.<env>.<field> a declared
// environment's values; any other path the edit's set, inside the value
// that holds it when the path reaches into it, beside it when it does not.
func TestCallOfSetsEachPathWhereTheCallerGaveIt(t *testing.T) {
	got := CallOf(Change{Kind: KindService, Name: "pay"}, map[string]any{"--owner": "<team>", "version": "2.0.0", "registry": "r/acme"})
	if !strings.Contains(got.CLI, "--owner '<team>' --version 2.0.0 --registry r/acme") || !strings.Contains(got.MCP, `"owner":"<team>"`) {
		t.Errorf("change fields: %+v", got)
	}
	if got := CallOf(Change{Kind: KindOffering, Name: "pg"}, map[string]any{"values.a.b": 1}); !strings.Contains(got.CLI, `--values-json '{"a":{"b":1}}'`) {
		t.Errorf("new values: %s", got.CLI)
	}
	own := map[string]any{"a": map[string]any{"c": 2}}
	if got := CallOf(Change{Kind: KindOffering, Name: "pg", Edit: &Edit{Values: own}}, map[string]any{"values.a.b": 1}); !strings.Contains(got.CLI, `--values-json '{"a":{"b":1,"c":2}}'`) ||
		len(own["a"].(map[string]any)) != 1 {
		t.Errorf("nested values: %s %v", got.CLI, own)
	}
	envs := Change{Kind: KindOffering, Name: "pg", Edit: &Edit{Environments: map[string]map[string]any{"prod": {"x": 1}}}}
	if got := CallOf(envs, map[string]any{"environments.prod.y": 2, "environments.dev.y": 3}); !strings.Contains(got.MCP, `"environments":{"prod":{"x":1,"y":2}}`) ||
		!strings.Contains(got.MCP, `"environments.dev.y":3`) || len(envs.Edit.Environments["prod"]) != 1 {
		t.Errorf("environment values: %s", got.MCP)
	}
	held := Change{Kind: KindOffering, Name: "pg", Edit: &Edit{Set: map[string]any{"list": []any{"x"}, "obj": map[string]any{"m": []any{}}, "s": "text", "n": map[string]any{}}}}
	got = CallOf(held, map[string]any{"list.5": "a", "obj.m.0": "b", "s.t": "c", "n.p.q": "d"})
	for _, want := range []string{`"list.5":"a"`, `"obj.m.0":"b"`, `"s.t":"c"`, `"n":{"p":{"q":"d"}}`, `"list":["x"]`} {
		if !strings.Contains(got.MCP, want) {
			t.Errorf("MCP lacks %s: %s", want, got.MCP)
		}
	}
}

// TestCorrectedNamesTheAdapterSchemaAndEveryMissingField: a refused
// adapter value names the bound adapter's schema, and one answer sets every
// field refused with the same code, naming the others.
func TestCorrectedNamesTheAdapterSchemaAndEveryMissingField(t *testing.T) {
	c := Change{Kind: KindOffering, Name: "pg", Edit: &Edit{Set: map[string]any{"adapter": "r/adapter:1.0.0"}}}
	p := Plan{Refusals: []refusal.Refusal{*refusal.New(refusal.ParameterRequired, "adapterValues.region", "region is required"),
		*refusal.New(refusal.ParameterRequired, "adapterValues.zone", "zone is required")}}
	corrected(c, &p, nil)
	got := p.Refusals[0]
	if !strings.Contains(got.Message, "pacto block get r/adapter:1.0.0 --detail schema") || !strings.Contains(got.Message, "; also adapterValues.zone") ||
		!strings.Contains(got.MCP, `"adapterValues.region":"<value>"`) || !strings.Contains(got.MCP, `"adapterValues.zone":"<value>"`) {
		t.Errorf("%+v", got)
	}
}

// TestShellQuote: a plain value stays as typed; anything a shell reads is
// one single-quoted word.
func TestShellQuote(t *testing.T) {
	for in, want := range map[string]string{"trust.yaml": "trust.yaml", "": "''", "a b": "'a b'", "it's": `'it'\''s'`} {
		if got := ShellQuote(in); got != want {
			t.Errorf("ShellQuote(%q) = %q, want %q", in, got, want)
		}
	}
}

// TestCorrectedCallEchoesNoCredential (unified audit R4-15, RC61): the
// corrected call of a ParameterRequired a service edit's configuration
// refused sets the missing field inside the caller's add_configuration_refs
// entry, never as a top-level key, and repeats no credential the caller
// passed: a shaped one, one in an entry named for a credential, nor a
// literal on a secret-typed field, which reads as a Secret reference.
func TestCorrectedCallEchoesNoCredential(t *testing.T) {
	c := Change{Kind: KindService, Name: "payments-webhooks", Edit: &Edit{Set: map[string]any{"add_configuration_refs": []any{map[string]any{
		"name": "secrets", "ref": "secrets-store", "values": map[string]any{
			"entries": []any{map[string]any{"name": "STRIPE_KEY", "value": "sk_live_abcdef123456"}, map[string]any{"name": "DB_PASSWORD", "value": "hunter2unshaped"}},
			"apiKey":  "literal-on-writeonly",
		}}}}}}
	req := refusal.New(refusal.ParameterRequired, "configurations[secrets].values.entries.0.remoteRef", "entries.0.remoteRef is required").
		WithCLI("set the parameter the path names; pacto fleet get secrets-store lists the parameters")
	sens := refusal.New(refusal.ParameterSensitive, "configurations[secrets].values.apiKey", "apiKey is a credential")
	p := Plan{Refusals: []refusal.Refusal{*req, *sens}}
	corrected(c, &p, &p.Refusals[0])
	got := p.Refusals[0]
	if !got.Corrected || strings.Contains(got.MCP, `"configurations[secrets]`) || !strings.Contains(got.MCP, `"remoteRef":"<value>"`) {
		t.Fatalf("not corrected inside the entry: %+v", got)
	}
	// the refused key reads the Secret reference the person names, never
	// the literal (R5-35, R12-34)
	if !strings.Contains(got.MCP, `"apiKey":{"secretKeyRef":{"key":"<key in the Secret>","name":"<Secret name>"}}`) || !strings.Contains(got.Message, "ask the person which Secret holds configurations[secrets].values.apiKey") {
		t.Errorf("a secret-typed literal's key is not a Secret reference: %+v", got)
	}
	for _, s := range []string{"sk_live_abcdef123456", "hunter2unshaped", "literal-on-writeonly"} {
		if strings.Contains(got.MCP+got.CLI+got.Text()+got.MCPText(), s) {
			t.Errorf("echoes %s: %+v", s, got)
		}
	}
}

// TestNoNoteEchoesACredential (RC61, property X1): every info code's note,
// read as every surface reads it (Readable, JSON), echoes no credential.
func TestNoNoteEchoesACredential(t *testing.T) {
	for _, e := range refusal.Catalog() {
		if e.Family != refusal.FamilyInfo {
			continue
		}
		n := Readable(Note{Code: e.Code, Path: "values.password", Message: `x: {"password":"hunter2unshaped"} sk_live_abcdef123456`, Next: "pacto block plan service/x --set apiKey=plain-literal"})
		b, _ := json.Marshal(Note{Code: e.Code, Message: "token=plain-literal sk_live_abcdef123456"})
		out := n.Message + n.Next + n.Command + n.Person + string(b)
		for _, s := range []string{"sk_live_abcdef123456", "hunter2unshaped", "plain-literal"} {
			if strings.Contains(out, s) {
				t.Errorf("%s echoes %s: %s", e.Code, s, out)
			}
		}
	}
}

// TestUnreadableRegistryNextKeepsTheCall (unified audit R4-37): a plan
// refused RegistryUnreadable names the listing of the caller's own
// registry and kind on the CLI and over MCP alike, never the placeholder
// and never without the kind.
func TestUnreadableRegistryNextKeepsTheCall(t *testing.T) {
	c := Change{Kind: KindOffering, Name: "pg", Registry: "reg.io/acme"}
	r := refusal.New(refusal.RegistryUnreadable, "reg.io/acme/pg", "reading reg.io/acme/pg: dial refused")
	p := Plan{}
	corrected(c, &p, r)
	if !strings.HasPrefix(r.CLI, "pacto block list --registry reg.io/acme --kind offering") || !strings.HasPrefix(r.MCP, `pacto_block_list {"kind":"offering","registry":"reg.io/acme"}, which reads the registry: check its address`) ||
		strings.Contains(r.CLI+r.MCP, refusal.RegistryPlaceholder) {
		t.Fatalf("%+v", r)
	}
}

// TestCorrectedCallRenamesTheAddedEntry (unified audit R5-35): a name the
// contract already declares, refused at the entry the edit adds with the
// free name as closest, corrects to the caller's call with that entry
// renamed, the other entries and values kept.
func TestCorrectedCallRenamesTheAddedEntry(t *testing.T) {
	c := Change{Kind: KindService, Name: "orders", Registry: "reg.io/acme", Edit: &Edit{Set: map[string]any{"add_configuration_refs": []any{
		map[string]any{"name": "cache", "ref": "redis"}, map[string]any{"name": "db", "ref": "postgresql", "values": map[string]any{"size": "large"}}}}}}
	r := refusal.New(refusal.ArgumentInvalid, "add_configuration_refs[1].name", "the contract already declares db").WithClosest("db-2")
	p := Plan{}
	corrected(c, &p, r)
	if !r.Corrected || !strings.Contains(r.MCP, `{"name":"db-2","ref":"postgresql","values":{"size":"large"}}`) || !strings.Contains(r.MCP, `{"name":"cache","ref":"redis"}`) ||
		!strings.Contains(r.CLI, `"name":"db-2"`) || strings.Contains(r.MCP, `"name":"db",`) {
		t.Fatalf("%+v", r)
	}
}

// TestSensitiveRefusalByIndexDropsTheLiteral (unified audit R11-32, RC18):
// the check names an added configuration by its index
// (configurations[0].values.x), and the refusal is the call's error, not a
// plan refusal. The corrected call still replaces the literal in the
// caller's own entry with the Secret reference the person names: the next
// step holds neither the literal nor <value>, and asks for the Secret.
func TestSensitiveRefusalByIndexDropsTheLiteral(t *testing.T) {
	c := Change{Kind: KindService, Name: "payments-webhooks", Edit: &Edit{Set: map[string]any{"add_configuration_refs": []any{map[string]any{
		"name": "login", "ref": "oidc-auth", "values": map[string]any{"identityProvider": "github", "route": "web",
			"extensions": map[string]any{"envoyGateway": map[string]any{"clientSecret": "hunter2"}}}}}}}}
	r := refusal.New(refusal.ParameterSensitive, "configurations[0].values.extensions.envoyGateway.clientSecret", "clientSecret is sensitive")
	p := Plan{}
	corrected(c, &p, r)
	for _, s := range []string{"hunter2", refusal.Redacted, ValuePlaceholder} {
		if strings.Contains(r.CLI+r.MCP, s) {
			t.Errorf("the next step holds %q: %s | %s", s, r.CLI, r.MCP)
		}
	}
	if !r.Corrected || !strings.Contains(r.MCP, `"clientSecret":{"secretKeyRef":`) || strings.Contains(r.MCP, `"configurations[0]`) ||
		!strings.Contains(r.Message, "ask the person which Secret holds") {
		t.Errorf("%+v", r)
	}
}

// TestConfigurationByIndexIsTheOneEntryHoldingThePath (unified audit R11-32): configurations[<n>] names the one added
// entry holding the rest of the path; two holding it, or none, match nothing.
func TestConfigurationByIndexIsTheOneEntryHoldingThePath(t *testing.T) {
	entry := func(values any) map[string]any { return map[string]any{"name": "e", "values": values} }
	for name, refs := range map[string][]any{
		"two hold it": {entry(map[string]any{"x": 1}), entry(map[string]any{"x": 2})},
		"none does":   {entry(map[string]any{"y": 1}), entry("not an object")},
	} {
		set := map[string]any{"add_configuration_refs": refs}
		if held, ok := setInConfigurationRef(set, []string{"configurations", "0", "values", "x"}, 3); held || ok {
			t.Errorf("%s: held %v ok %v", name, held, ok)
		}
	}
}

// TestDocumentRefusedReadsTheSchema (unified audit R11-32): a whole-document plan refused for its values names the
// kind's schema read at the caller's registry, then the plan again with --values-json.
func TestDocumentRefusedReadsTheSchema(t *testing.T) {
	r := DocumentRefused(refusal.NotFound, "name", KindStage, "reg.io/acme", "no Stage s")
	cli, mcp := SchemaRead(KindStage, "reg.io/acme")
	if r.CLI != cli || r.MCP != mcp || !strings.HasPrefix(r.Message, "No Stage s: read the fields") || !strings.Contains(r.Message, "--values-json") {
		t.Fatalf("%+v", r)
	}
}
