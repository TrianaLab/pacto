package cli

import (
	"context"
	"crypto/ed25519"
	"crypto/rand"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"gopkg.in/yaml.v3"
	"k8s.io/client-go/rest"

	"github.com/trianalab/pacto/v4/internal/app"
	"github.com/trianalab/pacto/v4/pkg/dashboard"
	"github.com/trianalab/pacto/v4/pkg/delivery"
)

// TestPostQuantumRuleOnEverySurface: under a trust config whose
// requirePostQuantum lists record, the classical record of a Stage reads as
// refused with PostQuantumSignatureRequired on the CLI (pacto delivery record
// verify), the MCP tool pacto_delivery_record_verify and the dashboard route
// /api/delivery/history, each driven end to end (sec-c SEC-C-095).
func TestPostQuantumRuleOnEverySurface(t *testing.T) {
	pub, key, _ := ed25519.GenerateKey(rand.Reader)
	pemKey, _ := delivery.PublicKeyPEM(pub)
	cfg := delivery.TrustConfig{Keys: []delivery.TrustedKey{{PublicKey: pemKey}}, RequirePostQuantum: []string{delivery.KindRecord}}
	raw, _ := yaml.Marshal(cfg)
	trust := filepath.Join(t.TempDir(), "trust.yaml")
	if err := os.WriteFile(trust, raw, 0o600); err != nil {
		t.Fatal(err)
	}
	const refused = "requires ML-DSA signatures on record"
	d := recordDeps(t, key)
	d.clusterConfig = func() (*rest.Config, error) {
		return &rest.Config{Host: "https://k", BearerToken: "process-token"}, nil
	}
	d.served = func(*rest.Config, string) (bool, error) { return true, nil }

	out, err := runDelivery(t, d, "text", "record", "verify", "-n", "prod", "--stage", "payments-prod", "--trust", trust)
	expect(t, err != nil && strings.Contains(out+err.Error(), refused), "CLI: %v\n%s", err, out)

	text, _ := callText(t, mcpReadServer(t, d, map[string]string{"delivery-trust": trust}), "pacto_delivery_record_verify",
		map[string]any{"namespace": "prod", "stage": "payments-prod"})
	expect(t, strings.Contains(text, refused) && strings.Contains(text, `"ok":false`), "MCP: %s", text)

	act := actFor(t, d)
	parsed, err := app.DeliveryTrust(trust)
	expect(t, err == nil, "trust: %v", err)
	act.Trust, act.Records = parsed, d.newRecordRepo
	api := newDashDelivery(baseDashboardIdentity(&rest.Config{Host: "https://k"}, d, nil, delivery.PolicyNamespace), act, "")
	h := dashboard.NewServer(dashboard.Options{Delivery: func(*http.Request) (dashboard.DeliveryAPI, error) { return api, nil }}).APIHandler()
	body := routeBody(t, h, context.Background(), "/api/delivery/history?namespace=prod&stage=payments-prod")
	expect(t, strings.Contains(body, refused) && strings.Contains(body, `"completeness":"partial"`) && strings.Contains(body, `"entries":[]`), "dashboard: %s", body)
}
