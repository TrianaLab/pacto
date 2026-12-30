package release

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// verify-public.sh only runs inside a real release, so a regression in how it
// picks repositories (a renamed .pacto.kind, .pacto.coordinate or
// .pacto.releaseUnit in release/units/*/package.json) would first show up as a
// release that silently checks nothing. Its list-only mode is offline, so PR CI
// asserts the selection here.

func verifyPublic(t *testing.T, unitsDir, units string) (string, error) {
	t.Helper()
	cmd := exec.Command("bash", filepath.Join(repoRoot(t), "release", "orchestrator", "verify-public.sh"), unitsDir)
	cmd.Env = append(os.Environ(), "UNITS="+units, "PACTO_VERIFY_PUBLIC_LIST_ONLY=1")
	out, err := cmd.CombinedOutput()
	return string(out), err
}

func TestVerifyPublicSelectsEveryGHCRRepository(t *testing.T) {
	// Every release unit, so the selection is decided by kind alone.
	all := `["dashboard-contract-bundle","delivery-image","demo-bundles",` +
		`"demo-compose","external-catalog","k8s-docs","starter-catalog","k8s-module","operator-chart","operator-image","cli","core","dashboard-image",` +
		`"operator-contract-bundle","promoter-contract-bundle","evidence-contract-bundle"]`
	out, err := verifyPublic(t, filepath.Join(repoRoot(t), "release", "units"), all)
	if err != nil {
		t.Fatalf("verify-public.sh list mode: %v\n%s", err, out)
	}
	// ponytail: hard-coded on purpose. Deriving it from the same package.json
	// fields would agree with a rename instead of catching it. A new oci-image
	// or helm-chart unit belongs here too.
	want := strings.Join([]string{
		"dashboard-contract-bundle trianalab/pacto/dashboard-contract",
		"delivery-image trianalab/pacto/delivery",
		"demo-compose trianalab/pacto/demo",
		"evidence-contract-bundle trianalab/pacto/evidence-contract",
		"external-catalog trianalab/pacto/external-catalog",
		"operator-chart trianalab/pacto/charts/pacto-operator",
		"operator-contract-bundle trianalab/pacto/operator-contract",
		"operator-image trianalab/pacto/operator",
		"dashboard-image trianalab/pacto/dashboard",
		"promoter-contract-bundle trianalab/pacto/promoter-contract",
		// The starter catalog's pack, then every entry: separate GHCR
		// packages, each created private.
		"starter-catalog trianalab/pacto/starter-catalog",
		// The canonical interfaces, then the adapters that implement them.
		"starter-catalog trianalab/pacto/catalog/interfaces/postgresql",
		"starter-catalog trianalab/pacto/catalog/interfaces/vcluster",
		"starter-catalog trianalab/pacto/catalog/interfaces/model",
		"starter-catalog trianalab/pacto/catalog/interfaces/bucket",
		"starter-catalog trianalab/pacto/catalog/interfaces/queue",
		"starter-catalog trianalab/pacto/catalog/interfaces/cache",
		"starter-catalog trianalab/pacto/catalog/interfaces/certificate",
		"starter-catalog trianalab/pacto/catalog/interfaces/dns-record",
		"starter-catalog trianalab/pacto/catalog/interfaces/http-route",
		"starter-catalog trianalab/pacto/catalog/interfaces/oidc-auth",
		"starter-catalog trianalab/pacto/catalog/interfaces/secrets-store",
		"starter-catalog trianalab/pacto/catalog/interfaces/observability",
		"starter-catalog trianalab/pacto/catalog/interfaces/backup",
		"starter-catalog trianalab/pacto/catalog/interfaces/agent-sandbox",
		"starter-catalog trianalab/pacto/catalog/interfaces/pacto",
		"starter-catalog trianalab/pacto/catalog/interfaces/gateway",
		"starter-catalog trianalab/pacto/catalog/interfaces/grpc-route",
		"starter-catalog trianalab/pacto/catalog/interfaces/lgtm",
		"starter-catalog trianalab/pacto/catalog/adapters/postgresql/cloudnativepg",
		"starter-catalog trianalab/pacto/catalog/adapters/postgresql/aws-rds",
		"starter-catalog trianalab/pacto/catalog/adapters/vcluster/vcluster",
		"starter-catalog trianalab/pacto/catalog/adapters/model/kserve",
		"starter-catalog trianalab/pacto/catalog/adapters/model/envoy-ai-gateway",
		"starter-catalog trianalab/pacto/catalog/adapters/bucket/seaweedfs",
		"starter-catalog trianalab/pacto/catalog/adapters/queue/nats-jetstream",
		"starter-catalog trianalab/pacto/catalog/adapters/cache/valkey",
		"starter-catalog trianalab/pacto/catalog/adapters/certificate/cert-manager",
		"starter-catalog trianalab/pacto/catalog/adapters/dns-record/external-dns",
		"starter-catalog trianalab/pacto/catalog/adapters/http-route/gateway-api",
		"starter-catalog trianalab/pacto/catalog/adapters/oidc-auth/envoy-gateway",
		"starter-catalog trianalab/pacto/catalog/adapters/secrets-store/openbao",
		"starter-catalog trianalab/pacto/catalog/adapters/secrets-store/aws-secrets-manager",
		"starter-catalog trianalab/pacto/catalog/adapters/secrets-store/azure-key-vault",
		"starter-catalog trianalab/pacto/catalog/adapters/secrets-store/gcp-secret-manager",
		"starter-catalog trianalab/pacto/catalog/adapters/observability/otel-collector",
		"starter-catalog trianalab/pacto/catalog/adapters/backup/velero",
		"starter-catalog trianalab/pacto/catalog/adapters/agent-sandbox/gvisor",
		"starter-catalog trianalab/pacto/catalog/adapters/agent-sandbox/kata",
		"starter-catalog trianalab/pacto/catalog/adapters/pacto/helm",
		"starter-catalog trianalab/pacto/catalog/adapters/gateway/gateway-api",
		"starter-catalog trianalab/pacto/catalog/adapters/grpc-route/gateway-api",
		"starter-catalog trianalab/pacto/catalog/adapters/lgtm/helm",
		"starter-catalog trianalab/pacto/catalog/postgresql",
		"starter-catalog trianalab/pacto/catalog/bucket",
		"starter-catalog trianalab/pacto/catalog/queue",
		"starter-catalog trianalab/pacto/catalog/http-route",
		"starter-catalog trianalab/pacto/catalog/certificate",
		"starter-catalog trianalab/pacto/catalog/oidc-auth",
		"starter-catalog trianalab/pacto/catalog/dns-record",
		"starter-catalog trianalab/pacto/catalog/vcluster",
		"starter-catalog trianalab/pacto/catalog/secrets-store",
		"starter-catalog trianalab/pacto/catalog/agent-sandbox",
		"starter-catalog trianalab/pacto/catalog/cache",
		"starter-catalog trianalab/pacto/catalog/observability",
		"starter-catalog trianalab/pacto/catalog/backup",
		"starter-catalog trianalab/pacto/catalog/model",
		"starter-catalog trianalab/pacto/catalog/pacto",
		"starter-catalog trianalab/pacto/catalog/gateway",
		"starter-catalog trianalab/pacto/catalog/grpc-route",
		"starter-catalog trianalab/pacto/catalog/lgtm",
		"starter-catalog trianalab/pacto/catalog/http-postgres",
		"starter-catalog trianalab/pacto/catalog/worker-queue",
		"starter-catalog trianalab/pacto/catalog/agent-service",
		"starter-catalog trianalab/pacto/catalog/shared-gateway",
		"starter-catalog trianalab/pacto/catalog/observability-stack",
		"starter-catalog trianalab/pacto/catalog/crossplane/postgresql",
		"starter-catalog trianalab/pacto/catalog/crossplane/bucket",
		"starter-catalog trianalab/pacto/catalog/crossplane/queue",
		"starter-catalog trianalab/pacto/catalog/crossplane/http-route",
		"starter-catalog trianalab/pacto/catalog/crossplane/certificate",
		"starter-catalog trianalab/pacto/catalog/crossplane/oidc-auth",
		"starter-catalog trianalab/pacto/catalog/crossplane/dns-record",
		"starter-catalog trianalab/pacto/catalog/crossplane/vcluster",
		"starter-catalog trianalab/pacto/catalog/crossplane/secrets-store",
		"starter-catalog trianalab/pacto/catalog/crossplane/agent-sandbox",
		"starter-catalog trianalab/pacto/catalog/crossplane/cache",
		"starter-catalog trianalab/pacto/catalog/crossplane/observability",
		"starter-catalog trianalab/pacto/catalog/crossplane/backup",
		"starter-catalog trianalab/pacto/catalog/crossplane/model",
		"starter-catalog trianalab/pacto/catalog/crossplane/pacto",
		"starter-catalog trianalab/pacto/catalog/crossplane/gateway",
		"starter-catalog trianalab/pacto/catalog/crossplane/grpc-route",
		"starter-catalog trianalab/pacto/catalog/crossplane/lgtm",
		// Each adapter's Crossplane package.
		"starter-catalog trianalab/pacto/catalog/crossplane/postgresql-cloudnativepg",
		"starter-catalog trianalab/pacto/catalog/crossplane/postgresql-aws-rds",
		"starter-catalog trianalab/pacto/catalog/crossplane/vcluster-vcluster",
		"starter-catalog trianalab/pacto/catalog/crossplane/model-kserve",
		"starter-catalog trianalab/pacto/catalog/crossplane/model-envoy-ai-gateway",
		"starter-catalog trianalab/pacto/catalog/crossplane/bucket-seaweedfs",
		"starter-catalog trianalab/pacto/catalog/crossplane/queue-nats-jetstream",
		"starter-catalog trianalab/pacto/catalog/crossplane/cache-valkey",
		"starter-catalog trianalab/pacto/catalog/crossplane/certificate-cert-manager",
		"starter-catalog trianalab/pacto/catalog/crossplane/dns-record-external-dns",
		"starter-catalog trianalab/pacto/catalog/crossplane/http-route-gateway-api",
		"starter-catalog trianalab/pacto/catalog/crossplane/oidc-auth-envoy-gateway",
		"starter-catalog trianalab/pacto/catalog/crossplane/secrets-store-openbao",
		"starter-catalog trianalab/pacto/catalog/crossplane/secrets-store-aws-secrets-manager",
		"starter-catalog trianalab/pacto/catalog/crossplane/secrets-store-azure-key-vault",
		"starter-catalog trianalab/pacto/catalog/crossplane/secrets-store-gcp-secret-manager",
		"starter-catalog trianalab/pacto/catalog/crossplane/observability-otel-collector",
		"starter-catalog trianalab/pacto/catalog/crossplane/backup-velero",
		"starter-catalog trianalab/pacto/catalog/crossplane/agent-sandbox-gvisor",
		"starter-catalog trianalab/pacto/catalog/crossplane/agent-sandbox-kata",
		"starter-catalog trianalab/pacto/catalog/crossplane/pacto-helm",
		"starter-catalog trianalab/pacto/catalog/crossplane/gateway-gateway-api",
		"starter-catalog trianalab/pacto/catalog/crossplane/grpc-route-gateway-api",
		"starter-catalog trianalab/pacto/catalog/crossplane/lgtm-helm",
		"starter-catalog trianalab/pacto/catalog/crossplane/bucket-cloudflare-r2",
		"starter-catalog trianalab/pacto/catalog/adapters/bucket/cloudflare-r2",
		"starter-catalog trianalab/pacto/catalog/crossplane/pacto-k3s",
		"starter-catalog trianalab/pacto/catalog/adapters/pacto/k3s",
		"starter-catalog trianalab/pacto/catalog/crossplane/postgresql-gcp-cloud-sql",
		"starter-catalog trianalab/pacto/catalog/adapters/postgresql/gcp-cloud-sql",
		"starter-catalog trianalab/pacto/catalog/crossplane/postgresql-azure-flexible-server",
		"starter-catalog trianalab/pacto/catalog/adapters/postgresql/azure-flexible-server",
		"starter-catalog trianalab/pacto/catalog/crossplane/cache-upstash",
		"starter-catalog trianalab/pacto/catalog/adapters/cache/upstash",
		// The gates and the ladder: each one signed declaration artifact.
		"starter-catalog trianalab/pacto/catalog/gates/impact",
		"starter-catalog trianalab/pacto/catalog/gates/readiness",
		"starter-catalog trianalab/pacto/catalog/gates/approval",
		"starter-catalog trianalab/pacto/catalog/gates/vulnerability",
		"starter-catalog trianalab/pacto/catalog/ladders/default",
		// The upstream charts the release mirrors (release/mirror).
		"starter-catalog trianalab/pacto/mirror/vcluster-chart",
		// The upstream OCI charts the release copies (catalog/starter/charts.yaml).
		"starter-catalog trianalab/pacto/catalog/charts/grafana",
		"starter-catalog trianalab/pacto/catalog/charts/loki",
		"starter-catalog trianalab/pacto/catalog/charts/tempo",
		"starter-catalog trianalab/pacto/catalog/charts/mimir-distributed",
		"starter-catalog trianalab/pacto/catalog/charts/opentelemetry-collector",
	}, "\n")
	if got := strings.TrimSpace(out); got != want {
		t.Fatalf("verify-public.sh would query:\n%s\nwant:\n%s", got, want)
	}
}

func TestVerifyPublicRefusesAnEmptyCoordinate(t *testing.T) {
	dir := t.TempDir()
	if err := os.MkdirAll(filepath.Join(dir, "x"), 0o755); err != nil {
		t.Fatal(err)
	}
	pkg := `{"pacto":{"releaseUnit":"x","kind":"oci-image","coordinate":""}}`
	if err := os.WriteFile(filepath.Join(dir, "x", "package.json"), []byte(pkg), 0o600); err != nil {
		t.Fatal(err)
	}
	out, err := verifyPublic(t, dir, `["x"]`)
	if err == nil || !strings.Contains(out, "has no .pacto.coordinate") {
		t.Fatalf("want a failure naming the empty coordinate, got err=%v\n%s", err, out)
	}
}
