# Starter catalog

The starter catalog is the catalog Pacto publishes beside each release. An
installation imports it once with `pacto block starter`: every entry it
does not hold under the same name lands in its registry, signed by the
installation. `catalog.yaml` lists every entry with the version it is
published under; `go run ./cmd/gencatalogpack build` packs this tree.

Each table names an entry's kind and version, its own documentation in
this tree and the page of the Pacto documentation that covers it. A
Crossplane package shares the row of the offering, interface or adapter
it belongs to.

## Golden paths

A team starts a new service from a golden path.

| Name | Kind | Version | In this tree | Documentation |
|---|---|---|---|---|
| http-postgres | golden-path | 1.3.1 | [overview.md](golden-paths/http-postgres/docs/overview.md) | [Publish a golden path](../../docs/developers.md#golden-paths) |
| worker-queue | golden-path | 2.1.0 | [overview.md](golden-paths/worker-queue/docs/overview.md) | [Publish a golden path](../../docs/developers.md#golden-paths) |
| agent-service | golden-path | 2.1.0 | [overview.md](golden-paths/agent-service/docs/overview.md) | [Publish a golden path](../../docs/developers.md#golden-paths) |
| shared-gateway | golden-path | 1.2.0 | [overview.md](golden-paths/shared-gateway/docs/overview.md) | [Publish a golden path](../../docs/developers.md#golden-paths) |
| observability-stack | golden-path | 1.1.0 | [overview.md](golden-paths/observability-stack/docs/overview.md) | [Publish a golden path](../../docs/developers.md#golden-paths) |

## Offerings

A team requests an offering in a contract configuration.

| Name | Kind | Version | In this tree | Documentation |
|---|---|---|---|---|
| postgresql | offering | 1.3.0 | [generic.md](offerings/postgresql/docs/setup/generic.md) | [Offer to teams](../../docs/offer-to-teams.md#offering) |
| bucket | offering | 2.2.0 |  | [Offer to teams](../../docs/offer-to-teams.md#offering) |
| queue | offering | 2.2.0 |  | [Offer to teams](../../docs/offer-to-teams.md#offering) |
| http-route | offering | 2.3.0 |  | [Offer to teams](../../docs/offer-to-teams.md#offering) |
| certificate | offering | 2.3.0 |  | [Offer to teams](../../docs/offer-to-teams.md#offering) |
| oidc-auth | offering | 2.2.0 |  | [Offer to teams](../../docs/offer-to-teams.md#offering) |
| dns-record | offering | 2.3.0 |  | [Offer to teams](../../docs/offer-to-teams.md#offering) |
| vcluster | offering | 2.1.0 |  | [Offer to teams](../../docs/offer-to-teams.md#offering) |
| secrets-store | offering | 2.2.0 |  | [Offer to teams](../../docs/offer-to-teams.md#offering) |
| agent-sandbox | offering | 2.1.0 |  | [Offer to teams](../../docs/offer-to-teams.md#offering) |
| cache | offering | 2.2.0 |  | [Offer to teams](../../docs/offer-to-teams.md#offering) |
| observability | offering | 2.2.0 |  | [Offer to teams](../../docs/offer-to-teams.md#offering) |
| backup | offering | 2.3.0 |  | [Offer to teams](../../docs/offer-to-teams.md#offering) |
| model | offering | 2.1.0 |  | [Offer to teams](../../docs/offer-to-teams.md#offering) |
| pacto | offering | 2.1.0 |  | [Offer to teams](../../docs/offer-to-teams.md#offering) |
| gateway | offering | 1.2.0 |  | [Offer to teams](../../docs/offer-to-teams.md#offering) |
| grpc-route | offering | 1.2.0 |  | [Offer to teams](../../docs/offer-to-teams.md#offering) |
| lgtm | offering | 1.1.0 |  | [Offer to teams](../../docs/offer-to-teams.md#offering) |

## Interfaces

A canonical interface is what a configuration references; the path to production names the offering that serves it in each environment.

| Name | Kind | Version | In this tree | Documentation |
|---|---|---|---|---|
| postgresql | interface | 1.1.0 | [overview.md](interfaces/postgresql/docs/overview.md) | [Interfaces](../../docs/offer-to-teams.md#interface) |
| vcluster | interface | 1.0.0 | [overview.md](interfaces/vcluster/docs/overview.md) | [Interfaces](../../docs/offer-to-teams.md#interface) |
| model | interface | 1.0.0 | [overview.md](interfaces/model/docs/overview.md) | [Interfaces](../../docs/offer-to-teams.md#interface) |
| bucket | interface | 1.0.0 | [overview.md](interfaces/bucket/docs/overview.md) | [Interfaces](../../docs/offer-to-teams.md#interface) |
| queue | interface | 1.1.0 | [overview.md](interfaces/queue/docs/overview.md) | [Interfaces](../../docs/offer-to-teams.md#interface) |
| cache | interface | 1.1.1 | [overview.md](interfaces/cache/docs/overview.md) | [Interfaces](../../docs/offer-to-teams.md#interface) |
| certificate | interface | 1.2.0 | [overview.md](interfaces/certificate/docs/overview.md) | [Interfaces](../../docs/offer-to-teams.md#interface) |
| dns-record | interface | 1.2.0 | [overview.md](interfaces/dns-record/docs/overview.md) | [Interfaces](../../docs/offer-to-teams.md#interface) |
| http-route | interface | 1.2.0 | [overview.md](interfaces/http-route/docs/overview.md) | [Interfaces](../../docs/offer-to-teams.md#interface) |
| oidc-auth | interface | 1.1.0 | [overview.md](interfaces/oidc-auth/docs/overview.md) | [Interfaces](../../docs/offer-to-teams.md#interface) |
| secrets-store | interface | 1.1.0 | [overview.md](interfaces/secrets-store/docs/overview.md) | [Interfaces](../../docs/offer-to-teams.md#interface) |
| observability | interface | 1.1.0 | [overview.md](interfaces/observability/docs/overview.md) | [Interfaces](../../docs/offer-to-teams.md#interface) |
| backup | interface | 1.2.0 | [overview.md](interfaces/backup/docs/overview.md) | [Interfaces](../../docs/offer-to-teams.md#interface) |
| agent-sandbox | interface | 1.0.0 | [overview.md](interfaces/agent-sandbox/docs/overview.md) | [Interfaces](../../docs/offer-to-teams.md#interface) |
| pacto | interface | 1.0.0 | [overview.md](interfaces/pacto/docs/overview.md) | [Interfaces](../../docs/offer-to-teams.md#interface) |
| gateway | interface | 1.1.0 | [overview.md](interfaces/gateway/docs/overview.md) | [Interfaces](../../docs/offer-to-teams.md#interface) |
| grpc-route | interface | 1.1.0 | [overview.md](interfaces/grpc-route/docs/overview.md) | [Interfaces](../../docs/offer-to-teams.md#interface) |
| lgtm | interface | 1.0.0 | [overview.md](interfaces/lgtm/docs/overview.md) | [Interfaces](../../docs/offer-to-teams.md#interface) |

## Adapters

An adapter provisions one interface on one technology.

| Name | Kind | Version | In this tree | Documentation |
|---|---|---|---|---|
| postgresql-cloudnativepg | adapter | 1.2.0 | [generic.md](adapters/postgresql/cloudnativepg/docs/setup/generic.md) | [Adapters](../../docs/offer-to-teams.md#adapter) |
| postgresql-aws-rds | adapter | 1.2.0 | [generic.md](adapters/postgresql/aws-rds/docs/setup/generic.md) | [Adapters](../../docs/offer-to-teams.md#adapter) |
| vcluster-vcluster | adapter | 1.1.0 | [generic.md](adapters/vcluster/vcluster/docs/setup/generic.md) | [Adapters](../../docs/offer-to-teams.md#adapter) |
| model-kserve | adapter | 1.1.0 | [generic.md](adapters/model/kserve/docs/setup/generic.md) | [Adapters](../../docs/offer-to-teams.md#adapter) |
| model-envoy-ai-gateway | adapter | 1.1.0 | [generic.md](adapters/model/envoy-ai-gateway/docs/setup/generic.md) | [Adapters](../../docs/offer-to-teams.md#adapter) |
| bucket-seaweedfs | adapter | 1.2.0 | [generic.md](adapters/bucket/seaweedfs/docs/setup/generic.md) | [Adapters](../../docs/offer-to-teams.md#adapter) |
| queue-nats-jetstream | adapter | 1.2.0 | [generic.md](adapters/queue/nats-jetstream/docs/setup/generic.md) | [Adapters](../../docs/offer-to-teams.md#adapter) |
| cache-valkey | adapter | 1.2.0 | [generic.md](adapters/cache/valkey/docs/setup/generic.md) | [Adapters](../../docs/offer-to-teams.md#adapter) |
| certificate-cert-manager | adapter | 1.3.0 | [generic.md](adapters/certificate/cert-manager/docs/setup/generic.md) | [Adapters](../../docs/offer-to-teams.md#adapter) |
| dns-record-external-dns | adapter | 1.3.0 | [generic.md](adapters/dns-record/external-dns/docs/setup/generic.md) | [Adapters](../../docs/offer-to-teams.md#adapter) |
| http-route-gateway-api | adapter | 1.3.0 | [generic.md](adapters/http-route/gateway-api/docs/setup/generic.md) | [Adapters](../../docs/offer-to-teams.md#adapter) |
| oidc-auth-envoy-gateway | adapter | 1.2.0 | [generic.md](adapters/oidc-auth/envoy-gateway/docs/setup/generic.md) | [Adapters](../../docs/offer-to-teams.md#adapter) |
| secrets-store-openbao | adapter | 1.2.0 | [generic.md](adapters/secrets-store/openbao/docs/setup/generic.md) | [Adapters](../../docs/offer-to-teams.md#adapter) |
| secrets-store-aws-secrets-manager | adapter | 1.2.0 | [generic.md](adapters/secrets-store/aws-secrets-manager/docs/setup/generic.md) | [Adapters](../../docs/offer-to-teams.md#adapter) |
| secrets-store-azure-key-vault | adapter | 1.2.0 | [generic.md](adapters/secrets-store/azure-key-vault/docs/setup/generic.md) | [Adapters](../../docs/offer-to-teams.md#adapter) |
| secrets-store-gcp-secret-manager | adapter | 1.2.0 | [generic.md](adapters/secrets-store/gcp-secret-manager/docs/setup/generic.md) | [Adapters](../../docs/offer-to-teams.md#adapter) |
| observability-otel-collector | adapter | 1.2.0 | [generic.md](adapters/observability/otel-collector/docs/setup/generic.md) | [Adapters](../../docs/offer-to-teams.md#adapter) |
| backup-velero | adapter | 1.3.0 | [generic.md](adapters/backup/velero/docs/setup/generic.md) | [Adapters](../../docs/offer-to-teams.md#adapter) |
| agent-sandbox-gvisor | adapter | 1.1.0 | [generic.md](adapters/agent-sandbox/gvisor/docs/setup/generic.md) | [Adapters](../../docs/offer-to-teams.md#adapter) |
| agent-sandbox-kata | adapter | 1.1.0 | [generic.md](adapters/agent-sandbox/kata/docs/setup/generic.md) | [Adapters](../../docs/offer-to-teams.md#adapter) |
| pacto-helm | adapter | 1.1.0 | [generic.md](adapters/pacto/helm/docs/setup/generic.md) | [Adapters](../../docs/offer-to-teams.md#adapter) |
| gateway-gateway-api | adapter | 1.2.0 | [generic.md](adapters/gateway/gateway-api/docs/setup/generic.md) | [Adapters](../../docs/offer-to-teams.md#adapter) |
| grpc-route-gateway-api | adapter | 1.2.0 | [generic.md](adapters/grpc-route/gateway-api/docs/setup/generic.md) | [Adapters](../../docs/offer-to-teams.md#adapter) |
| lgtm-helm | adapter | 1.1.0 | [generic.md](adapters/lgtm/helm/docs/setup/generic.md) | [Adapters](../../docs/offer-to-teams.md#adapter) |
| bucket-cloudflare-r2 | adapter | 1.0.0 | [generic.md](adapters/bucket/cloudflare-r2/docs/setup/generic.md) | [Adapters](../../docs/offer-to-teams.md#adapter) |
| pacto-k3s | adapter | 1.1.0 | [generic.md](adapters/pacto/k3s/docs/setup/generic.md) | [Adapters](../../docs/offer-to-teams.md#adapter) |
| postgresql-gcp-cloud-sql | adapter | 1.1.0 | [generic.md](adapters/postgresql/gcp-cloud-sql/docs/setup/generic.md) | [Adapters](../../docs/offer-to-teams.md#adapter) |
| postgresql-azure-flexible-server | adapter | 1.1.0 | [generic.md](adapters/postgresql/azure-flexible-server/docs/setup/generic.md) | [Adapters](../../docs/offer-to-teams.md#adapter) |
| cache-upstash | adapter | 1.0.0 | [generic.md](adapters/cache/upstash/docs/setup/generic.md) | [Adapters](../../docs/offer-to-teams.md#adapter) |

## Gates

A promote waits at a gate until its check passes. The starter import publishes each one as your own gate unless you have one of that name.

| Name | Kind | Version | In this tree | Documentation |
|---|---|---|---|---|
| impact | gate | 1.0.0 | [gate.yaml](gates/impact/gate.yaml) | [Starter catalog](../../docs/contract-reference/index.md#starter-catalog) |
| readiness | gate | 1.0.0 | [gate.yaml](gates/readiness/gate.yaml) | [Starter catalog](../../docs/contract-reference/index.md#starter-catalog) |
| approval | gate | 1.0.0 | [gate.yaml](gates/approval/gate.yaml) | [Starter catalog](../../docs/contract-reference/index.md#starter-catalog) |
| vulnerability | gate | 1.0.0 | [gate.yaml](gates/vulnerability/gate.yaml) | [Starter catalog](../../docs/contract-reference/index.md#starter-catalog) |

## Ladders

The path to production: environments, the offerings each one has and the gates on each step. The starter import publishes it when you have none.

| Name | Kind | Version | In this tree | Documentation |
|---|---|---|---|---|
| default | ladder | 1.0.0 | [ladder.yaml](ladders/default/ladder.yaml) | [Starter catalog](../../docs/contract-reference/index.md#starter-catalog) |
