# Investigate a problem

Go from a misbehaving service to the change behind it and the teams to call, with records you can check yourself.

[Mira](https://github.com/trianalab/mira), an OpenTelemetry trace store, says
when a problem started. Pacto says what changed then, who depends on the
service and who owns them. Every answer carries its time, sources and limits,
so you can cite it in the incident.

Follow the investigation from the misbehaving service:

```mermaid
flowchart LR
    %% caption: Start from the service that misbehaves and end at a planned change and the owners to call.
    accTitle: Investigate a problem
    accDescr: An engineer or an agent opens the payments service page. Mira says when the problem started, delivery records say what changed and the graph says who depends on it and who owns them. From there you plan a change.
    ask(["Engineer or agent"]):::actor --> page("Service page"):::service
    mira("Mira: when"):::external --> page
    page --> records("What changed"):::service
    page --> opgraph("Who depends"):::core
    opgraph --> owners(["Owners to call"]):::actor
    records --> act{{"Plan a change"}}:::gate
    owners --> act
```

- The service page shows the owner, the contract it runs, where it runs and what it depends on.
- Delivery records list the changes made around the time Mira names.
- The graph names the services a problem reaches and the teams that own them.
- From the page where you found the problem, you plan a promote or an undo with your identity.

<div class="pd-details" markdown>
<section data-for="ask" data-kicker="Start" markdown>

## Set up

Run one Pacto server for fleet and delivery questions beside Mira's own, and
give your agent both:

```bash
pacto mcp --fleet --k8s --mira-source http://mira:4318 \
  --dashboard-url https://pacto.example.com --delivery
# Mira serves its own tools at http://mira:4318/mcp
```

Fleet answers show only what the caller may read, and delivery reads run as
the caller. Mira has no authentication, so Pacto reads only Mira's service
map, and only from the URL you pass with `--mira-source`. For the dashboard,
set `PACTO_DASHBOARD_MIRA_SOURCES` to add Mira's service map and `--mira-url`
to link a service page to Mira.

</section>
<section data-for="page" data-kicker="The service" markdown>

## The service page

The service page answers what Pacto knows about one service. Its header names
the owner and says in one sentence whether the service is OK, with the action
that fixes the most urgent problem. An empty area always says why it is empty.

- **Overview** draws **Where it runs**, one box per environment that opens its
  Stage. Beside it, **To do** is Home's to-do list narrowed to the service,
  next to an isometric drawing of what is around the service and whether
  every version fits. **Uses** and **Is called by** list its dependencies and
  callers.
- **Changes** shows the running revision, the next draft and **What would my
  next change break?**.
- **History** lists what happened to the service with the newest first.
  **Cost** shows what it costs where Pacto can read it.

Operations such as Promote, Freeze and Roll back live on each Stage page.
**More details**, closed by default, holds every finding and the rest below.

![The payments-service page: owner, domain, claim, four checks and what needs attention](assets/screenshots/dashboard-service-light.png#only-light)
![The payments-service page: owner, domain, claim, four checks and what needs attention](assets/screenshots/dashboard-service-dark.png#only-dark)

### Owner and contract { #owner-and-contract }

**No declared owner** means a readable contract names no owner. **Owner
unknown** means Pacto could read none of the service's contracts. Both count
as unowned. A declared owner links to the revision that declares it.
**Where the values come from** marks each field as declared, accepted,
attested or inferred.

### Environments { #environments }

Each environment shows what the contract declares, the targets you can see
running there, the provisioning of its resources and the Stage that delivers
it. **Differences between environments** lists the values they disagree on.

### Bundle signatures and referrers { #bundle-signatures-and-referrers }

For a revision read from a registry, the page checks who signed it against the
installation's publisher rule, a pin or a signed delivery policy, and reads
`verified`, `unverified`, `unsigned` or `unknown` with the reason. A revision
read from a local directory reads **Not checked**.

### Vulnerability state { #vulnerability-state }

Once a registry source reads vulnerability evidence for one of the service's
revisions, the page shows its security state: each running revision, the
worst first and at most 5, plus the newest revision. Each revision lists its
open vulnerabilities by severity, trusted VEX statements, accepted exceptions
and its last scan, and reads `scanned` or `unknown` with the reason. Evidence
no trusted publisher signed is counted as untrusted and never used. See
[vulnerabilities](operational-graph-reference.md#vulnerabilities).

### Vulnerabilities across the fleet { #vulnerabilities }

- **Vulnerabilities** in the dashboard opens Home on the services with open vulnerabilities.
- [Who a vulnerability affects](impact-what-if.md#who-a-vulnerability-affects) follows one advisory to its consumers and owners.
- A Stage's vulnerability gate is set in `spec.gates.vulnerabilities`; a scan older than its `maxScanAge` reads Unknown.

### Declare an inferred service { #declare-an-inferred-service }

A service found running with no contract offers **Describe it in a
contract**, which opens **Build a service** started from its running
workload. A service Pacto only inferred lists the drafts saved for it, and
**Accept** or **Edit** on a draft opens **Declare this service**. It plans what
[`pacto block publish service --start workload:<name>`](integrations/kubernetes/delivery-setup.md#declare-a-running-service) would publish, with
your own credentials, and signs it with **Sign as** or saves an unsigned draft.
The panel always shows the CLI command that does the same.

</section>
<section data-for="mira" data-kicker="Traces" markdown>

## When it started

Mira answers when the problem started and which signals show it: `list_alerts`,
`query_metric` and `correlate`, with `get_trace` for exemplars.

Mira's map is sampled, covers only instrumented services and the last 15
minutes, so a call it did not see may still exist. A failed read marks the
source unavailable, and a truncated map marks it `partial`.

</section>
<section data-for="records" data-kicker="What changed" markdown>

## What changed

Ask for the changes made to a service in a window, or for every change of one
incident:

```bash
pacto delivery history --all --service payments --since 2h
pacto delivery history --all --correlation-id CHG-2041
pacto delivery history --all --service payments --at 2026-11-05T09:00:00Z
```

`--at` names the revision each Stage ran then, from signed records. Agents use
`pacto_delivery_history` with the same filters, and `pacto_impact` with
`include_observed=true` on a suspected change.

</section>
<section data-for="opgraph" data-kicker="Who depends" markdown>

## Who depends on it

`pacto fleet neighborhood payments` and `pacto_fleet_neighborhood` with
`direction=dependents` list the services the problem can reach. Callers with
no contract show in `pacto_fleet_attention` with `category=undeclared`.

A restricted view never names a service you may not read: it counts it in
`hiddenDependents`. Unknown is never healthy.

</section>
<section data-for="owners" data-kicker="Who to call" markdown>

## Owners to call

Owner keys in each answer name the teams to call. With `--dashboard-url`,
answers link to each entity's page, and a delivery history URL keeps its
window. `pacto fleet snapshot --output-format json > snapshot.json` keeps the
graph as you saw it, and Mira `render_rca` writes the report with its
citations.

</section>
<section data-for="act" data-kicker="Act" markdown>

## Act on what you found

A Stage, target or Impact page offers the actions you may take
now, such as a promote or an undo. **Plan…** shows the plan and **Propose**
sends it with your identity. Name the ticket or incident in the plan's
reason, so the signed record carries it.

![The page of the payments-service target in production: what runs matched against what the contract declares, compliant, then its findings, coverage and observed runtime](assets/screenshots/dashboard-act-from-investigation-light.png#only-light)
![The page of the payments-service target in production: what runs matched against what the contract declares, compliant, then its findings, coverage and observed runtime](assets/screenshots/dashboard-act-from-investigation-dark.png#only-dark)

An agent plans with `pacto_delivery_operation_plan` and proposes with
`pacto_delivery_operation_propose`, the person who asked in `on_behalf_of` and
the incident in `correlation_id`:

```bash
pacto delivery propose -n prod --stage payments --type rollback \
  --undoes <operation> --correlation-id CHG-2041 --reason "error rate after 2.4.1"
```

</section>
</div>

When you need to show what happened, check the signed records with standard
tools, and read the run totals for the trend.
{: #verify-a-record }

```mermaid
flowchart LR
    %% caption: Records check with standard tools; run totals show the trend.
    accTitle: Check and measure what Pacto did
    accDescr: With the public key, check one record, then the whole history, who ran an exam and who signed a version. Known limits apply. Separately, run records total what Pacto caught.
    key("Public key"):::core --> one{{"Check one record"}}:::gate
    one --> history{{"Whole history"}}:::gate
    history --> exam("Who ran an exam"):::service
    history --> signed("Who signed it"):::service
    history -.-> limits("Known limits"):::unknown
    runs[("Run records")]:::registry --> stats("Run totals"):::service
    exam ~~~ limits
```

- Each record is a signed statement in your registry, attached to the Stage it describes.
- `cosign` prints `Verified OK` when a record's signature holds, so an audit needs no Pacto software.
- Records are numbered per Stage, so a missing or reordered record shows.
- Run totals are unsigned statistics: read them as a trend, never as evidence.

<div class="pd-details" markdown>
<section data-for="key" data-kicker="What you need" markdown>

## What a record says { #what-a-record-says }

A [record](glossary.md#record) is about one change to one
[Stage](glossary.md#stage): what was asked, by whom, what each check said, who
approved and how it ended. Refusals are recorded too, and a record holds no
secret. Read `.predicate.guarded` first: `true` means the cluster confirmed
who asked and who approved. The
[records reference](integrations/kubernetes/delivery-setup.md#delivery-records) lists every
field.

### Where records live { #where-records-live }

Each Stage's history hangs on a fixed digest, its anchor, in your registry:

```bash
kubectl get stages.delivery.pacto.trianalab.io -n prod payments -o jsonpath='{.status.stream.anchor}'
```

Without cluster access, ask the platform team for the anchor, the recorder's
public key and the id of the newest record, in writing.

</section>
<section data-for="one" data-kicker="Check" markdown>

## Check one record without Pacto

You need [oras](glossary.md#oras), [cosign](glossary.md#cosign), `jq` and
read access to the registry:

```bash
ANCHOR=registry.example/pacto/streams@sha256:3a7f...
oras discover --artifact-type application/vnd.dev.sigstore.bundle.v0.3+json "$ANCHOR"
REC=sha256:...    # one entry of the list
REPO=${ANCHOR%@*}
oras blob fetch --output record.json \
  "$REPO@$(oras manifest fetch "$REPO@$REC" | jq -r '.layers[0].digest')"
cosign verify-blob-attestation --bundle record.json --key recorder.pub \
  --type delivery.pacto.trianalab.io/operation/v1 --insecure-ignore-tlog \
  --digest "${ANCHOR##*sha256:}" --digestAlg sha256
```

The check passes only if the record names this Stage's anchor, so a record
moved from another Stage fails.

</section>
<section data-for="history" data-kicker="Check" markdown>

## Check the whole history

Records run 1, 2, 3 in `.predicate.chain.seq`, each `.predicate.chain.parent`
names the record before it, and the newest record's id must equal the Stage's
`.status.stream.head`. With cluster access, Pacto runs the same check:

```bash
pacto delivery record verify -n prod --stage payments --trust recorder.pub
```

An answer that says `partial` means a change may still have happened.

</section>
<section data-for="exam" data-kicker="Check" markdown>

## Check who ran an exam

An eval runner signs its own answer, and the record keeps it in the verdict's
`citation.runnerBundle`. Check it with the runner's public key, from the team
that runs the evals, and `--type delivery.pacto.trianalab.io/eval/v1`. An eval
verdict with no `runnerBundle` has no runner signature.

</section>
<section data-for="signed" data-kicker="Check" markdown>

## Who signed it { #check-a-version-was-signed }

`pacto publish` signs every version Pacto promotes. Check one with the
publisher's public key:

```bash
cosign verify --key cosign.pub registry.example/acme/payments@sha256:...
```

### Check who signed a golden path

A golden path's signer has its own trust role, `role: template`, so a recorder
key never verifies a golden path. See [Trust](developers.md#trust).

</section>
<section data-for="limits" data-kicker="Limits" markdown>

## Known limits

- Someone who controls both the registry and the cluster can hide the newest
  records, so keep the newest id from each audit.
- With no public log, nothing outside a record shows when it was signed.
- A runner's signature names the runner key, never which model answered.
- A `mira` or `http` verdict is unsigned.

</section>
<section data-for="runs" data-kicker="Turn it on" markdown>

## Measure what Pacto does { #measure-what-pacto-does }

Pacto can record what it catches as unsigned statistics in a registry you name; `pacto stats` and the dashboard Metrics page total them, and nothing leaves your registry.

Recording is off until you name a repository: `PACTO_STATS_REGISTRY` or
`--stats-registry` in CI, and `delivery.stats.repository` in the chart. A
coverage snapshot is written only from the command's own flag:

```shell
pacto fleet status --stats-registry ghcr.io/acme/pacto-stats
```

The [run record reference](integrations/kubernetes/delivery-setup.md#run-record-reference) lists every field and
the two-job CI workflow.

</section>
<section data-for="stats" data-kicker="Read" markdown>

## Read the totals { #metrics }

```shell
pacto stats --registry ghcr.io/acme/pacto-stats --since 30d --by owner
```

An MCP server answers `pacto_stats` when started with `--stats-read-registry`.
The Metrics page's **Speed and safety** tab opens on time to prod, the
changes stopped before they reached consumers and the promotions in the
window, then charts each by week and per environment. Each chart has a
**Why?** note, and an unknown is never drawn as 0. The **Cost** tab reads
OpenCost.

![The Metrics page with the demo's run records: what Pacto caught over time, labelled unsigned statistics](assets/screenshots/dashboard-metrics-light.png#only-light)
![The Metrics page with the demo's run records: what Pacto caught over time, labelled unsigned statistics](assets/screenshots/dashboard-metrics-dark.png#only-dark)

A [signed-in dashboard](integrations/kubernetes/access-and-security.md#sign-in)
counts only the records of services the viewer may list, and marks the answer
`partial`. A dashboard shared with `--allow-anonymous` counts only its own
fleet. These restricted readers see no coverage history.

### Match and completeness trends

The 12-week match and completeness trends come from the
[coverage records](integrations/kubernetes/delivery-setup.md#coverage-records) that
`pacto fleet status` writes.

</section>
</div>

## Try it

List the changes made to a service in the last two hours:

```bash
pacto delivery history --all --service payments --since 2h
```

## Next

See who a change affects before you ship it: [See who a change affects](impact-what-if.md).
