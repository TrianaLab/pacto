package facts

import (
	"context"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/trianalab/pacto/v5/pkg/contract"
	"github.com/trianalab/pacto/v5/pkg/fleet"
)

// previewFleet is shop previewed in preview-soon (ending in 30 minutes) and preview-later (ending in a day), both signed by
// dev@acme.io and both running, as of now; each revision also declares qa-temp, a temporary environment that is no preview.
func previewFleet(t *testing.T, now time.Time) *fleet.Query {
	t.Helper()
	var revs []fleet.RawRevision
	var targets []fleet.RawTarget
	for i, p := range []struct {
		env string
		ttl time.Duration
	}{{"preview-soon", 30 * time.Minute}, {"preview-later", 24 * time.Hour}} {
		v := "1.0.0-preview." + strings.TrimPrefix(p.env, "preview-")
		c := &contract.Contract{PactoVersion: "2.6", Service: contract.Service{Name: "shop", Version: v},
			Environments: []contract.Environment{{Name: "staging", Lifetime: contract.EnvironmentPersistent}, {Name: p.env, Lifetime: contract.EnvironmentTemporary, Expires: now.Add(p.ttl).Format(time.RFC3339)},
				{Name: "qa-temp", Lifetime: contract.EnvironmentTemporary, Expires: now.Add(time.Hour).Format(time.RFC3339)}}}
		digest := "sha256:" + strings.Repeat(string(rune('a'+i)), 64)
		revs = append(revs, fleet.RawRevision{Bundle: &contract.Bundle{Contract: c}, Domain: "acme", RequestedRef: "oci://reg.io/acme/shop:" + v, ResolvedRef: "oci://reg.io/acme/shop@" + digest, Digest: digest,
			Provenance: &fleet.BundleProvenance{Signature: fleet.BundleSignature{Status: fleet.SignatureVerified, Signer: "dev@acme.io"}, Signers: []fleet.VerifiedSigner{{Subject: "dev@acme.io"}}}})
		targets = append(targets, fleet.RawTarget{Scope: p.env, Kind: fleet.SourceKindKubernetes, Name: "shop", Service: "shop", Domain: "acme", Digest: digest, ResolvedRef: "oci://reg.io/acme/shop@" + digest,
			Compliance: fleet.StatusCompliant, Labels: map[string]string{fleet.TargetEnvironmentLabel: p.env}})
	}
	snap, err := fleet.Build(context.Background(), fleet.BuildOptions{Now: func() time.Time { return now }},
		fleet.NewMemorySource("oci", "oci", &fleet.Collection{Revisions: revs}), fleet.NewMemorySource("hub", fleet.SourceKindKubernetes, &fleet.Collection{Targets: targets}))
	if err != nil {
		t.Fatal(err)
	}
	return fleet.NewQuery(snap)
}

// TestTodoReviewPreview: a preview the caller asked for that ends within the hour is a Review row of their own To do,
// with its readiness, the seconds it has left, its service and the environment it previews from; one that is neither ready
// nor ending soon, one somebody else asked for, another team's slice and one service's slice list none.
func TestTodoReviewPreview(t *testing.T) {
	now := time.Date(2026, 11, 20, 9, 0, 0, 0, time.UTC)
	q := previewFleet(t, now)
	in := func(user string) Input {
		return Input{Q: q, Live: &Live{Drafts: func() ([]Draft, error) { return nil, nil }, Caller: &Caller{Mode: "shared", User: user, Teams: []string{"team:shop"}}}}
	}
	rows, known, err := rowsOf(todoReview)(in("dev@acme.io"), Scope{})
	i := slices.IndexFunc(rows, func(r string) bool { return strings.HasPrefix(r, "preview:") })
	if err != nil || !known || i < 0 || rows[i] != "preview:preview-soon false 1800 shop staging" {
		t.Fatalf("todo.review = %v %v %v, want the row of preview-soon only", rows, known, err)
	}
	if slices.ContainsFunc(rows, func(r string) bool { return strings.HasPrefix(r, "preview:qa-temp") }) {
		t.Errorf("a temporary environment that is no preview asks something: %v", rows)
	}
	if slices.ContainsFunc(rows, func(r string) bool { return strings.HasPrefix(r, "preview:preview-later") }) {
		t.Errorf("a preview neither ready nor ending soon asks something: %v", rows)
	}
	for _, c := range []struct {
		user string
		s    Scope
	}{{"ann@acme.io", Scope{}}, {"dev@acme.io", Scope{Team: "team:orders"}}, {"dev@acme.io", Scope{Service: "shop"}}, {"", Scope{}}} {
		if rows, _, _ := rowsOf(todoReview)(in(c.user), c.s); slices.ContainsFunc(rows, func(r string) bool { return strings.HasPrefix(r, "preview:") }) {
			t.Errorf("%q over %+v lists a preview: %v", c.user, c.s, rows)
		}
	}
}
