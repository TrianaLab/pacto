package fleet

import (
	"context"
	"encoding/json"
	"fmt"
	"reflect"
	"slices"
	"strings"
	"testing"
	"time"
)

func provisioningItems(t *testing.T, q *Query) []AttentionItem {
	t.Helper()
	return attentionOf(t, q, AttentionFilter{Category: categoryProvisioning}).Items
}

func staleAt(r *RawProvisioning) {
	old := fixedNow().Add(-3 * time.Hour)
	r.ObservedAt, r.AcceptedAt = old, &old
}

func TestProvisioningAttentionFailed(t *testing.T) {
	q := NewQuery(provisioningSnap(t, 0, mailFleet(notifier("1.0.0", false, "production")), []RawProvisioning{mailReport(failed)}))
	items := provisioningItems(t, q)
	if len(items) != 1 {
		t.Fatalf("items = %+v", items)
	}
	it := items[0]
	if it.Code != codeProvisioningFailed || it.Severity != severityError || it.Service != notifierKey || it.Entity.Label != "notifier" ||
		it.Label != "notifier: email-provider in production is Failed" || it.Source != "evidence-0" {
		t.Errorf("item = %+v", it)
	}
	for _, want := range []string{"aws (mail-1)", "production", "signed", fixedNow().Add(-time.Hour).Format(time.RFC3339)} {
		if !strings.Contains(it.Reason, want) {
			t.Errorf("reason %q lacks %q", it.Reason, want)
		}
	}
	if it.NextStep != "Check the status aws reports for mail-1; resize or delete follows a provision Operation where the provider's adapter runs, else the provider's tools" {
		t.Errorf("next step %q", it.NextStep)
	}
}

func TestProvisioningAttentionStale(t *testing.T) {
	q := NewQuery(provisioningSnap(t, 2*time.Hour, mailFleet(notifier("1.0.0", false, "production")), []RawProvisioning{mailReport(staleAt)}))
	items := provisioningItems(t, q)
	if len(items) != 1 || items[0].Code != codeProvisioningStale || items[0].Severity != severityWarning ||
		items[0].Label != "notifier: email-provider in production has a stale report" || !strings.Contains(items[0].Reason, "older than the provisioning window") {
		t.Errorf("items = %+v", items)
	}
}

func TestProvisioningAttentionStaleOlderRevisionIgnored(t *testing.T) {
	q := NewQuery(provisioningSnap(t, 2*time.Hour, mailFleet(notifier("1.0.0", false, "production"), notifier("1.1.0", false, "production")),
		[]RawProvisioning{mailReport(staleAt)}))
	if items := provisioningItems(t, q); len(items) != 0 {
		t.Errorf("a stale report about an older revision raised %+v", items)
	}
}

func TestProvisioningAttentionIgnoresNeverReported(t *testing.T) {
	q := NewQuery(provisioningSnap(t, 0, mailFleet(notifier("1.0.0", true, "production"))))
	if items := provisioningItems(t, q); len(items) != 0 {
		t.Errorf("never-reported uses raised %+v", items)
	}
	// A report that is neither Failed nor stale raises nothing either.
	q = NewQuery(provisioningSnap(t, 0, mailFleet(notifier("1.0.0", false, "production")), []RawProvisioning{mailReport()}))
	if items := provisioningItems(t, q); len(items) != 0 {
		t.Errorf("a Ready report raised %+v", items)
	}
}

func TestProvisioningAttentionUnsignedSaysSo(t *testing.T) {
	noRef := func(r *RawProvisioning) { r.Verified, r.ExternalRef = false, "" }
	q := NewQuery(provisioningSnap(t, 0, mailFleet(notifier("1.0.0", false, "production")), []RawProvisioning{mailReport(failed, noRef)}))
	items := provisioningItems(t, q)
	if len(items) != 1 || !strings.Contains(items[0].Reason, "aws reported Failed in production, unsigned") ||
		items[0].NextStep != "Check the status aws reports for this resource; resize or delete follows a provision Operation where the provider's adapter runs, else the provider's tools" {
		t.Errorf("items = %+v", items)
	}
}

