package block

import (
	"bytes"
	"context"
	"encoding/json"
	"flag"
	"maps"
	"os"
	"slices"
	"strings"
	"testing"

	"github.com/trianalab/pacto/v5/pkg/refusal"
	"github.com/trianalab/pacto/v5/pkg/schemax"
)

var update = flag.Bool("update", false, "regenerate schema/settings.schema.json from the chart")

const chartSchema = "../../integrations/kubernetes/charts/pacto-operator/values.schema.json"

// passthroughKeyword marks a chart node another validator owns (Kubernetes,
// an upstream chart): the settings copy closes it to the keys Pacto
// declares, and those values go through Helm.
const passthroughKeyword = "x-pacto-passthrough"

// settingsCopy is the chart schema as the settings kind reads it: every
// local reference inlined, $defs dropped and each passthrough node closed.
func settingsCopy(t *testing.T) []byte {
	t.Helper()
	raw, err := os.ReadFile(chartSchema)
	if err != nil {
		t.Fatal(err)
	}
	var doc map[string]any
	if err := json.Unmarshal(raw, &doc); err != nil {
		t.Fatal(err)
	}
	defs, _ := doc["$defs"].(map[string]any)
	delete(doc, "$defs")
	var inline func(v any) any
	inline = func(v any) any {
		switch n := v.(type) {
		case []any:
			out := make([]any, len(n))
			for i, x := range n {
				out[i] = inline(x)
			}
			return out
		case map[string]any:
			out := map[string]any{}
			if ref, ok := n["$ref"].(string); ok {
				def, _ := json.Marshal(defs[strings.TrimPrefix(ref, "#/$defs/")])
				var m map[string]any
				_ = json.Unmarshal(def, &m)
				out = inline(m).(map[string]any)
			}
			for k, x := range n {
				switch k {
				case "$ref":
				case "enum", "const", "default", "examples":
					out[k] = x
				default:
					out[k] = inline(x)
				}
			}
			if who, ok := out[passthroughKeyword].(string); ok {
				if out["type"] == "array" {
					out["items"] = false
				} else {
					out["additionalProperties"] = false
					if out["properties"] == nil {
						out["properties"] = map[string]any{}
					}
				}
				out["description"] = strings.TrimSpace(strings.TrimSuffix(strings.TrimSpace(asString(out["description"])), ".") + ". " +
					"Validated by " + who + ": set through Helm values, never through Pacto settings.")
			}
			return out
		}
		return v
	}
	var b bytes.Buffer
	enc := json.NewEncoder(&b)
	enc.SetEscapeHTML(false)
	enc.SetIndent("", "  ")
	if err := enc.Encode(inline(doc)); err != nil {
		t.Fatal(err)
	}
	return b.Bytes()
}

func asString(v any) string { s, _ := v.(string); return s }

// TestSettingsSchemaCopyMatchesChart: the embedded settings document is
// the chart schema's copy; -update writes it again.
func TestSettingsSchemaCopyMatchesChart(t *testing.T) {
	want := settingsCopy(t)
	if *update {
		if err := os.WriteFile("schema/settings.schema.json", want, 0o644); err != nil {
			t.Fatal(err)
		}
		return
	}
	if !bytes.Equal(settingsDocument, want) {
		t.Fatal("schema/settings.schema.json differs from the chart's values.schema.json: go test ./pkg/block -run TestSettingsSchemaCopyMatchesChart -update")
	}
}

// TestSettingsSchemaIsClosed: every document of the installation's own
// kinds is a closed parameter space, the chart's settings included.
func TestSettingsSchemaIsClosed(t *testing.T) {
	for name, doc := range map[string][]byte{"settings": settingsDocument, "policy": policyDocument, "agent-access": agentAccessDocument, "ladder": ladderDocument, "placement": placementDocument} {
		var d any
		if err := json.Unmarshal(doc, &d); err != nil {
			t.Fatal(name, err)
		}
		if open := schemax.OpenPaths(d); len(open) > 0 {
			t.Errorf("%s is open at %v", name, open)
		}
	}
}

// TestSettingsSensitiveKeysFromSchema: the keys that need a person are the
// ones the schema marks, and removing the keyword drops the key.
func TestSettingsSensitiveKeysFromSchema(t *testing.T) {
	keys := SensitiveKeys(settingsDocument)
	for _, k := range []string{"profile", "delivery.identities", "delivery.publishers", "declare.defaultApprovers", "delivery.gates.providers", "vulnerabilities"} {
		if !slices.Contains(keys, k) {
			t.Errorf("%s is not sensitive: %v", k, keys)
		}
	}
	unmarked := bytes.Replace(settingsDocument, []byte(`"x-pacto-tier": "sensitive-person"`), []byte(`"x-pacto-tier": "contract"`), 1)
	if got := SensitiveKeys(unmarked); len(got) != len(keys)-1 {
		t.Fatalf("one keyword removed left %d of %d keys", len(got), len(keys))
	}
	if got := SensitiveKeys(agentAccessDocument); !slices.Equal(got, []string{""}) {
		t.Fatalf("agent access is sensitive as a whole: %v", got)
	}
}

