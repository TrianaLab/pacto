package cli

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"strings"
	"testing"

	"github.com/spf13/cobra"
	"k8s.io/client-go/rest"

	"github.com/trianalab/pacto/v5/pkg/dashboard"
	"github.com/trianalab/pacto/v5/pkg/delivery"
)

// TestDeliveryViewCommandsMatchRoutes: each view command prints the
// dashboard route's answer, with each flag passed as the route's parameter.
func TestDeliveryViewCommandsMatchRoutes(t *testing.T) {
	d := readDeps(nil)
	id := baseDashboardIdentity(&rest.Config{Host: "https://k"}, d, nil, delivery.PolicyNamespace)
	api := newDashDelivery(id, actFor(t, d), "")
	h := dashboard.NewServer(dashboard.Options{Delivery: func(*http.Request) (dashboard.DeliveryAPI, error) { return api, nil }}).APIHandler()
	for _, run := range []struct {
		args  []string
		route string
	}{
		{[]string{"inbox"}, "inbox"},
		{[]string{"inbox", "--held", "1", "--except", "prod", "--except", "", "--q", "pay"}, "inbox?held=1&except=prod&except=&q=pay"},
		{[]string{"environments", "--environment", "staging"}, "environments?environment=staging"},
		{[]string{"autonomy"}, "autonomy"},
		{[]string{"published"}, "published"},
		{[]string{"refusals"}, "refusals"},
		{[]string{"caller"}, "caller"},
		// RC10: the step evaluation, of one service and every blocked step, is the dashboard's own answer
		{[]string{"steps", "payments"}, "steps?service=payments"},
		{[]string{"steps", "--blocked"}, "steps?blocked=true"},
	} {
		out, err := runDelivery(t, d, "text", run.args...)
		expect(t, err == nil, "%v: %v", run.args, err)
		sameAnswer(t, run.route, out, routeBody(t, h, context.Background(), "/api/delivery/"+run.route), "asOf")
	}
	// -n scopes the view as the dashboard's --namespace does.
	out, _ := runDelivery(t, d, "json", "environments", "-n", "staging")
	expect(t, listingOf(t, out).Completeness == "complete" && strings.Contains(out, "orders-staging") && !strings.Contains(out, "payments-prod"),
		"-n staging: %s", out)
}

func TestDeliveryViewCommandsFail(t *testing.T) {
	_, err := runDelivery(t, deliveryDeps("alice", errors.New("no kubeconfig")), "text", "inbox")
	wantErr(t, err, "no kubeconfig")
	d := readDeps(nil)
	d.served = func(*rest.Config, string) (bool, error) { return false, nil }
	_, err = runDelivery(t, d, "text", "published")
	wantErr(t, err, "DeliveryNotInstalled")
}

// TestDeliveryViewHelpSaysWhatIsLeftOut: a namespace the caller's access
// review filters out is left out without being named, so the help never
// promises unreadable names every namespace the caller cannot read.
func TestDeliveryViewHelpSaysWhatIsLeftOut(t *testing.T) {
	long := newDeliveryViewCommand(nil, readDeps(nil), "environments", "").Long
	expect(t, strings.Contains(long, "leaves out, without naming them, those outside your permissions") &&
		!strings.Contains(long, "every namespace you can list"), "help: %s", long)
}

// TestDeliveryTrustView: pacto delivery trust prints the trust route's
// answer, flags passed as its parameters.
func TestDeliveryTrustView(t *testing.T) {
	d := readDeps(nil)
	id := baseDashboardIdentity(&rest.Config{Host: "https://k"}, d, nil, delivery.PolicyNamespace)
	api := newDashDelivery(id, actFor(t, d), "")
	h := dashboard.NewServer(dashboard.Options{Delivery: func(*http.Request) (dashboard.DeliveryAPI, error) { return api, nil }}).APIHandler()
	out, err := runDelivery(t, d, "json", "trust", "--limit", "5")
	expect(t, err == nil && strings.Contains(out, `"ruleSource"`), "trust: %s %v", out, err)
	sameAnswer(t, "trust", out, routeBody(t, h, context.Background(), "/api/delivery/trust?limit=5"), "asOf")
}

// TestDeliveryTrustPositionalService: the one optional argument of
// pacto delivery trust is --service; a second is refused.
func TestDeliveryTrustPositionalService(t *testing.T) {
	d := readDeps(nil)
	id := baseDashboardIdentity(&rest.Config{Host: "https://k"}, d, nil, delivery.PolicyNamespace)
	api := newDashDelivery(id, actFor(t, d), "")
	h := dashboard.NewServer(dashboard.Options{Delivery: func(*http.Request) (dashboard.DeliveryAPI, error) { return api, nil }}).APIHandler()
	out, err := runDelivery(t, d, "json", "trust", "payments")
	expect(t, err == nil, "trust payments: %v", err)
	sameAnswer(t, "trust payments", out, routeBody(t, h, context.Background(), "/api/delivery/trust?service=payments"), "asOf")
	_, err = runDelivery(t, d, "json", "trust", "payments", "orders")
	wantErr(t, err, "accepts at most 1 arg")
	_, err = runDelivery(t, d, "json", "trust", "payments", "--service", "orders")
	wantErr(t, err, "give the service once")
	out, err = runDelivery(t, d, "json", "trust", "payments", "--service", "payments")
	expect(t, err == nil, "trust payments --service payments: %v", err)
	sameAnswer(t, "trust payments --service payments", out, routeBody(t, h, context.Background(), "/api/delivery/trust?service=payments"), "asOf")
	_, err = runDelivery(t, d, "json", "published", "payments")
	wantErr(t, err, "unknown command")
}

// TestDeliveryViewPagesWithCursor: a paged view takes --cursor and
// --page-size as pacto_delivery_<route> does: the answer says pinned false
// and its nextCursor reads the next page; the inbox keeps its section
// offsets.
func TestDeliveryViewPagesWithCursor(t *testing.T) {
	d := readDeps(nil)
	out, err := runDelivery(t, d, "json", "environments", "--page-size", "1")
	var p1 struct {
		Pinned     *bool  `json:"pinned"`
		NextCursor string `json:"nextCursor"`
		Page       struct {
			Total, Offset int
		} `json:"page"`
	}
	expect(t, err == nil && json.Unmarshal([]byte(out), &p1) == nil && p1.Pinned != nil && !*p1.Pinned && p1.NextCursor != "" && p1.Page.Total > 1,
		"page 1: %v %s", err, out)
	out, err = runDelivery(t, d, "json", "environments", "--page-size", "1", "--cursor", p1.NextCursor)
	var p2 struct {
		Page struct{ Offset int } `json:"page"`
	}
	expect(t, err == nil && json.Unmarshal([]byte(out), &p2) == nil && p2.Page.Offset == 1, "page 2: %v %s", err, out)
	_, err = runDelivery(t, d, "json", "environments", "--cursor", p1.NextCursor, "--tier", "prod")
	expect(t, err != nil, "a cursor for other flags is refused")
	expect(t, newDeliveryViewCommand(nil, d, "inbox", "").Flags().Lookup("cursor") == nil, "the inbox takes no cursor")
}

// TestRefusalsPromptOfAnUnreadableView: --agent-prompt on a refusals view
// that does not parse fails instead of printing nothing.
func TestRefusalsPromptOfAnUnreadableView(t *testing.T) {
	cmd := &cobra.Command{}
	cmd.Flags().Bool("agent-prompt", true, "")
	if err := printDeliveryView(cmd, "refusals", []byte("{")); err == nil {
		t.Fatal("an unreadable refusals view printed its prompts")
	}
}