func TestProvisioningAttentionEntryNamed(t *testing.T) {
	n := notifier("1.0.0", true)
	n.Bundle.Contract.Configurations = append(n.Bundle.Contract.Configurations, n.Bundle.Contract.Configurations[0])
	n.Bundle.Contract.Configurations[1].Name = "cache"
	q := NewQuery(provisioningSnap(t, 0, mailFleet(n), []RawProvisioning{report(dbReport, failed, func(r *RawProvisioning) { r.Environment = "" })}))
	items := provisioningItems(t, q)
	if len(items) != 1 || items[0].Label != "notifier: postgresql in default for db is Failed" {
		t.Errorf("items = %+v", items)
	}
}

func TestProvisioningAttentionRestricted(t *testing.T) {
	base := mailFleet(notifier("1.0.0", false, "production"))
	k := SourceKindKubernetes
	base.Targets = []RawTarget{
		{Scope: "hush", Kind: k, Name: "notifier", Service: "notifier", Domain: acme, Digest: testDigest(acme, "notifier", "1.0.0"), Compliance: StatusCompliant},
		{Scope: "shop", Kind: k, Name: "email-provider", Service: "email-provider", Domain: acme, Compliance: StatusCompliant},
	}
	q := NewQuery(provisioningSnap(t, 0, base, []RawProvisioning{mailReport(failed)}))
	if len(provisioningItems(t, q)) != 1 {
		t.Fatal("the unrestricted view raises the failed resource")
	}
	if items := provisioningItems(t, q.Restrict(anyCluster(func(ns string) bool { return ns != "hush" }), anyClusterKind(nil))); len(items) != 0 {
		t.Errorf("a hidden consumer's report raised %+v", items)
	}
}

func TestProvisioningAttentionHiddenProviderStillRaised(t *testing.T) {
	r := hiddenMailFleet(t, "", mailReport(failed))
	items := provisioningItems(t, r)
	if len(items) != 1 || items[0].Code != codeProvisioningFailed || items[0].Label != "notifier: a hidden provider in production is Failed" ||
		!strings.Contains(items[0].Reason, hiddenMessage) || items[0].NextStep != "Ask the provider's owner to check this resource; resize or delete follows a provision Operation where the provider's adapter runs, else the provider's tools" {
		t.Fatalf("items = %+v", items)
	}
	b, err := json.Marshal(items)
	if err != nil {
		t.Fatal(err)
	}
	for _, leak := range []string{string(NewServiceKeyDomain(acme, "email-provider")), "email-provider", "aws", "mail-1"} {
		if strings.Contains(string(b), leak) {
			t.Errorf("hidden provider item leaks %q: %s", leak, b)
		}
	}
}

func TestStatusIncludesProvisioning(t *testing.T) {
	q := NewQuery(provisioningSnap(t, 0, mailFleet(notifier("1.0.0", false, "production")), []RawProvisioning{mailReport(failed)}))
	has := func(sq StatusQuery) bool {
		return slices.ContainsFunc(q.Status(sq).Items, func(it StatusItem) bool { return it.Code == codeProvisioningFailed })
	}
	if !has(StatusQuery{NeedsAttention: true}) || !has(StatusQuery{}) {
		t.Error("status omits the failed resource")
	}
	if has(StatusQuery{NonCompliant: true}) {
		t.Error("the non-compliant filter returns the failed resource")
	}
}

func TestProvisioningAttentionSkipsGoldenPath(t *testing.T) {
	path := notifier("1.0.0", false, "production")
	path.Bundle.Contract.Service.Template = templated("x", "1.0.0").Service.Template
	q := NewQuery(provisioningSnap(t, 0, mailFleet(path), []RawProvisioning{mailReport(failed)}))
	if items := provisioningItems(t, q); len(items) != 0 {
		t.Errorf("a golden path raised %+v", items)
	}
}

