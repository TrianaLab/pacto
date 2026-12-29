package refusal

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"reflect"
	"regexp"
	"slices"
	"strings"
	"testing"
)

func catalogCodes() []string {
	out := make([]string, len(catalog))
	for i, e := range catalog {
		out[i] = string(e.Code)
	}
	return out
}

func entry(t *testing.T, c Code) Entry {
	t.Helper()
	for _, e := range catalog {
		if e.Code == c {
			return e
		}
	}
	t.Fatalf("%s is not in the catalog", c)
	return Entry{}
}

// TestCodesAreAppendOnly pins the catalog to testdata/codes.txt: a removed,
// renamed or reordered code fails, and so does a catalog code the file lacks.
func TestCodesAreAppendOnly(t *testing.T) {
	raw, err := os.ReadFile("testdata/codes.txt")
	if err != nil {
		t.Fatal(err)
	}
	pinned := strings.Fields(string(raw))
	if got := catalogCodes(); !slices.Equal(got, pinned) {
		t.Fatalf("catalog codes differ from testdata/codes.txt (append only, same order):\ncatalog %v\npinned  %v", got, pinned)
	}
}

func TestCatalogCodesUnique(t *testing.T) {
	seen := map[Code]bool{}
	for _, e := range catalog {
		if seen[e.Code] {
			t.Errorf("%s appears twice", e.Code)
		}
		seen[e.Code] = true
	}
}

func TestCatalogGroupedByFamily(t *testing.T) {
	last := -1
	for _, e := range catalog {
		i := slices.Index(Families, e.Family)
		if i < 0 || i < last {
			t.Fatalf("%s: family %q out of order", e.Code, e.Family)
		}
		last = i
	}
}

func TestEveryEntryHasNext(t *testing.T) {
	mcpFamilies := []Family{FamilyWrite, FamilyPublish, FamilyApply, FamilyProvision, FamilyParameters, FamilyDelivery, FamilyMember, FamilyCall}
	for _, e := range catalog {
		if e.Next == "" || e.Meaning == "" {
			t.Errorf("%s has no next step or meaning", e.Code)
		}
		if slices.Contains(mcpFamilies, e.Family) && e.MCP == "" {
			t.Errorf("%s (family %s) names no MCP tool", e.Code, e.Family)
		}
	}
}

func TestCatalogWording(t *testing.T) {
	banned := regexp.MustCompile(`(?i)\b(impossible|proves?)\b`)
	for _, e := range catalog {
		for _, s := range []string{e.Meaning, e.Next, e.MCP} {
			if banned.MatchString(s) {
				t.Errorf("%s: %q", e.Code, s)
			}
		}
		if e.Family != FamilyCall && !strings.HasPrefix(e.Meaning, "Pacto checked") {
			t.Errorf("%s: a meaning names the check Pacto ran: %q", e.Code, e.Meaning)
		}
	}
}

// TestConsumableNextNamesConsumableTool: a next step that lists consumable
// offerings sends an agent to the tool that takes consumable, as the CLI
// flag does (surface parity: fleet offerings --consumable is
// pacto_fleet_entities.consumable).
func TestConsumableNextNamesConsumableTool(t *testing.T) {
	for _, e := range catalog {
		if strings.Contains(e.Next, "--consumable") && e.MCP != "pacto_fleet_entities" {
			t.Errorf("%s: next names --consumable but MCP is %q", e.Code, e.MCP)
		}
	}
}

// TestNamespaceNotOwnedClaimsOnlyTheGuard: the guard checks identity on the
// kinds the adapter may create and refuses when the authorizer fails, so the
// meaning names no accepted offering and says Pacto may not have told.
func TestNamespaceNotOwnedClaimsOnlyTheGuard(t *testing.T) {
	m := entry(t, NamespaceNotOwned).Meaning
	if strings.Contains(m, "accepted offering") || !strings.Contains(m, "the Crossplane adapter may create") || !strings.Contains(m, "could not tell") {
		t.Errorf("meaning = %q", m)
	}
}

