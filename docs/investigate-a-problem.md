# Investigate a problem with Mira

Go from a misbehaving service to the changes made when it started, the services it affects and the teams to call, with evidence you can cite.

[Mira](https://github.com/trianalab/mira), an OpenTelemetry trace store, says
when a problem started. Pacto says what changed then, who depends on the
service and who owns them. Together they turn an alert into a short list of
suspects and the people to call.

Follow the investigation from the misbehaving service:

```mermaid
flowchart LR
    %% caption: Start from the service that misbehaves and end at a planned change and the owners to call.
    accTitle: Investigate a problem
    accDescr: An engineer or an agent starts from payments, which misbehaves. Mira says when it started. Delivery records say what changed and the graph says who depends on it and who owns them. From there you plan a change.
    ask(["Engineer or agent"]):::actor --> payments("payments<br/>misbehaves"):::bad
    mira("Mira: when"):::external --> payments
    payments --> records("Delivery records:<br/>what changed"):::service
    payments --> opgraph("Graph:<br/>who depends"):::core
    opgraph --> owners(["Owners to call"]):::actor
    records --> act{{"Plan a change"}}:::gate
    owners --> act
```

- Mira answers when the problem started and which signals show it.
- Delivery records list the changes made around then, and a correlation id lists the changes of one incident.
- The graph names the services a problem reaches and the teams that own them.
- Every answer carries its time, sources and limits, so you can cite it.
- From the page where you found the problem, the dashboard plans a promote or an undo with your identity.

<!-- TODO(494-rebase): add the pacto_investigate MCP prompt once 510-S10 lands. -->

<div class="pd-details" markdown>
<section data-for="ask" data-kicker="Start" markdown>

## Set up

An engineer or an agent starts from the service. Pacto answers what changed, what it depends on, who depends on it and who owns them, from contracts, delivery records and the operational graph.

Run one Pacto server for fleet and delivery questions beside Mira's own, and
give your agent both:

```bash
# Fleet questions, with Mira's service map as observed calls, and delivery
# questions over the cluster your kubeconfig points at
pacto mcp --fleet --k8s --mira-source http://mira:4318 \
  --dashboard-url https://pacto.example.com --delivery

# Mira's own tools, served by Mira at POST /mcp
#   http://mira:4318/mcp
```

Each family keeps its own authorization in the one Pacto server. Fleet
answers can be restricted to what a caller may read. Delivery reads run as the
caller against the cluster. Mira has no authentication. Pacto reads only
Mira's service map, and only from the URL the operator passes with
`--mira-source`; no tool argument can point it anywhere else.

For the dashboard, set `PACTO_DASHBOARD_MIRA_SOURCES` (space-separated URLs) to
add Mira's service map to the fleet, and `--mira-url` to link a service page to
Mira.

</section>
<section data-for="mira" data-kicker="Traces" markdown>

## When it started

[Mira](https://github.com/trianalab/mira), an OpenTelemetry trace store, answers when the problem started and which signals show it.

- A `partial` answer may be missing a change or an edge. A failed Mira read
  marks its source unavailable, and a truncated, empty or unattributable map
  marks it partial.
- Mira's map is sampled, covers only instrumented services and only the last
  15 minutes, so an edge it did not see may still exist. A declared dependency
  that Mira or any other source saw is `matched`; one Mira did not see stays
  `insufficient` unless a `--traces` export also observes calls.
- A Mira node behind `mira proxy` cannot serve the map. Mira keeps traces for
  7 days by default.
- Mira names carry no namespace. An observed edge between two services you can
  see counts every namespace's traffic under those service names, including
  namespaces you may not read.
- The dashboard shows "Open in Mira" only to viewers with nothing hidden,
  because Mira has no authentication. In Open mode the dashboard serves the
  whole fleet to everyone.

</section>
<section data-for="payments" data-kicker="The service" markdown>

## Questions and tools

| Question | Tool | What to cite |
|----------|------|--------------|
| When did the problem start? | Mira `list_alerts`, `query_metric`, `correlate`. The `frame.from` of a `correlate` answer is the start of the window you asked for; read the onset from alert times and metric points. | Alert times and metric points |
| Which signals indicate degradation? | Mira `query_metric`, `list_alerts`, `get_trace` | Series and exemplar trace ids |
| Which deployments or changes happened around then? | `pacto_delivery_history` with `service`, `since` and `until`, or `correlation_id` for the changes of one incident; `pacto_delivery_explain` for verdict citations; `pacto_impact` with `include_observed=true` on a suspected change | Record ids, `applied`, `cause`, `completeness` and affected consumers |
| Which dependencies are involved? | `pacto_fleet_graph`, `pacto_fleet_neighborhood` with `views=differences`; Mira `service_map` | Edge `provenance`, `reconciliation` and `observedSources` |
| Which other services are affected? | `pacto_fleet_neighborhood` with `direction=dependents` and `depth=2` (views default to `expected,observed`); `pacto_fleet_graph` with `direction=dependents` and `transitive=true`; `pacto_fleet_attention` with `category=undeclared` and `service`, for the callers with no contract that the neighborhood does not list | Nodes, attention items and `hiddenDependents`. A restricted viewer sees only a count of hidden services and callers. |
| Which teams own the affected components? | `pacto_fleet_neighborhood` owners, `pacto_fleet_entity` with `kind=owner` | Owner keys |
| What is the likely cause? | The agent or person concludes; Mira `render_rca` writes it up with citations | Every citation above |
| What evidence supports the conclusion? | Every answer above | `meta.asOf`, `snapshotId`, `sources`, `limitations`, delivery record ids and Mira queries with absolute times |

From the CLI, `pacto fleet neighborhood <service>` and
`pacto delivery history --all --service <service> --since 2h` answer the same
questions. When the changes of an incident share a correlation id,
`pacto delivery history --all --correlation-id <id>` (`correlation_id` in
`pacto_delivery_history`) lists exactly those, and `--cause` finds the
changes a verdict or reason caused.

</section>
<section data-for="records" data-kicker="What changed" markdown>

## Delivery records

To ask what a service looked like before, run
`pacto delivery history --all --service <service> --at <time>` (`at` in
`pacto_delivery_history`): it names the revision each Stage ran then, from
signed records, and a Stage with no record before that time reads `unknown`. Each history line carries the `pacto.impact`
verdict its record signed at the time. Rerun `pacto_impact` on the same two
revisions to see who the change reaches against today's graph.

</section>
<section data-for="opgraph" data-kicker="Who depends" markdown>

## Read the evidence

Unknown is never healthy. Treat these as limits on what an answer shows:

- A restricted Pacto view hides every caller that has no namespace, whichever
  source saw it, and every caller in a namespace the viewer may not read. It
  counts each one in `hiddenDependents`.

</section>
<section data-for="owners" data-kicker="Who to call" markdown>

## Revisit and share

Owner keys name the teams to call.

- With `--dashboard-url`, fleet answers carry an `href` to each entity's page,
  and `pacto_impact` consumers link to their service pages.
- A dashboard delivery history URL keeps its window, for example
  `#/delivery/history?service=payments&since=2026-11-05T09:00:00Z&until=2026-11-05T11:00:00Z`.
- `pacto fleet snapshot --output-format json > snapshot.json` keeps the whole
  graph as you saw it.
- Mira `render_rca` writes the incident report with its citations.

</section>
<section data-for="act" data-kicker="Act" markdown>

## Act on what you found

The dashboard plans a change from the page where you found the problem:

- A target page offers what you may do on the Stage that delivers its
  environment, such as a promote or an undo of the change that Stage runs.
- A revision page offers the promote of that revision's artifact, matched by
  its contract digest, so another artifact with the same version is never
  offered.
- A Change analysis answer offers the promote of the new revision, or the undo
  on a Stage that runs the regressed artifact.

Each **Plan…** button shows only an action you may take now. It plans and
proposes nothing: the panel shows the plan, and **Propose** sends it with your
identity. A `?correlationID=CHG-2041` in the page's URL fills the panel's
"Ticket or incident id" field, for example
`#/fleet/targets/<target>?correlationID=CHG-2041`.

![The delivery section of the payments target page in prod: the Plan promote of 3.0.0 button and the plan it opened, with CHG-2041 in the ticket field](assets/screenshots/dashboard-act-from-investigation-light.png#only-light)
![The delivery section of the payments target page in prod: the Plan promote of 3.0.0 button and the plan it opened, with CHG-2041 in the ticket field](assets/screenshots/dashboard-act-from-investigation-dark.png#only-dark)

Fleet attention items carry `nextAction` (`{verb, tool, cli}`). `cli` is
always set; `tool` only when the server answering registers it. It grants
nothing. `UNOWNED_EXTERNAL` carries
[`claim`](inferred-contracts.md#claim-an-external-system).

An agent plans with `pacto_delivery_operation_plan`, then proposes with
`pacto_delivery_operation_propose`, the plan's intent digest, the person who
asked in `on_behalf_of` and the incident in `correlation_id`. The CLI runs
`pacto delivery plan`, then `pacto delivery propose` with the same flags and
`--intent-digest`.

### Tie a change to an incident

To tie a change to an incident, write its id when you plan or propose it:
`--correlation-id` in the CLI, `correlation_id` in
`pacto_delivery_operation_plan` and `pacto_delivery_operation_propose`, or the
"Ticket or incident id" field of the dashboard's propose panel. The automatic rollback,
freeze or step-down the promoter raises after that change inherits the id, so
the history of the incident lists them too. A rollback you ask for carries it
the same way:

```bash
pacto delivery propose -n prod --stage payments --type rollback \
  --undoes <operation> --correlation-id CHG-2041 --reason "error rate after 2.4.1"
```

</section>
</div>

## Try it

List the changes made to a service in the last two hours:

```bash
pacto delivery history --all --service payments --since 2h
```

## Next

See what needs attention across the whole organization on [the fleet map](fleet-map.md).