func TestFailedResourceLeavesServiceStatus(t *testing.T) {
	base := func() *Collection {
		c := mailFleet(notifier("1.0.0", false, "production"))
		c.Targets = []RawTarget{{Scope: "shop", Kind: SourceKindKubernetes, Name: "notifier", Service: "notifier", Domain: acme,
			Digest: testDigest(acme, "notifier", "1.0.0"), Compliance: StatusCompliant}}
		return c
	}
	state := func(q *Query) string {
		s := q.Overview().Summary
		return fmt.Sprintf("%v %d %d %d", q.snap.Services[ServiceKey(notifierKey)].Status, s.CompliantTargets, s.NonCompliantTargets, s.UnknownTargets)
	}
	without := state(NewQuery(provisioningSnap(t, 0, base())))
	with := NewQuery(provisioningSnap(t, 0, base(), []RawProvisioning{mailReport(failed)}))
	if len(provisioningItems(t, with)) != 1 {
		t.Fatal("the failed report raised no item")
	}
	if got := state(with); got != without {
		t.Errorf("a failed resource changed the service status: %q, want %q", got, without)
	}
}

func TestAttentionCategoryOrderHasProvisioning(t *testing.T) {
	cats := AttentionCategoriesList()
	if i := slices.Index(cats, categoryProvisioning); i < 1 || cats[i-1] != categoryHealth {
		t.Errorf("provisioning is not right after health: %v", cats)
	}
}

func TestProvisioningAttentionSortedAndCountedOnOverview(t *testing.T) {
	staging := func(r *RawProvisioning) { r.Environment = "staging" }
	q := NewQuery(provisioningSnap(t, 0, mailFleet(notifier("1.0.0", false, "staging", "production")),
		[]RawProvisioning{mailReport(failed, staging), mailReport(failed)}))
	items := provisioningItems(t, q)
	if len(items) != 2 || items[0].Label != "notifier: email-provider in production is Failed" ||
		items[1].Label != "notifier: email-provider in staging is Failed" {
		t.Fatalf("items = %+v", items)
	}
	if got := q.servicesNeedingAttention(items); got != 1 {
		t.Errorf("servicesNeedingAttention = %d, want notifier only", got)
	}
}

// expiresIn sets the report's expiry d after the snapshot's clock.
func expiresIn(d time.Duration) func(*RawProvisioning) {
	return func(r *RawProvisioning) { at := fixedNow().Add(d); r.ExpiresAt = &at }
}

func TestProvisioningExpiringWarning(t *testing.T) {
	q := NewQuery(provisioningSnap(t, 0, mailFleet(notifier("1.0.0", false, "production")), []RawProvisioning{mailReport(expiresIn(5 * 24 * time.Hour))}))
	items := provisioningItems(t, q)
	when := fixedNow().Add(5 * 24 * time.Hour).UTC().Format(time.RFC3339)
	if len(items) != 1 || items[0].Code != codeProvisioningExpiring || items[0].Severity != severityWarning ||
		items[0].Label != "notifier: email-provider in production expires "+when || !strings.Contains(items[0].Reason, "expires "+when) {
		t.Fatalf("items = %+v", items)
	}
	// Outside the window nothing is raised.
	q = NewQuery(provisioningSnap(t, 0, mailFleet(notifier("1.0.0", false, "production")), []RawProvisioning{mailReport(expiresIn(15 * 24 * time.Hour))}))
	if items := provisioningItems(t, q); len(items) != 0 {
		t.Errorf("an expiry in 15 days raised %+v", items)
	}
}