func TestCatalogHoldsAmendmentCodes(t *testing.T) {
	for _, c := range []Code{OfferingNotAccepted, OfferingSchemaOpen, ParameterNotDeclared, ParameterOutOfRange,
		ClassNotOffered, TierNotTunable, RawInfraInArtifact, DestructiveNeedsPerson, ProviderCannotSatisfy, NamespaceNotOwned} {
		entry(t, c)
	}
}

// TestCodeRefSchemaNamesTheCatalog (cold test r18 R18-8): a tool's
// refusal code names the catalog and where it is served, never the enum.
func TestCodeRefSchemaNamesTheCatalog(t *testing.T) {
	s := CodeRefSchema()
	if s["type"] != "string" || s["enum"] != nil || !strings.Contains(s["description"].(string), CatalogVersion) || !strings.Contains(s["description"].(string), "pacto://refusals") {
		t.Fatalf("CodeRefSchema = %v", s)
	}
}

func TestCatalogIsACopy(t *testing.T) {
	c := Catalog()
	c[0].Code = "Changed"
	if catalog[0].Code == "Changed" || len(c) != len(catalog) {
		t.Fatal("Catalog returned the table itself")
	}
}

func TestNoClosestCodes(t *testing.T) {
	for _, c := range []Code{OutOfScope, NotFound, NotHeld, ClusterNotReviewable, RemoteClusterReadOnly, LoginRequired} {
		if !entry(t, c).NoClosest {
			t.Errorf("%s names scope and must carry NoClosest", c)
		}
	}
	for _, e := range catalog {
		if e.Family == FamilySignIn && !e.NoClosest {
			t.Errorf("sign-in code %s must carry NoClosest", e.Code)
		}
	}
}

func TestPersonCodesFlagged(t *testing.T) {
	for _, c := range []Code{AgentsMayNotApprove, ApproveFromCLI, OverrideFromCLI, FreshLoginRequired, OwnerSignerNotPerson,
		DestructiveNeedsPerson, NoPrincipal, SelfPrincipal, NotAPerson} {
		if !entry(t, c).Person {
			t.Errorf("%s is a person code", c)
		}
	}
}

// TestForeignWriterNamesTheHandover: the freeze a promote raises over a
// version field it did not write says how a person hands the field to Pacto.
func TestForeignWriterNamesTheHandover(t *testing.T) {
	e := entry(t, ForeignWriter)
	if e.Family != FamilyDelivery || !e.Person {
		t.Fatalf("ForeignWriter = %+v", e)
	}
	for _, want := range []string{"observe", "apply-ref", "--to advise", "--type unfreeze"} {
		if !strings.Contains(e.Next, want) {
			t.Errorf("next %q does not name %q", e.Next, want)
		}
	}
}

func TestRefusedJSONKeepsKeys(t *testing.T) {
	blob, err := json.Marshal(&Refusal{Code: PlanStale, Message: "the plan changed", CLI: "pacto block plan service --start workload:x"})
	if err != nil {
		t.Fatal(err)
	}
	if got, want := string(blob), `{"code":"PlanStale","path":"","message":"the plan changed","cli":"pacto block plan service --start workload:x"}`; got != want {
		t.Fatalf("got %s, want %s", got, want)
	}
}

func TestError(t *testing.T) {
	if got := (&Refusal{Message: "m"}).Error(); got != "m" {
		t.Errorf("no path: %q", got)
	}
	if got := (&Refusal{Path: "--registry", Message: "m"}).Error(); got != "--registry: m" {
		t.Errorf("path: %q", got)
	}
}

func TestMeaningsDocumentCoversCatalog(t *testing.T) {
	doc := MeaningsDocument()
	codes := doc["codes"].([]map[string]any)
	if doc["$id"] != CatalogVersion || len(codes) != len(catalog) {
		t.Fatalf("%v %d", doc["$id"], len(codes))
	}
	for i, e := range catalog {
		c := codes[i]
		if c["code"] != e.Code || c["meaning"] != e.Meaning || c["next"] != e.Next || c["mcp"] != e.MCP ||
			c["family"] != e.Family || c["person"] != e.Person {
			t.Errorf("%v", c)
		}
	}
}

