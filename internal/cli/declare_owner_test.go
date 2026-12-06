package cli

import (
	"errors"
	"strings"
	"testing"

	"github.com/spf13/viper"

	"github.com/trianalab/pacto/v4/internal/app"
	"github.com/trianalab/pacto/v4/pkg/delivery"
	"github.com/trianalab/pacto/v4/pkg/refusal"
)

// TestDeclareRefusedPrintsSentence: an owner refusal reads as refused: with
// its code, the approved sentence and the next command, and exits as every
// declare refusal does.
func TestDeclareRefusedPrintsSentence(t *testing.T) {
	noKube(t)
	var got app.DeclareRequest
	msg := "service.owner is attested as team payments (CODEOWNERS:7 at a1b2c3, signed by github.com/acme/invoices/.github/workflows/ci.yml); " +
		"only payments members or default approvers (platform-admins) may set it"
	refused := &app.DeclareError{Code: delivery.OwnerSignerNotAllowed, Message: msg, CLI: "pacto block plan service --start workload:invoices --registry r"}
	fail := func(app.DeclareRequest) (*app.DeclareResult, error) { return &app.DeclareResult{}, refused }
	_, _, err := runRoot(t, declareDeps(t, &got, nil, refused, fail), nil, "block", "publish", "service", "--start", "workload:invoices")
	if r, ok := refusal.As(err); !ok || r.Text() != "refused: OWNER_SIGNER_NOT_ALLOWED\n  "+msg+"\n  Next: pacto block plan service --start workload:invoices --registry r" || jsonExitOf(err).Code != 1 {
		t.Fatalf("%v", err)
	}
}

// TestDeclareRefusesLocalOwnerPolicy: pacto block plan takes no owner policy
// file; its owner policy comes only from the signed target snapshots.
func TestDeclareRefusesLocalOwnerPolicy(t *testing.T) {
	noKube(t)
	var got app.DeclareRequest
	if _, _, err := runRoot(t, declareDeps(t, &got, nil, nil, nil), nil, "block", "plan", "service", "--start", "workload:invoices", "--owner-policy", "p.json"); err == nil ||
		!strings.Contains(err.Error(), "unknown flag: --owner-policy") {
		t.Fatal(err)
	}
}

// TestDeclareDeliveryTrustReachesThePolicy: --delivery-trust on pacto
// declare and on a stdio pacto mcp is the trust the owner policy's target
// snapshots are verified with, as on every other command.
func TestDeclareDeliveryTrustReachesThePolicy(t *testing.T) {
	noKube(t)
	var got app.DeclareRequest
	if _, _, err := runRoot(t, declareDeps(t, &got, &app.DeclarePlan{}, nil, nil), nil, "block", "plan", "service", "--start", "workload:invoices", "--delivery-trust", "trust.yaml"); err != nil ||
		got.DeliveryTrust != "trust.yaml" {
		t.Fatalf("%v %q", err, got.DeliveryTrust)
	}
}

// TestDashboardOwnerPolicyEnv reads PACTO_DASHBOARD_OWNER_POLICY, the mount
// the operator configures.
func TestDashboardOwnerPolicyEnv(t *testing.T) {
	t.Setenv("PACTO_DASHBOARD_OWNER_POLICY", "/etc/pacto/owner-policy/policy.json")
	v := viper.New()
	v.SetEnvPrefix("PACTO")
	v.SetEnvKeyReplacer(strings.NewReplacer("-", "_", ".", "_"))
	v.AutomaticEnv()
	newDashboardCommand(app.NewService(nil, nil), v, "test", defaultDeps())
	if got := v.GetString("dashboard.owner-policy"); got != "/etc/pacto/owner-policy/policy.json" {
		t.Errorf("dashboard.owner-policy = %q", got)
	}
}

// TestMCPOwnerPolicyFlagRefusedOnStdio: a stdio server never reads an owner
// policy file; an HTTP server takes its mount.
func TestMCPOwnerPolicyFlagRefusedOnStdio(t *testing.T) {
	svc := app.NewService(nil, nil)
	for _, c := range []struct {
		args []string
		want error
	}{
		{[]string{"--owner-policy", "p.json"}, errOwnerPolicyOverStdio},
		{[]string{"--owner-policy", "p.json", "-t", "http", "--host", "0.0.0.0"}, nil},
	} {
		cmd := newMCPCommand(svc, "v", defaultDeps())
		cmd.SetArgs(c.args)
		cmd.SetOut(&strings.Builder{})
		cmd.SetErr(&strings.Builder{})
		err := cmd.Execute()
		if c.want != nil && !errors.Is(err, c.want) || c.want == nil && (err == nil || errors.Is(err, errOwnerPolicyOverStdio)) {
			t.Fatalf("%v: %v", c.args, err)
		}
	}
	if svc.OwnerPolicyPath != "p.json" {
		t.Fatalf("OwnerPolicyPath = %q", svc.OwnerPolicyPath)
	}
}
