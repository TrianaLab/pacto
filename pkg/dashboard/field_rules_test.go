package dashboard

import (
	"net/http"
	"slices"
	"testing"

	"github.com/trianalab/pacto/v5/pkg/block"
	"github.com/trianalab/pacto/v5/pkg/delivery"
	"github.com/trianalab/pacto/v5/pkg/k8sname"
	"github.com/trianalab/pacto/v5/pkg/prereq"
	"github.com/trianalab/pacto/v5/pkg/validation"
)

// TestFieldRulesRoute (R15-forms): GET /api/field-rules serves the field
// rules' bounds and every source type's field labels, the one copy a form
// states its hints from.
func TestFieldRulesRoute(t *testing.T) {
	base := blockHost(t, true)
	var out FieldRules
	getJSON(t, base+"/api/field-rules", http.StatusOK, &out)
	if out.NamePattern != k8sname.LabelPattern || out.NameMax != k8sname.MaxLabel || out.ReasonMax != validation.MaxReason || out.ExceptionDays != delivery.MaxExceptionDays || !slices.Equal(out.Rules, validation.FieldRules) {
		t.Fatalf("bounds %+v", out)
	}
	if got := out.SourceFields["cloud-inventory"]["account"]; got != block.SourceFields()["cloud-inventory"]["account"] || got.Title == "" {
		t.Fatalf("source fields %+v", out.SourceFields)
	}
}

// TestHostSuggestionRoute (cold test 15 B1, R15-fields): GET
// /api/block/host-suggestion answers pkg/prereq CertHost, the one host the
// builder's certificate form suggests; it refuses a request with no target.
func TestHostSuggestionRoute(t *testing.T) {
	base := blockHost(t, true)
	var out HostSuggestion
	getJSON(t, base+"/api/block/host-suggestion?target=postgresql&service=pay&issuer=letsencrypt&domains=*.apps.io,apps.io", http.StatusOK, &out)
	if out.Host != prereq.CertHost("postgresql", "pay", false, "letsencrypt", []string{"*.apps.io", "apps.io"}) || out.Host != "postgresql.pay.apps.io" {
		t.Fatalf("%+v", out)
	}
	getJSON(t, base+"/api/block/host-suggestion?target=pay&service=pay&onService=true&domains=apps.io", http.StatusOK, &out)
	if out.Host != "pay.apps.io" {
		t.Fatalf("on the service: %+v", out)
	}
	// an issuer is picked and said by the server: an internal one inside the cluster, which names the in-cluster host
	out = HostSuggestion{}
	getJSON(t, base+"/api/block/host-suggestion?target=postgresql&issuers=letsencrypt,internal-ca&inCluster=true", http.StatusOK, &out)
	if out.Issuer != "internal-ca" || out.Host != "postgresql" || len(out.Issuers) != 2 || !out.Issuers[1].Internal || out.Issuers[0].Hint == "" {
		t.Fatalf("issuers: %+v", out)
	}
	getJSON(t, base+"/api/block/host-suggestion?domains=apps.io", http.StatusOK, &out)
	if out.Host != "" || out.Issuers == nil {
		t.Fatalf("no target: %+v", out)
	}
}