// TestInfoCodesNeverRefuse: a note of family info never builds a refusal.
func TestInfoCodesNeverRefuse(t *testing.T) {
	saved := catalog
	t.Cleanup(func() { catalog = saved })
	catalog = append(slices.Clone(saved), Entry{Code: "SOME_NOTE", Family: FamilyInfo, Meaning: "Pacto checked a list it could not read", Next: "read the list"})
	defer func() {
		if recover() == nil {
			t.Error("New built a refusal from a note")
		}
	}()
	_ = New("SOME_NOTE", "p", "m")
}

// TestNoRemovedCode: the codes one code per mistake removed (they were
// never released) appear nowhere in the tree, CHANGELOGs and the dashboard's
// code fold aside.
func TestNoRemovedCode(t *testing.T) {
	removed := []string{"Template" + "NameInvalid", "Template" + "NameTaken", "Offering" + "NotConsumable", "OFFERING_" + "NOT_CONSUMABLE", "Offering" + "Unknown", "Environment" + "NotFound", "DNSZone" + "NotAllowed"}
	args := []string{"-C", "../..", "grep", "-n", "-w"}
	for _, c := range removed {
		args = append(args, "-e", c)
	}
	// ax-allow.json records the codes the dashboard once showed and the code each folded into.
	args = append(args, "--", "pkg", "internal", "examples", "docs", "tests", ":!**/CHANGELOG.md", ":!pkg/dashboard/frontend/e2e-functional/ax-allow.json")
	out, err := exec.Command("git", args...).CombinedOutput()
	if err == nil {
		t.Fatalf("removed codes are still used:\n%s", out)
	}
	if code := err.(*exec.ExitError).ExitCode(); code != 1 {
		t.Fatalf("git grep: %v\n%s", err, out)
	}
}

// TestCodesOf: a family's codes in catalog order, notes only under info.
func TestCodesOf(t *testing.T) {
	params := CodesOf(FamilyParameters)
	if !slices.Contains(params, PublicRouteWithoutTLS) || slices.Contains(params, AllowedListUnchecked) || params[0] != ParameterNotDeclared {
		t.Fatalf("parameters %v", params)
	}
	if got := CodesOf(FamilyInfo); !slices.Equal(got, []Code{AllowedListUnchecked, DependencyOfferingUnchecked, SecretValueUnchecked, AvailabilityUnchecked, LimitsUnchecked, ConnectionOutputsUndeclared, ConnectionNowPart,
		WavesMismatch, ExtensionNotPortable, AdapterPartialCoverage, ExtensionNotApplied, OfferingNotPortable, CompositesUnchecked, StageUnread, StageHandWritten, PlacementHandWritten, RouteServesNoEnvironment, VersionOutOfRange, PlannedOnCheckout, DataKept, CertificateNeverServed, StateStillStateless, HostNeedsDnsRecord, GatewayNotRunning, WorkloadNeedsTls, GatewayCertMissing, NoBackup, ConnectionSecretUnread,
		CertificateUnattached, AccountExcluded, AccountsUnchecked, AdaptersMustFollow, DraftMoved, ConformanceUnknown, LadderUnassigned, NothingToUndo}) {
		t.Fatalf("info %v", got)
	}
}

// TestPrincipalCodesAskThePerson: an agent refused for the person it acts
// for is told to ask that person who they are, then to plan again with
// on_behalf_of; it is never sent to read an Operation that does not exist.
func TestPrincipalCodesAskThePerson(t *testing.T) {
	for _, c := range []Code{NoPrincipal, SelfPrincipal, NotAPerson} {
		m := entry(t, c).MCP
		if !strings.HasPrefix(m, "ask the person you act for") ||
			!strings.Contains(m, "pacto_delivery_operation_plan with on_behalf_of") {
			t.Errorf("%s: %q", c, m)
		}
	}
}

