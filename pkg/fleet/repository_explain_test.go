package fleet

import (
	"errors"
	"slices"
	"testing"

	"github.com/trianalab/pacto/v4/pkg/contract"
)

// explainRepoFleet: invoices names github.com/acme/invoices with no CI (a
// gap), payments is published from github.com/Acme/x by the pacto-actions
// workflow and orders is named by no repository.
func explainRepoFleet(t *testing.T) *Query {
	t.Helper()
	return ciRepoFleet(t,
		ciRepoSvc{name: "invoices", ns: "shop", prov: unsignedProv(), repo: named(invoiceURL, contract.RepositoryRungImageLabel)},
		ciRepoSvc{name: "payments", team: "pay", ns: "shop", prov: ciRepoSigned(acmeX, v2Signer)},
		ciRepoSvc{name: "orders", ns: "shop", prov: unsignedProv()})
}

// Explain covers a repository: its caller and why, its adoption gap worded
// with how the service names it and what the answer cannot tell.
func TestExplainRepository(t *testing.T) {
	res, err := explainRepoFleet(t).ExplainWith("github.com/acme/invoices", KindRepository, &RelatedQuery{})
	if err != nil {
		t.Fatal(err)
	}
	if res.Kind != string(KindRepository) || res.Subject != "github.com/acme/invoices" || res.Status != PlanUnknown || res.Meta.Completeness != CompletenessPartial {
		t.Fatalf("res = %+v", res)
	}
	codes := reasonCodes(res.Reasons)
	for _, want := range []string{ReasonRepositoryCaller, CodeRepositoryNoCI, LimitationRunRecordsNotConfigured, LimitationRepositoryUnknownForServices} {
		if !slices.Contains(codes, want) {
			t.Errorf("reasons %v lack %s", codes, want)
		}
	}
}

// A repository's related lists: its services, their owners and each gap
// with its drill in (the rung) and drill out (the service's consumers).
func TestRelatedRepository(t *testing.T) {
	res, err := explainRepoFleet(t).ExplainWith("github.com/acme/invoices", KindRepository, &RelatedQuery{})
	if err != nil {
		t.Fatal(err)
	}
	rel := res.Related
	if rel.Entity.RepositoryFacts == nil || !rel.Entity.RepositoryFacts.Gap {
		t.Fatalf("related = %+v", rel)
	}
	if got := itemKeys(rel.Lists[RelatedServices]); !slices.Equal(got, []string{"invoices"}) {
		t.Errorf("services %v", got)
	}
	if got := itemKeys(rel.Lists[RelatedOwners]); !slices.Equal(got, []string{"team:billing"}) {
		t.Errorf("owners %v", got)
	}
	att := rel.Lists[RelatedAttention]
	if len(att.Items) != 1 || att.Items[0].Code != CodeRepositoryNoCI || att.Items[0].Drill == nil {
		t.Fatalf("attention %+v", att)
	}
	if d := att.Items[0].Drill; d.In.Source != contract.RepositoryRungImageLabel || d.In.Revision != nil || d.Out.Event != ImpactEventUnavailable {
		t.Errorf("drill %+v", d)
	}
}

// An attested repository's caller reason cites its newest attested
// revision, and a missing repository is NotFound.
func TestExplainAttestedRepository(t *testing.T) {
	q := explainRepoFleet(t)
	pay, err := q.ExplainWith(acmeXKey, KindRepository, &RelatedQuery{})
	if err != nil {
		t.Fatal(err)
	}
	if pay.Reasons[0].Code != ReasonRepositoryCaller || pay.Reasons[0].Source != string(q.snap.Services[NewServiceKey("payments")].Revisions[0]) {
		t.Errorf("caller reason %+v", pay.Reasons)
	}
	if len(pay.Related.Lists[RelatedAttention].Items) != 0 {
		t.Errorf("attested repository has gaps: %+v", pay.Related.Lists[RelatedAttention])
	}
	var nf *NotFoundError
	if _, err := q.ExplainWith("github.com/acme/nowhere", KindRepository, nil); !errors.As(err, &nf) {
		t.Errorf("missing: %v", err)
	}
	if _, err := q.Related(RelatedQuery{Kind: KindRepository, Key: "github.com/acme/nowhere"}); !errors.As(err, &nf) {
		t.Errorf("related missing: %v", err)
	}
}
