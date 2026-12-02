package cli

import (
	"bytes"
	"context"
	"encoding/json"
	"strings"
	"testing"
	"time"

	"github.com/spf13/cobra"

	"github.com/trianalab/pacto/v4/internal/app"
	"github.com/trianalab/pacto/v4/pkg/fleet"
)

// costFleet has one EUR and one USD cost source and one that was not read.
func costFleet(t *testing.T) *fleet.Query {
	t.Helper()
	at := time.Date(2026, 12, 1, 0, 0, 0, 0, time.UTC)
	spend := func(env string, amount float64, currency string, idle bool) fleet.RawSpend {
		return fleet.RawSpend{Service: "a", Environment: env, Amount: amount, Currency: currency, Window: "7d", Idle: idle, ObservedAt: at}
	}
	snap, err := fleet.Build(context.Background(), fleet.BuildOptions{Now: func() time.Time { return at }},
		fleet.NewMemorySource("eu", fleet.SourceKindCost, &fleet.Collection{Advisory: true,
			Spend: []fleet.RawSpend{spend("prod", 1.5, "EUR", false), spend("", 2, "EUR", true), spend("staging", 4, "EUR", false)}}),
		fleet.NewMemorySource("us", fleet.SourceKindCost, &fleet.Collection{Advisory: true, Spend: []fleet.RawSpend{spend("prod", 3, "USD", false)}}),
		fleet.NewMemorySource("down", fleet.SourceKindCost, &fleet.Collection{Advisory: true, State: &fleet.SourceState{Status: fleet.SourceUnavailable}}))
	if err != nil {
		t.Fatal(err)
	}
	return fleet.NewQuery(snap)
}

func runCost(t *testing.T, q *fleet.Query, args ...string) (string, string, error) {
	t.Helper()
	orig := buildQuery
	t.Cleanup(func() { buildQuery = orig })
	buildQuery = func(*cobra.Command, *app.Service) (*fleet.Query, error) {
		if q == nil {
			return nil, context.Canceled
		}
		return q, nil
	}
	t.Setenv("PACTO_NO_UPDATE_CHECK", "1")
	root := NewRootCommand(app.NewService(nil, nil), VersionInfo{Version: "test"})
	root.SetArgs(append([]string{"fleet", "cost"}, args...))
	var out, errb bytes.Buffer
	root.SetOut(&out)
	root.SetErr(&errb)
	err := root.Execute()
	return out.String(), errb.String(), err
}

func TestFleetCostText(t *testing.T) {
	out, errOut, err := runCost(t, costFleet(t), "--by", "environment", "--page-size", "1")
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"source down", "unavailable", "ENVIRONMENT", "staging", "4.00 EUR", "idle", "2.00 EUR", "managed", "1 of 2 rows shown"} {
		if !strings.Contains(out, want) {
			t.Errorf("text lacks %q:\n%s", want, out)
		}
	}
	if !strings.Contains(errOut, "was not read") {
		t.Errorf("no partial warning: %q", errOut)
	}
	if strings.Contains(out, "€") || strings.Contains(out, "$") {
		t.Errorf("a currency symbol was rendered:\n%s", out)
	}
	out, _, _ = runCost(t, costFleet(t))
	if !strings.Contains(out, "unattributed  5.50 EUR, 3.00 USD") {
		t.Errorf("service text:\n%s", out)
	}
}

func TestFleetCostJSONPages(t *testing.T) {
	out, _, err := runCost(t, costFleet(t), "--by", "environment", "--page-size", "1", "--output-format", "json")
	if err != nil {
		t.Fatal(err)
	}
	var res struct {
		Items      []fleet.CostRow `json:"items"`
		NextCursor string          `json:"nextCursor"`
	}
	if err := json.Unmarshal([]byte(out), &res); err != nil || len(res.Items) != 1 || res.NextCursor == "" {
		t.Fatalf("page %s, %v", out, err)
	}
	if out, _, err = runCost(t, costFleet(t), "--by", "environment", "--cursor", res.NextCursor, "--output-format", "json"); err != nil || !strings.Contains(out, `"key"`) {
		t.Errorf("next page %s, %v", out, err)
	}
}

func TestFleetCostRefusals(t *testing.T) {
	if _, _, err := runCost(t, nil); err == nil {
		t.Error("an unread fleet was answered")
	}
	if _, _, err := runCost(t, costFleet(t), "--by", "team"); err == nil {
		t.Error("an unknown dimension was answered")
	}
	if _, _, err := runCost(t, costFleet(t), "--cursor", "bogus"); err == nil {
		t.Error("a bogus cursor was answered")
	}
	out, _, _ := runCost(t, fleet.NewQuery(&fleet.FleetSnapshot{}))
	if !strings.Contains(out, "No cost source") {
		t.Errorf("no source text:\n%s", out)
	}
}

func TestOpenCostFlag(t *testing.T) {
	t.Setenv(openCostTokenEnv, "tok")
	cmd := &cobra.Command{}
	addFleetSourceFlags(cmd.Flags())
	if openCostSpecs(&cobra.Command{}) != nil {
		t.Error("a command without the flag read sources")
	}
	f := cmd.Flags().Lookup("opencost").Value.(*openCostFlag)
	if err := f.Replace([]string{"name=eu,url=https://oc.example,currency=EUR", "name=us,url=http://oc.us:9003"}); err != nil {
		t.Fatal(err)
	}
	specs := openCostSpecs(cmd)
	if len(specs) != 2 || specs[0].Currency != "EUR" || specs[1].Token != "tok" || f.Type() != "stringArray" ||
		len(f.GetSlice()) != 2 || !strings.Contains(f.String(), "name=us") {
		t.Errorf("specs %+v", specs)
	}
	if err := f.Append("name=x,url=https://x.example"); err != nil || len(f.GetSlice()) != 3 {
		t.Errorf("append: %v", err)
	}
	for _, bad := range []string{"url=https://x.example", "name=a,url=ftp://x", "name=a,url=https://x,currency=eur", "name=a,token=x"} {
		if err := f.Set(bad); err == nil {
			t.Errorf("%q was accepted", bad)
		}
	}
	if err := f.Replace([]string{"name=a"}); err == nil {
		t.Error("a source with no URL was accepted")
	}
}