// TestServedHidesTransportErrors: a registry or cluster call's refusal is
// served in its catalog meaning, its code, path and next steps kept; any
// other refusal is served as it is (sec-c p12 F4).
func TestServedHidesTransportErrors(t *testing.T) {
	for _, c := range transportCodes {
		r := New(c, "reg.io/acme", "dial tcp 10.0.0.1:5000: connect: connection refused")
		got := r.Served()
		e, _ := Lookup(c)
		if strings.Contains(got.Message, "10.0.0.1") || !strings.HasPrefix(got.Message, e.Meaning) || got.Code != c || got.Path != r.Path || got.CLI != r.CLI || r.Message == got.Message {
			t.Errorf("%s: %+v", c, got)
		}
	}
	if r := New(NotFound, "x", "kept"); r.Served() != *r {
		t.Error("another code changed")
	}
}

// TestCauseHidesTheErrorFromARemoteCaller: a reason or note built from a
// registry, network or cluster call's error reads the error for the person
// running Pacto and fixed words for a restricted remote caller (sec-c p12
// fixD).
func TestCauseHidesTheErrorFromARemoteCaller(t *testing.T) {
	err := errors.New("dial tcp 10.0.0.1:5000: connect: connection refused")
	if got := Cause(t.Context(), err); got != err.Error() || IsRemote(t.Context()) {
		t.Fatalf("local: %q", got)
	}
	ctx := Remote(t.Context())
	if got := Cause(ctx, err); got != CauseHidden || strings.Contains(got, "10.0.0.1") || !IsRemote(ctx) {
		t.Fatalf("remote: %q", got)
	}
	// A typed refusal is the caller's to act on: its message stays, unless
	// its code carries a transport error, which reads the catalog meaning
	// (sec-c p12 fixE).
	refused := fmt.Errorf("listing: %w", New(ClusterRefused, "", "namespaces is forbidden"))
	if got := Cause(ctx, refused); got != "Namespaces is forbidden." {
		t.Fatalf("remote typed: %q", got)
	}
	unreachable := New(ClusterUnreachable, "", err.Error())
	if got := Cause(ctx, unreachable); strings.Contains(got, "10.0.0.1") || got != unreachable.Served().Message {
		t.Fatalf("remote transport: %q", got)
	}
}

// TestCauseErrKeepsTheErrorOnlyForThePersonRunningPacto: an error a plan
// input or a note keeps as an error reads as Cause does (sec-c p12 fixH).
func TestCauseErrKeepsTheErrorOnlyForThePersonRunningPacto(t *testing.T) {
	err := errors.New("dial tcp 10.0.0.1:5000: connect: connection refused")
	if got := CauseErr(t.Context(), err); got != err || CauseErr(Remote(t.Context()), nil) != nil {
		t.Fatalf("local: %v", got)
	}
	if got := CauseErr(Remote(t.Context()), err); got.Error() != CauseHidden {
		t.Fatalf("remote: %v", got)
	}
}

// TestServedHidesTheCauseOfAnyCode: a refusal of any code built with the
// error of a registry, network or cluster call (WithCause) reads that error
// for the person running Pacto and its own words with fixed words for the
// cause when served, so no code carries what answered at an address
// (sec-c p12 fixF item 2).
func TestServedHidesTheCauseOfAnyCode(t *testing.T) {
	cause := errors.New("dial tcp 10.0.0.1:5000: connect: connection refused")
	r := New(ContractInvalid, "producers.yaml", "the producers file does not parse").WithCause(cause)
	if r.Message != "The producers file does not parse: "+cause.Error()+"." {
		t.Fatalf("local: %q", r.Message)
	}
	got := r.Served()
	if got.Message != "The producers file does not parse: "+CauseHidden+"." || got.Code != ContractInvalid || got.Path != r.Path {
		t.Fatalf("served: %+v", got)
	}
	if again := got.Served(); again.Message != got.Message {
		t.Fatalf("served twice: %q", again.Message)
	}
	if c := Cause(Remote(t.Context()), r); strings.Contains(c, "10.0.0.1") {
		t.Fatalf("remote cause: %q", c)
	}
	if r := New(NotFound, "x", "kept").WithCause(nil); r.Message != "Kept." || r.Served() != *r {
		t.Fatalf("nil cause: %+v", r)
	}
}