func TestProvisioningExpiredError(t *testing.T) {
	q := NewQuery(provisioningSnap(t, 0, mailFleet(notifier("1.0.0", false, "production")), []RawProvisioning{mailReport(expiresIn(-time.Minute))}))
	items := provisioningItems(t, q)
	when := fixedNow().Add(-time.Minute).UTC().Format(time.RFC3339)
	if len(items) != 1 || items[0].Code != codeProvisioningExpiring || items[0].Severity != severityError ||
		items[0].Summary != "Resource expired" || items[0].Label != "notifier: email-provider in production expired "+when {
		t.Fatalf("items = %+v", items)
	}
	// A Failed resource raises Failed, even when it also expired.
	q = NewQuery(provisioningSnap(t, 0, mailFleet(notifier("1.0.0", false, "production")), []RawProvisioning{mailReport(failed, expiresIn(-time.Minute))}))
	if items := provisioningItems(t, q); len(items) != 1 || items[0].Code != codeProvisioningFailed || !strings.Contains(items[0].Reason, "expires "+when) {
		t.Errorf("items = %+v", items)
	}
}

func TestProvisioningFailedCarriesReportReason(t *testing.T) {
	why := func(r *RawProvisioning) { r.Reason = "issuer letsencrypt refused the order" }
	q := NewQuery(provisioningSnap(t, 0, mailFleet(notifier("1.0.0", false, "production")), []RawProvisioning{mailReport(failed, why)}))
	items := provisioningItems(t, q)
	if len(items) != 1 || !strings.HasSuffix(items[0].Reason, "; issuer letsencrypt refused the order") {
		t.Fatalf("items = %+v", items)
	}
	// A hidden provider's adapter words stay out, as its name does.
	r := hiddenMailFleet(t, "", mailReport(failed, why, expiresIn(time.Hour)))
	items = provisioningItems(t, r)
	if len(items) != 1 || strings.Contains(items[0].Reason, "letsencrypt") || !strings.Contains(items[0].Reason, "expires ") {
		t.Errorf("hidden items = %+v", items)
	}
}

// TestProvisioningNotReadyNamesReason: a current report that says
// Provisioning with the provider's reason (a composition's Composed False
// reason) raises PROVISIONING_NOT_READY naming it; Provisioning with no
// reason and a Ready report with one raise nothing, a stale one raises
// PROVISIONING_STALE, and a hidden provider's report raises nothing: its
// words are the only signal and the restricted view drops them.
func TestProvisioningNotReadyNamesReason(t *testing.T) {
	notReady := func(r *RawProvisioning) {
		r.Phase, r.Reason = "Provisioning", "SecurityPolicyNotServed: Envoy Gateway SecurityPolicy API not served"
	}
	q := NewQuery(provisioningSnap(t, 0, mailFleet(notifier("1.0.0", false, "production")), []RawProvisioning{mailReport(notReady)}))
	items := provisioningItems(t, q)
	if len(items) != 1 || items[0].Code != codeProvisioningNotReady || items[0].Severity != severityWarning || items[0].Summary != "Resource is not ready" ||
		items[0].Label != "notifier: email-provider in production is not ready: SecurityPolicyNotServed: Envoy Gateway SecurityPolicy API not served" ||
		!strings.HasSuffix(items[0].Reason, "; SecurityPolicyNotServed: Envoy Gateway SecurityPolicy API not served") {
		t.Fatalf("items = %+v", items)
	}
	for name, mods := range map[string][]func(*RawProvisioning){
		"no reason": {func(r *RawProvisioning) { r.Phase = "Provisioning" }},
		"ready":     {notReady, func(r *RawProvisioning) { r.Phase = "Ready" }},
		"stale":     {notReady, staleAt},
	} {
		q := NewQuery(provisioningSnap(t, 2*time.Hour, mailFleet(notifier("1.0.0", false, "production")), []RawProvisioning{mailReport(mods...)}))
		items := provisioningItems(t, q)
		var codes []string
		for _, it := range items {
			codes = append(codes, it.Code)
		}
		if want := map[string][]string{"stale": {codeProvisioningStale}}[name]; !slices.Equal(codes, want) {
			t.Errorf("%s: codes %v, want %v", name, codes, want)
		}
	}
	if items := provisioningItems(t, hiddenMailFleet(t, "", mailReport(notReady))); len(items) != 0 {
		t.Errorf("hidden items = %+v", items)
	}
}

