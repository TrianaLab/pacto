package block

import (
	"strings"
	"testing"

	"github.com/trianalab/pacto/v5/pkg/refusal"
)

// TestCheckReferences: a name a gate gives is refused unless Settings holds
// it; Settings unpublished or unreadable refuses it too (R15-09), but a
// list judged only once Settings lists any (declare.teams) stands with none
// published; Settings is read only when something is named.
func TestCheckReferences(t *testing.T) {
	doc := DocumentOf(KindPolicy)
	read := 0
	with := func(v map[string]any, why string) SettingsRead {
		return func() (map[string]any, string) { read++; return v, why }
	}
	settings := map[string]any{
		"delivery": map[string]any{"gates": map[string]any{"providers": []any{map[string]any{"name": "scan"}, "not-an-entry"}}},
		"declare":  map[string]any{"teams": map[string]any{"payments": []any{}}},
	}
	if rs := CheckReferences(doc, map[string]any{"type": "readiness", "minScore": 80}, with(nil, "")); rs != nil || read != 0 {
		t.Fatalf("a gate naming nothing: %+v, %d reads", rs, read)
	}
	checkProviderReferences(t, doc, with, settings)
	checkApproverReferences(t, doc, with, settings)
}

// checkProviderReferences: an external gate's provider is refused unless
// delivery.gates.providers in Settings holds it.
func checkProviderReferences(t *testing.T, doc []byte, with func(map[string]any, string) SettingsRead, settings map[string]any) {
	t.Helper()
	if rs := CheckReferences(doc, map[string]any{"type": "external", "provider": ""}, with(nil, "")); rs != nil {
		t.Fatalf("an empty provider names nothing: %+v", rs)
	}
	ext := map[string]any{"type": "external", "provider": "nobody"}
	if rs := CheckReferences(doc, ext, with(nil, "")); len(rs) != 1 || rs[0].Code != refusal.NotFound || rs[0].Path != "values.provider" {
		t.Fatalf("no settings published: %+v", rs)
	}
	if rs := CheckReferences(doc, ext, with(nil, "down")); len(rs) != 1 || rs[0].Code != refusal.RegistryUnreadable || !strings.Contains(rs[0].Message, "(down)") {
		t.Fatalf("settings unreadable: %+v", rs)
	}
	if rs := CheckReferences(doc, ext, with(settings, "")); len(rs) != 1 || !strings.Contains(rs[0].Message, "the provider nobody is not one of delivery.gates.providers") {
		t.Fatalf("a provider settings lacks: %+v", rs)
	}
	if rs := CheckReferences(doc, map[string]any{"type": "external", "provider": "scan"}, with(settings, "")); rs != nil {
		t.Fatalf("a provider settings holds: %+v", rs)
	}
	odd := map[string]any{"delivery": map[string]any{"gates": map[string]any{"providers": "scan"}}}
	if rs := CheckReferences(doc, ext, with(odd, "")); len(rs) != 1 {
		t.Fatalf("a providers list that is no list holds nothing: %+v", rs)
	}
}

// checkApproverReferences: an approval gate's teams stand with no Settings
// published or none listed, and are refused once declare.teams lacks them
// or Settings does not read.
func checkApproverReferences(t *testing.T, doc []byte, with func(map[string]any, string) SettingsRead, settings map[string]any) {
	t.Helper()
	approval := map[string]any{"type": "approval", "approvers": []any{"team:release", "role:sre", "team:", 7}}
	if rs := CheckReferences(doc, approval, with(nil, "")); rs != nil {
		t.Fatalf("teams with no settings published stand: %+v", rs)
	}
	if rs := CheckReferences(doc, approval, with(nil, "down")); len(rs) != 1 || rs[0].Path != "values.approvers" {
		t.Fatalf("teams with settings unreadable: %+v", rs)
	}
	if rs := CheckReferences(doc, approval, with(map[string]any{}, "")); rs != nil {
		t.Fatalf("teams settings lists none of: %+v", rs)
	}
	if rs := CheckReferences(doc, approval, with(settings, "")); len(rs) != 1 || !strings.Contains(rs[0].Message, "the team release is not one of declare.teams") {
		t.Fatalf("a team settings lacks: %+v", rs)
	}
}

// TestCheckDocumentRisingSizes: a progressive gate's sizes rise and stay
// under 100%, a count and a percentage each against their own kind.
func TestCheckDocumentRisingSizes(t *testing.T) {
	doc := DocumentOf(KindPolicy)
	plan := func(sizes ...any) []refusal.Refusal {
		return CheckDocument(t.Context(), doc, map[string]any{"type": "progressive", "waves": 3, "sizes": sizes})
	}
	for _, ok := range [][]any{{"10%", "50%"}, {"1", "25%", "2"}, {"1"}} {
		if rs := plan(ok...); len(rs) != 0 {
			t.Errorf("%v: %+v", ok, rs)
		}
	}
	if rs := plan("50%", "10%"); len(rs) != 1 || rs[0].Path != "values.sizes" || !strings.Contains(rs[0].Message, "rises: 10% covers no more than 50%") {
		t.Errorf("falling: %+v", rs)
	}
	if rs := plan("2", "2"); len(rs) != 1 {
		t.Errorf("a count that does not rise: %+v", rs)
	}
	if rs := plan("10%", "100%"); len(rs) == 0 {
		t.Errorf("100%% before the last wave: %+v", rs)
	}
	// a size the schema refuses is that refusal alone
	if rs := plan("abc"); len(rs) != 1 || strings.Contains(rs[0].Message, "rises") {
		t.Errorf("a malformed size: %+v", rs)
	}
	if why := notRising([]any{"x%"}); why != "" {
		t.Errorf("an item notRising cannot read: %q", why)
	}
}

// TestCheckDocumentJudgesAClosedFieldNamedLikeACredential (R15-09): a
// field whose name reads sensitive but whose schema closes it to a set of
// words (installationKeyAlgorithm) is judged against that set, never
// dropped as a credential.
func TestCheckDocumentJudgesAClosedFieldNamedLikeACredential(t *testing.T) {
	rs := CheckDocument(t.Context(), DocumentOf(KindSettings), map[string]any{"installationKeyAlgorithm": "zzz"})
	if len(rs) != 1 || rs[0].Code != refusal.ParameterOutOfRange || rs[0].Path != "values.installationKeyAlgorithm" {
		t.Fatalf("%+v", rs)
	}
	if rs := CheckDocument(t.Context(), DocumentOf(KindSettings), map[string]any{"installationKeyAlgorithm": "ed25519"}); len(rs) != 0 {
		t.Fatalf("a value in the set: %+v", rs)
	}
}