// TestCollectCausesKeepsTheCauseApart: on a context that collects causes, a
// failed call's text reads fixed words and the cause is kept apart, raw for
// the person running Pacto and in fixed words for a remote caller; a typed
// refusal keeps its own words (sec-c p12 fixI).
func TestCollectCausesKeepsTheCauseApart(t *testing.T) {
	err := errors.New("dial tcp 10.0.0.1:5000: connect: connection refused")
	ctx, causes := CollectCauses(t.Context())
	if got := Cause(ctx, err); got != CauseInVerdict {
		t.Fatalf("text: %q", got)
	}
	typed := New(ContractInvalid, "x", "the answer does not parse").WithCause(err)
	if got := Cause(ctx, typed); got != "The answer does not parse: "+CauseHidden+"." {
		t.Fatalf("typed: %q", got)
	}
	if got := CauseErr(ctx, err); got == nil || got.Error() != CauseInVerdict {
		t.Fatalf("CauseErr: %v", got)
	}
	if got := causes(); got != err.Error()+"; "+typed.Error()+"; "+err.Error() {
		t.Fatalf("causes: %q", got)
	}
	remote, hidden := CollectCauses(Remote(t.Context()))
	_ = Cause(remote, err)
	if got := hidden(); got != CauseHidden {
		t.Fatalf("remote causes: %q", got)
	}
	if _, none := CollectCauses(t.Context()); none() != "" {
		t.Fatal("no failed call keeps a cause")
	}
}

// TestLogCausesKeepsNoCauseInTheText: state a server persists for remote
// callers to read later carries fixed words in place of a failed call's
// error; the server logs it (sec-c p12 fixI).
func TestLogCausesKeepsNoCauseInTheText(t *testing.T) {
	err := errors.New("dial tcp 10.0.0.1:5000: connect: connection refused")
	ctx := LogCauses(t.Context())
	if got := Cause(ctx, err); got != CauseLogged {
		t.Fatalf("text: %q", got)
	}
	if got := CauseErr(ctx, err); got.Error() != CauseLogged {
		t.Fatalf("CauseErr: %v", got)
	}
	// A verdict's own collector inside wins: its cause is the verdict's.
	inner, causes := CollectCauses(ctx)
	if got := Cause(inner, err); got != CauseInVerdict || causes() != err.Error() {
		t.Fatalf("inner: %q %q", got, causes())
	}
}

// TestHideCausesReplacesEveryVerdictCause: a remote caller reads a
// verdict's cause (an object with a gate, a result and a cause) in fixed
// words, at any depth; anything else stays as it is (sec-c p12 fixI).
func TestHideCausesReplacesEveryVerdictCause(t *testing.T) {
	type verdict struct {
		Gate   string `json:"gate"`
		Result string `json:"result"`
		Cause  string `json:"cause,omitempty"`
	}
	in := map[string]any{"status": map[string]any{"verdicts": []verdict{{"health", "Unknown", "dial tcp 10.0.0.1:5000"}, {"soak", "Pass", ""}}},
		"cause": "kept", "n": 12345678901234567}
	out, err := json.Marshal(HideCauses(in))
	if err != nil {
		t.Fatal(err)
	}
	if s := string(out); strings.Contains(s, "10.0.0.1") || !strings.Contains(s, `"cause":"`+CauseHidden+`"`) ||
		!strings.Contains(s, `"cause":"kept"`) || !strings.Contains(s, "12345678901234567") {
		t.Fatalf("hidden: %s", s)
	}
	for _, plain := range []any{map[string]string{"gate": "health"}, map[string]string{"cause": "kept"}} {
		if got := HideCauses(plain); !reflect.DeepEqual(got, plain) {
			t.Fatalf("no verdict cause: %v", got)
		}
	}
	if ch := make(chan int); HideCauses(ch) != any(ch) {
		t.Fatal("a value JSON cannot hold is kept")
	}
}

