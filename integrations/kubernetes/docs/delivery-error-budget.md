# Delivery reference: error budget

A Stage that sets `gates.errorBudget` holds a promote for a person while
less than `min` percent of the service's error budget remains in the
Stage's environment. Pacto reads the budget from the SLO source you
already run. It never makes up a value.

```yaml
gates:
  errorBudget: {min: 20, source: prom}
```

## Configure a source

Error budget sources are entries of `delivery.gates.providers`:

```yaml
delivery:
  gates:
    providers:
      - name: prom
        type: prometheus
        url: https://prometheus.monitoring:9090
        query: slo:error_budget_remaining:ratio{service="{{service}}",env="{{environment}}"}
      - name: grafana
        type: grafana
        url: https://grafana.example.com
        datasource: prometheus-uid
        query: slo:error_budget_remaining:ratio{service="{{service}}"}
        credential: {secretKeyRef: {name: grafana-token, key: token}}
      - name: slos
        type: openslo
        url: https://prometheus.monitoring:9090
        slos: |
          apiVersion: openslo/v1
          kind: SLO
          ...
```

- `prometheus` runs `query` as an instant query. The query answers the
  share of the budget left: 1 is untouched, 0 is spent and below 0 is
  overspent. Pacto fills in `{{service}}` and `{{environment}}`.
- `grafana` runs the same kind of query through Grafana's data source
  proxy, on the Prometheus data source `datasource` names.
- `openslo` reads the SLOs of the OpenSLO YAML in `slos` whose
  `spec.service` is the service. An SLO whose `environment` label names
  another environment is skipped. Each SLO is a ratio of good or bad events
  to total events over Prometheus queries. Each query must answer one
  number over the SLO's time window, such as `sum(increase(...[28d]))`.
  When several SLOs match, the one closest to running out counts.
- When none of these is configured, a `mira` provider with an `objective`
  (such as `0.999`) answers from the error ratio of the service's server
  spans in Mira over `window` (default `1h`).

`source` on the gate names the provider to read. Without it, Pacto reads
the SLO sources in the order they are listed and takes the first that
answers. Mira counts only when no SLO source is configured, because its
objective is a different one.

## What the gate does

- At least `min` percent left: the gate passes.
- Less left: the promote holds for a person to approve, with
  `ErrorBudgetLow`.
- No source answered, or none is configured: the promote holds for a person
  to accept the unknown, with `ErrorBudgetUnknown`. An unknown budget never
  passes, even with `min: 0`.

A ladder step declares the same check with a `progressive` gate block:
`budget` is the minimum percent and `budgetSource` the provider. It is
judged once the block's waves pass.

## Where the budget shows

The promoter reads the budget every recheck interval into the Stage's
`status.errorBudget`. It does this for a Stage that sets the gate, and for
every Stage once a source is configured. The value carries its source, the
query, `asOf`, `completeness` and `provenance: observed`. Without a value,
`why` says what each source answered. It shows on each Stage row of
`pacto delivery status`, `pacto_delivery_status` and
`GET /api/delivery/environments`. The plan carries the budget it judged as
`errorBudget` on `pacto delivery plan`, `pacto_delivery_operation_plan` and
`POST /api/delivery/plan`. A client holds no SLO source credentials, so its
plan judges the budget the promoter last read.

A service's fleet read carries the budget of each of its Stages when you ask
for it: `pacto fleet get <service> --error-budget`, `pacto_fleet_get` with
`errorBudget: true` and `GET /api/fleet/service?key=<service>&errorBudget=true`
answer `errorBudgets`, read with your own cluster credentials. A Stage the
promoter reads no budget for is `unknown` with `why`. When the Stages could
not be read, `read` says `hidden`, `partial` or `not-read` with the reason;
an MCP server over HTTP reads none for its callers.