// TestSettingsRestartKeysFromSchema: the keys whose change rolls the
// operator are the ones the schema marks x-pacto-restart, and a changed key
// under one is covered.
func TestSettingsRestartKeysFromSchema(t *testing.T) {
	keys := RestartKeys(settingsDocument)
	if !slices.Contains(keys, "profile") || !slices.Contains(keys, "delivery") || slices.Contains(keys, "replicaCount") {
		t.Fatalf("restart keys %v", keys)
	}
	if got := Covered(keys, []string{"delivery.enabled", "replicaCount"}); !slices.Equal(got, []string{"delivery.enabled"}) {
		t.Fatalf("covered %v", got)
	}
	if DocumentOf(KindSettings) == nil || DocumentOf("nope") != nil {
		t.Fatal("DocumentOf reads the row's document, nil without a row")
	}
}

func TestChangedKeysAndNeedsPerson(t *testing.T) {
	was := map[string]any{"replicaCount": 1.0, "delivery": map[string]any{"identities": map[string]any{"agentGroups": []any{"a"}}}, "gone": true}
	now := map[string]any{"replicaCount": 2.0, "delivery": map[string]any{"identities": map[string]any{"agentGroups": []any{"a", "b"}}}, "profile": "observe"}
	changed := ChangedKeys(was, now)
	if !slices.Equal(changed, []string{"delivery.identities.agentGroups", "gone", "profile", "replicaCount"}) {
		t.Fatalf("changed %v", changed)
	}
	if got := Covered([]string{"delivery.identities", "profile"}, changed); !slices.Equal(got, []string{"delivery.identities.agentGroups", "profile"}) {
		t.Fatalf("needs person %v", got)
	}
	if got := Covered([]string{"delivery.identities"}, []string{"delivery"}); !slices.Equal(got, []string{"delivery"}) {
		t.Fatalf("a changed subtree holding a sensitive key needs a person: %v", got)
	}
	if got := Covered([]string{""}, []string{"tools"}); !slices.Equal(got, []string{"tools"}) {
		t.Fatalf("a document sensitive as a whole: %v", got)
	}
}

// TestCheckDocumentJudgesTheTouchedPart: the chart's document is past the
// size bounds, so only the part a change names is judged, with one code
// per mistake.
func TestCheckDocumentJudgesTheTouchedPart(t *testing.T) {
	codes := func(values map[string]any) map[string]refusal.Code {
		out := map[string]refusal.Code{}
		for _, r := range CheckDocument(t.Context(), settingsDocument, values) {
			out[r.Path] = r.Code
		}
		return out
	}
	if got := codes(map[string]any{"replicaCount": 2, "podLabels": map[string]any{"team": "a"}, "delivery": map[string]any{"enabled": true}}); len(got) != 0 {
		t.Fatalf("valid values refused: %v", got)
	}
	got := codes(map[string]any{"replicaCount": 0, "replicaCuont": 1, "dex": map[string]any{"config": map[string]any{}}})
	want := map[string]refusal.Code{"values.replicaCount": refusal.ParameterOutOfRange, "values.replicaCuont": refusal.ParameterNotDeclared,
		"values.dex.config": refusal.ParameterNotDeclared}
	if !maps.Equal(got, want) {
		t.Fatalf("got %v, want %v", got, want)
	}
}

// TestInstallationKindsReadTheirEmbeddedDocument: the schema of each of
// the installation's own kinds is the document this Pacto carries.
func TestInstallationKindsReadTheirEmbeddedDocument(t *testing.T) {
	for _, s := range Kinds() {
		if s.Adapter != "settings" && s.Kind != KindPolicy && s.Kind != KindLadder {
			continue
		}
		doc, version, err := s.Schema(t.Context(), nil, Target{})
		if err != nil || version != "embedded" || !bytes.Equal(doc, s.Document) {
			t.Errorf("%s: %s %v", s.Kind, version, err)
		}
	}
}