// TestMCPTextLeadsWithTheToolCall (cold test 9, M17): an MCP answer's next
// step is the tool call, with the command a person runs after it; a
// refusal with no call, or the same one, reads as Text.
func TestMCPTextLeadsWithTheToolCall(t *testing.T) {
	r := New(NoRegistry, "registry", "no registry").WithCLI("pacto block list --registry <host/path>").WithMCP(`pacto_block_list {"registry":"<ask the person>"}`)
	got := r.MCPText()
	if !strings.HasSuffix(got, "  Next: pacto_block_list {\"registry\":\"<ask the person>\"}\n  On the CLI: pacto block list --registry <host/path>") ||
		strings.Count(got, "Next:") != 1 {
		t.Errorf("MCPText:\n%s", got)
	}
	plain := New(NoRegistry, "registry", "no registry").WithCLI("x").WithMCP("x")
	if plain.MCPText() != plain.Text() {
		t.Errorf("a refusal whose call is its command: %q", plain.MCPText())
	}
}

// TestDeliveryAbsent (cold test 10, C27): the one not-installed refusal
// carries the one sentence and points at pacto_capabilities, not at a
// delivery tool that would refuse the same way.
func TestDeliveryAbsent(t *testing.T) {
	r := DeliveryAbsent("cluster")
	if r.Code != DeliveryNotInstalled || r.Path != "cluster" || r.Message != DeliveryAbsentMessage || r.MCP != "pacto_capabilities" || !strings.Contains(r.CLI, "delivery.enabled=true") {
		t.Fatalf("%+v", r)
	}
}

// TestWarns: a refusal code and an info note marked Warning warn, an info
// note that only says what was not checked does not, and a code the catalog
// lacks warns (a budget never drops what it cannot judge).
func TestWarns(t *testing.T) {
	for c, want := range map[Code]bool{NameInvalid: true, CertificateNeverServed: true, AllowedListUnchecked: false, Code("NotInTheCatalog"): true} {
		if Warns(c) != want {
			t.Errorf("Warns(%s) = %v", c, !want)
		}
	}
}

// TestWarningNote: only an info note marked Warning is a warning finding;
// a refusal code, an info note that only says what was not checked and a
// code the catalog lacks are none (R15-fields: the served note's flag).
func TestWarningNote(t *testing.T) {
	for c, want := range map[Code]bool{ConformanceUnknown: true, CertificateNeverServed: true, NameInvalid: false, AllowedListUnchecked: false, Code("NotInTheCatalog"): false} {
		if WarningNote(c) != want {
			t.Errorf("WarningNote(%s) = %v", c, !want)
		}
	}
}

// TestPersonSentence: a code with a sentence reads it with {subject} the
// message's versioned subject (or "this block"), capitalised and ending in a
// period; a code without one reads "" (unified audit R18-11).
func TestPersonSentence(t *testing.T) {
	for _, tc := range []struct {
		code    Code
		message string
		want    string
	}{
		{PlanStale, "anything", ""},
		{AdapterNotConformant, "adapter/pg@1.2.0: no proof", "Pacto could not confirm that adapter/pg@1.2.0 passes its conformance checks, so a person on the platform team approves this binding before it is used."},
		{AdapterNotConformant, "no colon here", "Pacto could not confirm that this block passes its conformance checks, so a person on the platform team approves this binding before it is used."},
		{AdapterNotConformant, "a subject without digits: words", "Pacto could not confirm that this block passes its conformance checks, so a person on the platform team approves this binding before it is used."},
		{AdapterNotConformant, "too many words in v1 subject: words", "Pacto could not confirm that this block passes its conformance checks, so a person on the platform team approves this binding before it is used."},
	} {
		if got := PersonSentence(tc.code, tc.message); got != tc.want {
			t.Errorf("PersonSentence(%s, %q) = %q, want %q", tc.code, tc.message, got, tc.want)
		}
	}
}