// TestResolveStagesFindsNone: no finder, an item with no action and a
// Stage the finder does not find leave every action as it was.
func TestResolveStagesFindsNone(t *testing.T) {
	q := NewQuery(provisioningSnap(t, 0, mailFleet(notifier("1.0.0", false, "production")), []RawProvisioning{mailReport(failed)}))
	items := provisioningItems(t, q)
	ResolveStages(t.Context(), items, nil)
	ResolveStages(t.Context(), append(items, AttentionItem{}), func(context.Context, string, string) (string, string, bool) { return "", "", false })
	if a := items[0].NextAction; a.Args != nil || a.stage == nil {
		t.Errorf("a Stage nobody found completed the action: %+v", a)
	}
}

// TestProvisionNextAction: a failed resource's fix is a provision Operation
// on the Stage of its consumer in its environment. The call names its tool
// only once ResolveStages found that Stage, with the exact arguments; a
// Stage nobody found, a server without the tool, a hidden provider and a
// stale report name none.
func TestProvisionNextAction(t *testing.T) {
	q := NewQuery(provisioningSnap(t, 0, mailFleet(notifier("1.0.0", false, "production")), []RawProvisioning{mailReport(failed)}))
	all := func(string) bool { return true }
	items := provisioningItems(t, q)
	if a := items[0].NextAction; a == nil || a.Verb != "provision" || a.CLI != "pacto delivery status --service notifier" {
		t.Fatalf("action = %+v", a)
	}
	unresolved := slices.Clone(items)
	KeepServedTools(unresolved, all)
	if a := unresolved[0].NextAction; a.Tool != "" || a.Args != nil || a.CLI == "" {
		t.Errorf("a Stage nobody found named a tool: %+v", a)
	}
	var asked [][2]string
	items = append(items, items[0]) // the same Stage twice is asked once
	ResolveStages(t.Context(), items, func(_ context.Context, service, env string) (string, string, bool) {
		asked = append(asked, [2]string{service, env})
		return "shop", "notifier-prod", true
	})
	KeepServedTools(items, all)
	want := &NextAction{Verb: "provision", Tool: "pacto_delivery_operation_plan", CLI: "pacto delivery plan --type provision --stage notifier-prod -n shop",
		Args: &OperationArgs{Type: "delivery.pacto.trianalab.io/provision", Namespace: "shop", Stage: "notifier-prod"}}
	if !slices.Equal(asked, [][2]string{{"notifier", "production"}}) || !reflect.DeepEqual(items[0].NextAction, want) || !reflect.DeepEqual(items[1].NextAction, want) {
		t.Errorf("asked %v, action %+v", asked, items[0].NextAction)
	}
	KeepServedTools(items, NoTools)
	if a := items[0].NextAction; a.Tool != "" || a.Args != nil {
		t.Errorf("a server without the tool named it: %+v", a)
	}
	if items := provisioningItems(t, hiddenMailFleet(t, "", mailReport(failed))); items[0].NextAction != nil {
		t.Errorf("a hidden provider's item carries %+v", items[0].NextAction)
	}
	stale := NewQuery(provisioningSnap(t, 2*time.Hour, mailFleet(notifier("1.0.0", false, "production")), []RawProvisioning{mailReport(staleAt)}))
	if items := provisioningItems(t, stale); items[0].NextAction != nil {
		t.Errorf("a stale report carries %+v", items[0].NextAction)
	}
	if provisionAction("x", "") != nil {
		t.Error("an unknown environment made an action")
	}
}