// TestCheckDocumentJudgesAGateByItsType: a gate is judged against the
// branch its type names; a type no branch names is refused at the type.
func TestCheckDocumentJudgesAGateByItsType(t *testing.T) {
	for _, tc := range []struct {
		values map[string]any
		code   refusal.Code
		path   string
	}{
		{map[string]any{"type": "readiness", "minScore": 80}, "", ""},
		{map[string]any{"type": "readiness", "minScore": 80, "url": "https://x"}, refusal.ParameterNotDeclared, "values.url"},
		{map[string]any{"type": "always", "minScore": 80}, refusal.ParameterOutOfRange, "values.type"},
		// An unknown impact always holds: there is no allow (sec-c S-12).
		{map[string]any{"type": "impact", "unknown": "holdAndNotify"}, "", ""},
		{map[string]any{"type": "impact", "unknown": "allow"}, refusal.ParameterOutOfRange, "values.unknown"},
		// A policy bundle is pinned to its digest: a tag a registry writer
		// moves is refused (sec-c S-24).
		{map[string]any{"type": "policy", "bundle": "oci://ghcr.io/acme/policies/prod@sha256:" + strings.Repeat("a", 64)}, "", ""},
		{map[string]any{"type": "policy", "bundle": "oci://ghcr.io/acme/policies/prod:1.0.0"}, refusal.ParameterOutOfRange, "values.bundle"},
		{map[string]any{"type": "progressive", "waves": 3, "sizes": []any{"1", "25%"}, "wait": "30m"}, "", ""},
		{map[string]any{"type": "progressive", "waves": 3, "sizes": []any{"0"}}, refusal.ParameterOutOfRange, "values.sizes.0"},
		// R16-08: a change window holds something, or it is refused at its days.
		{map[string]any{"type": "window", "timezone": "Europe/Madrid"}, refusal.ParameterRequired, "values.days"},
		{map[string]any{"type": "window", "timezone": "Europe/Madrid", "days": []any{"mon", "tue", "wed", "thu", "fri", "sat", "sun"}, "hours": "00:00-00:00"}, refusal.ParameterRequired, "values.days"},
		{map[string]any{"type": "window", "timezone": "Europe/Madrid", "days": []any{"mon"}}, "", ""},
		{map[string]any{"type": "window", "timezone": "Europe/Madrid", "hours": "09:00-17:00"}, "", ""},
		{map[string]any{"type": "window", "timezone": "Europe/Madrid", "freezes": []any{map[string]any{"from": "2026-12-24T00:00:00Z", "to": "2026-12-26T00:00:00Z"}}}, "", ""},
		{map[string]any{"type": "window", "timezone": "Europe/Madrid", "hours": "9-5"}, refusal.ParameterOutOfRange, "values.hours"},
		// The vulnerability gate is a gate type of its own, as on a Stage.
		{map[string]any{"type": "vulnerability", "minSeverity": "critical", "maxScanAge": "168h"}, "", ""},
		{map[string]any{"type": "vulnerability", "minSeverity": "severe"}, refusal.ParameterOutOfRange, "values.minSeverity"},
		{map[string]any{"type": "vulnerability", "maxScanAge": "7 days"}, refusal.ParameterOutOfRange, "values.maxScanAge"},
	} {
		got := CheckDocument(t.Context(), policyDocument, tc.values)
		if tc.code == "" && len(got) == 0 {
			continue
		}
		if len(got) != 1 || got[0].Code != tc.code || got[0].Path != tc.path {
			t.Errorf("%v: %+v", tc.values, got)
		}
	}
}

// TestCheckDocumentNamesAListItemsBound: a list item outside its schema
// is refused with the item's own bound, so the caller learns what the list
// takes, never only "a value the schema allows".
func TestCheckDocumentNamesAListItemsBound(t *testing.T) {
	got := CheckDocument(t.Context(), agentAccessDocument, map[string]any{"identities": []any{"x"}, "namespaces": []any{"payments"}, "tools": []any{"read"}})
	if len(got) != 1 || got[0].Path != "values.tools.0" || !strings.Contains(got[0].Message, "matching ^pacto_[a-z0-9_]+$") {
		t.Fatalf("got %+v", got)
	}
}

// TestGetReadsAKindDocumentWithNoRegistry: a reference that is only a kind
// with a closed document is that document, x-pacto-tier kept in its input
// schema and its fields explained; a pinned reference still needs the
// registry.
func TestGetReadsAKindDocumentWithNoRegistry(t *testing.T) {
	k := NewKernel(Options{})
	b, _, err := k.Get(context.Background(), ParseRef("settings"))
	if err != nil || b.Kind != KindSettings || b.Params["properties"] == nil {
		t.Fatalf("%+v %v", b, err)
	}
	if !strings.Contains(string(InputSchema(b)), `"x-pacto-tier":"sensitive-person"`) {
		t.Fatal("the input schema drops the sensitive-person tier")
	}
	if page, err := k.Schema(context.Background(), ParseRef("settings"), "replicaCount", Page{}); err != nil || len(page.Fields) == 0 {
		t.Fatalf("settings schema: %+v %v", page, err)
	}
	if _, _, err := k.Get(context.Background(), ParseRef("settings:1")); err == nil {
		t.Fatal("a tagged reference read with no registry")
	}
	if DocumentRef(ParseRef("offering")) != nil {
		t.Fatal("a kind with no document answers one")
	}
}

// TestSettingsCredentialsAreWriteOnly: the chart marks a gate provider's
// credential writeOnly, so a literal there is ParameterSensitive and a
// Secret reference passes; a key named like a secret that holds a Secret's
// name passes, and a URL carrying a password is refused anywhere, lists
// included.
func TestSettingsCredentialsAreWriteOnly(t *testing.T) {
	provider := func(cred any) map[string]any {
		p := map[string]any{"name": "checks", "type": "http", "url": "https://checks.example"}
		if cred != nil {
			p["credential"] = cred
		}
		return map[string]any{"delivery": map[string]any{"gates": map[string]any{"providers": []any{p}}}}
	}
	codes := func(values map[string]any) map[string]refusal.Code {
		out := map[string]refusal.Code{}
		for _, r := range CheckDocument(t.Context(), settingsDocument, values) {
			if r.Code == refusal.ParameterSensitive {
				out[r.Path] = r.Code
			}
		}
		return out
	}
	at := "values.delivery.gates.providers.0.credential"
	if got := codes(provider("hunter2")); got[at] != refusal.ParameterSensitive {
		t.Fatalf("a literal credential: %v", got)
	}
	if got := codes(provider(map[string]any{"secretKeyRef": map[string]any{"name": "checks", "key": "token"}})); len(got) != 0 {
		t.Fatalf("a Secret reference is refused: %v", got)
	}
	if got := codes(map[string]any{"registryPullSecret": "pacto/pull", "evidence": map[string]any{"registry": map[string]any{"credentialsSecret": "zot"}}}); len(got) != 0 {
		t.Fatalf("a Secret's name is refused for its key's name: %v", got)
	}
	leaked := provider(nil)
	leaked["delivery"].(map[string]any)["gates"].(map[string]any)["providers"].([]any)[0].(map[string]any)["url"] = "https://u:p@checks.example"
	if got := codes(leaked); got["values.delivery.gates.providers.0.url"] != refusal.ParameterSensitive {
		t.Fatalf("a credential URL: %v", got)
	}
	if !strings.Contains(string(settingsDocument), `"writeOnly": true`) {
		t.Fatal("the settings copy carries no writeOnly key")
	}
}

// trustLists are the settings that widen who or what the installation
// trusts: publishers, catalogs, hosts, trust stores, recorder keys, the
// private and insecure allow lists. Only a person changes each one, so a
// settings declaration an agent signs never widens trust (sec-c p12 fixD).
var trustLists = []string{
	"adoption.flux.allowUnverified",
	"blocks.catalogs",
	"blocks.helmRepositories",
	"blocks.publishers",
	"blocks.requirePostQuantum",
	"crossplane.adapter.dataNamespaces",
	"crossplane.adapter.liveTestGroups",
	"crossplane.adapter.providerRepositories",
	"dashboard.auth",
	"dashboard.delivery.trust",
	"dashboard.externalCatalog",
	"declare.emailIssuers",
	"declare.trustedRoot",
	"delivery.gates.caBundle",
	"delivery.gates.providers",
	"delivery.insecureRegistries",
	"delivery.promoter.upstreamTrust",
	"delivery.publishers",
	"delivery.recorder.trust",
	"delivery.remote.allow",
	"evidence.trust",
	"hub.caConfigMap",
	"hub.memberEvidenceTrustSecret",
	"hub.memberRecorderKeySecret",
	"hub.publicCAConfigMap",
	"insecureRegistries",
	"platform.allowed",
	"platform.environments.allowStaticCredentials",
	"producers.installer.publishers",
	"registry",
	"sources.allowedHosts",
}

func TestSettingsTrustListsNeedAPerson(t *testing.T) {
	keys := SensitiveKeys(settingsDocument)
	for _, k := range trustLists {
		if len(Covered(keys, []string{k})) == 0 {
			t.Errorf("%s widens trust and is not x-pacto-tier: sensitive-person", k)
		}
	}
}

// TestLadderGateKeyRefusedAtTheKey: a gates key that is not <from>><to> is
// refused at that key, naming the form with an example, never at the root.
func TestLadderGateKeyRefusedAtTheKey(t *testing.T) {
	values := map[string]any{"environments": []any{map[string]any{"name": "staging"}, map[string]any{"name": "production"}},
		"ladders": []any{map[string]any{"name": "web", "path": []any{"staging", "production"}, "gates": map[string]any{"production": []any{"friday-hold"}}}}}
	got := CheckDocument(t.Context(), ladderDocument, values)
	if len(got) != 1 || got[0].Code != refusal.ParameterOutOfRange || got[0].Path != "values.ladders.0.gates.production" ||
		!strings.Contains(got[0].Message, "<from>><to>") || !strings.Contains(got[0].Message, "such as staging>production") {
		t.Fatalf("%+v", got)
	}
}
