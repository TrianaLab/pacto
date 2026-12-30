# How Pacto works

Pacto compares what each contract declares with what runs, follows every change to the services it reaches and moves versions through your Stages only when you opt in.

The first diagram shows where Pacto's facts come from and who reads them, the second follows one change to production and the third shows the levels of building. Every answer says what Pacto could not see, so `Unknown` never reads as fine.

## See your platform { #see-your-platform }

Contracts and evidence meet in one comparison, and its findings feed one graph:

```mermaid
flowchart LR
    %% caption: Contracts and evidence meet in one comparison, and every answer says how much Pacto saw.
    accTitle: How Pacto sees
    accDescr: Contracts from the registry and evidence from the clusters meet in one comparison. Its findings feed the operational graph, which agents read over MCP and people read in the dashboard and the CLI. Every answer says how much Pacto saw.
    registry[("Registry")]:::registry -- "contracts" --> compare{{"Pacto compares"}}:::gate
    clusters("Clusters"):::cluster -- "what runs" --> evidence("Evidence"):::service
    evidence --> compare
    compare -- "findings" --> opgraph("Operational graph"):::core
    opgraph -.-> known("How much Pacto saw"):::unknown
    opgraph -- "MCP" --> agents(["Agents"]):::agent
    opgraph --> people(["People"]):::actor
```

- A contract says what the authors intend; evidence says what a tool saw running.
- A contradiction Pacto observed is an error; a check it could not make is `Unknown`.
- The graph keeps apart a service, the revisions it publishes and the places each one runs.
- Agents and people query the same graph, and every answer records how complete it is.

<div class="pd-details" markdown>
<section data-for="registry" data-kicker="Source" markdown>

## Registry

Your OCI registry holds every published contract revision, and local folders add the contracts you have not published yet. A **contract revision** is immutable: its identity is the service plus a content digest, never a tag or a version.

In the CLI
:   `pacto fleet search`

For agents
:   `pacto_fleet_search`

- [OCIOps](why-pacto.md#ociops-the-registry-is-the-source-of-truth)
- [Operational graph reference](operational-graph-reference.md#sources)

</section>
<section data-for="registry-to-compare" data-kicker="Arrow" markdown>

## Contracts { #declaration-versus-observation }

A **Contract** is what a service's authors say it is, written in `pacto.yaml`. It records intent only. Ports, scaling and images belong to delivery, and runtime facts travel separately as evidence.

</section>
<section data-for="clusters" data-kicker="Source" markdown>

## Clusters

In Kubernetes the Pacto operator watches each `Pacto` resource, which points at a contract and a workload, and writes the verdict on its status. On your workloads it only reads (`get`, `list` and `watch`).

```bash
kubectl get pactos -A
```

- [Install the Kubernetes operator](integrations/kubernetes/installation.md)
- [Scraping the metrics](integrations/kubernetes/installation.md#scraping-the-metrics): the five Prometheus gauges it exports

</section>
<section data-for="clusters-to-evidence" data-kicker="Arrow" markdown>

## What runs

The operator reads the workloads from the Kubernetes API. With the optional node agent (`nodeAgent.enabled`) it also sees what each pod does on the network, and catches a pod that reports ready while nothing listens on its port.

</section>
<section data-for="evidence" data-kicker="Observed" markdown>

## Evidence { #collectors-and-the-evidence-boundary }

**Evidence** is what a tool saw, such as "a pod listens on port 8080". A **collector** observes a real system and produces a valid `EvidenceSet`, the stable boundary for anything that reports to Pacto. A collector and a plugin extend Pacto in opposite directions: a plugin reads a contract to generate an artifact, and a collector observes a system to produce evidence.

- The runtime watcher for Linux: `pacto run` wraps one command, `pacto agent` watches a host and the operator can run the agent on every node ([runtime conformance](runtime-conformance.md)).

### Evidence from places you cannot watch { #registry-conformance }

Edge sites, air-gapped estates and CI runners sign a report and push it to the Evidence Server (`pacto evidence serve`). Traffic goes one way, every envelope is signed with Ed25519 or post-quantum ML-DSA and your registry is the only store, so the registry needs pull and referrer push on every subject repository. [Evidence protocol and storage](integrations/kubernetes/delivery-setup.md#registry-conformance) lists every requirement, the commands and the wire format.

</section>
<section data-for="compare" data-kicker="Pacto" markdown>

## How Pacto compares { #the-engine }

For each thing the contract requires, such as "the interface `public-api` is served", Pacto looks for a matching observation and gives exactly one result:

| Result | When | Finding |
|---|---|---|
| **Confirmed violation** | An observation contradicts the contract. | `error`, such as `INTERFACE_ABSENT` |
| **Uncertainty** | No usable observation: missing, failed, stale or insufficient. | `unknown`, such as `EVIDENCE_MISSING` or `HEALTH_FAILING` |
| **Satisfied** | An observation agrees with the contract. | None |

### Compliance model { #compliance-model }

The findings give four states: **Compliant**, **NonCompliant**, **Unknown** and **Invalid**. **NotEvaluated** means nothing has looked yet, as for a bundle read off disk; `Unknown` means Pacto looked and could not tell.

</section>
<section data-for="compare-to-opgraph" data-kicker="Arrow" markdown>

## Findings

One line per problem, each with a code. A confirmed contradiction is an error, and a check Pacto could not make is `Unknown`.

- [Validation layers](contract-reference/index.md#validation)

</section>
<section data-for="opgraph" data-kicker="Core" markdown>

## Operational graph { #three-identities }

One read-only view of services, owners, calls and the places each revision runs. It keeps three identities apart: the **logical service** (`payments-api`, owned by payments), the **contract revision** it publishes and the **operational target** where a revision runs, such as `production-eu/customer-a`.

### Environments { #environments }

- An environment is a place a revision runs, such as `staging` or `production`; each place inside one is an operational target.
- `pacto fleet entities --kind environment` lists them and `--kind target` lists the targets, with what each runs.
- With delivery on, each service in each environment is a [Stage](integrations/kubernetes/delivery-operations.md#stages).

### Relationships: declared, observed, inferred { #relationships-declared-observed-inferred }

- **declared**: from a contract's `dependencies[]` and config or policy `ref`s.
- **observed**: seen in running traffic.
- **inferred**: an external system a source recognized in a service's configuration. It never clears a gate.
- **declared+observed**: one edge backed by both.

### Observed dependencies and reconciliation { #observed-dependencies-and-reconciliation }

`pacto otel observe <traces.json>` reads an exported OTLP/JSON trace file. `pacto fleet reconcile --traces <file>` labels each dependency **matched**, **declared-not-observed** or **observed-not-declared**, and answers `insufficient` with no trace data.

In the CLI
:   `pacto fleet map --traverse payments-api --direction dependents`

For agents
:   `pacto_fleet_map {traverse: true}`

</section>
<section data-for="known" data-kicker="Every answer" markdown>

## Knowledge

Every Pacto answer records how much of the world it saw. Each word below is a separate claim.

| Word | Claim |
|------|-------|
| **complete** | Every source answered. Nothing is missing. |
| **empty** | Every source answered and there is genuinely nothing. This is *complete* knowledge of an empty result. |
| **partial** | At least one source was unavailable, stale or itself partial. What you see is a floor. |
| **stale** | Every source answered, but one of them last saw the world a while ago. |
| **unavailable** | A source did not answer at all. Whatever it knows is missing from this answer. |
| **unknown** | No completeness value arrived. This differs from empty. |

Three of these travel in every answer's `meta.completeness`: `complete`, `partial` and `empty`. `stale` and `unavailable` come from the per-source health beside it, and `unknown` is what is left when no answer arrived. A partial answer with zero rows is a set Pacto could not finish building.

</section>
<section data-for="agents" data-kicker="Reader" markdown>

## Agents

Agents read the graph over MCP with read-only fleet tools such as `pacto_fleet_search`, `pacto_fleet_get` and `pacto_fleet_map {traverse: true}`, plus `pacto_impact`. Fleet tools never change a contract, deploy or call a service.

For agents
:   `pacto mcp --fleet`

</section>
<section data-for="opgraph-to-agents" data-kicker="Arrow" markdown>

## MCP

The common way AI agents call tools. Fleet answers carry `asOf` and `completeness`.

</section>
<section data-for="people" data-kicker="Reader" markdown>

## People { #organizational-health-and-knowledge }

The dashboard overview, `pacto fleet attention --summary` and `pacto_fleet_attention {summary: true}` say how healthy the organization is and how much Pacto knows. Pacto computes no score: each count opens the list it counts. Each target answers three questions apart: does it obey its contract, is its health check passing and how recently Pacto looked.

![The Fleet map: the installations it reads, then the dependency map grouped by domain, each domain with its error and warning counts](assets/screenshots/dashboard-graph-light.png#only-light)
![The Fleet map: the installations it reads, then the dependency map grouped by domain, each domain with its error and warning counts](assets/screenshots/dashboard-graph-dark.png#only-dark)

- [Operational graph tallies](operational-graph-reference.md#operational-graph-tallies)

### Owners and teams { #owners }

- Each contract names its owner team in `service.owner.team` and may name one accountable person, the [DRI](glossary.md#dri).
- The dashboard's **Teams** and **People** pages and `pacto fleet entities --kind owner` list what each owner runs.
- Each service says where its owner comes from: `declared`, `declared-via-target`, `attested` or `inferred`.

### Domains { #domains }

- A contract names its business domain in `service.domain`, such as `payments`.
- `pacto fleet map --group-by domain` and the dashboard group the fleet by it; a service with none is listed under No domain.
- [Business domains](operational-graph-reference.md#business-domains) lists the rules.

</section>
</div>

The second diagram follows one change through that graph, from a new revision to the Stages that run it:

```mermaid
flowchart LR
    %% caption: Each consumer gets its own verdict, and a person decides what breaks someone or cannot be judged.
    accTitle: What happens to a change
    accDescr: A new revision is diffed against the last one. Each consumer gets a verdict and the release gate sums them. A clear change moves through the Stages; a change that breaks a consumer or cannot be judged waits for a person. After release the checks keep running.
    newrev("New revision"):::service --> diff("Semantic diff"):::core
    diff --> consumers("Each consumer"):::service
    consumers --> gate{{"Release gate"}}:::gate
    gate -- "clear" --> stages[["Stages"]]:::stage
    gate -- "breaks or unknown" --> person(["A person"]):::actor
    person -- "approves" --> stages
    stages --> after{{"Checks after"}}:::gate
```

- Each consumer's own version range decides its verdict, so one change can break `checkout` and leave `reporting` working.
- A consumer with no range is `unknown`, and unknown never clears a breaking change.
- Delivery is opt-in: only with it does Pacto move versions, and Flux or Argo CD still applies them.
- A version that fails its checks after release rolls back once.

<div class="pd-details" markdown>
<section data-for="newrev" data-kicker="Input" markdown>

## Check a change before it ships

Compare the revision you published last with the one you are about to ship. `pacto impact` reads the fleet through the same source flags as `pacto fleet`; `--local` defaults to `.`.

```bash
pacto impact <old> <new> --local .
```

In the CLI
:   `pacto impact`

For agents
:   `pacto_impact`

</section>
<section data-for="diff" data-kicker="How it changed" markdown>

## Semantic diff

The diff classifies the change as `BREAKING`, potentially breaking or not. See [change classification](contract-reference/index.md#diff).

In the CLI
:   `pacto diff`

</section>
<section data-for="consumers" data-kicker="Who it reaches" markdown>

## Each consumer

Pacto follows every dependent, direct and transitive, to the places it runs and the owners to tell. [What an affected consumer carries](operational-graph-reference.md#what-an-affected-consumer-carries) lists every field. When an offering moves an interface to another adapter, the `portability` section names the live resources the old adapter holds and the consumers it reaches ([interfaces and adapters](contract-reference/index.md#interfaces-and-adapters)).

### Confidence model { #confidence-model }

| Confidence | Meaning |
|------------|---------|
| **contractual** | A declared dependency with a usable compatibility range. |
| **declared** | A declared dependency with no usable range, so there is no verdict. |
| **observed** | Runtime use was observed. Needs `--include-observed`. |
| **corroborated** | The declared and the observed dependency agree. |
| **inferred** | A transitive effect through another affected service. |
| **unknown** | A direct edge with no declaration and no observation. |

</section>
<section data-for="gate" data-kicker="Release gate" markdown>

## Release gate and exit status

Every answer ends in a release gate, `gate`, with the reason in `gateReason`:

| `gate` | Exit | When |
|--------|------|------|
| `blocked` | `1` | A `BREAKING` change reaches a consumer that rejects the new version and runs somewhere. |
| `unverified` | `2` | Nothing blocks, but the answer cannot clear it: partial, or no consumer shown safe. |
| `clear` | `0` | The change is not `BREAKING`, or no service depends on it. |

### The MCP tool and the dashboard { #the-mcp-tool-and-the-dashboard }

`pacto_impact` returns the same answer, and the dashboard shows it on a service's **Impact** page.

</section>
<section data-for="gate-to-stages" data-kicker="Arrow" data-tone="ok" markdown>

## Clear

No consumer would break, so on an automatic level the change goes ahead on its own.

</section>
<section data-for="gate-to-person" data-kicker="Arrow" data-tone="bad" markdown>

## Who is asked and why

Each contract lists the versions of each dependency it accepts. If payments 3.0.0 removes a field and checkout still accepts only 2.x, the change waits for the checkout team.

### What Unknown means

Every check answers Pass, Fail or Unknown. Unknown means Pacto could not see enough to say, such as a breaking change that no contract depends on. It holds the change for a person, who can reject it or accept the unknown, and the record names who accepted it.

</section>
<section data-for="person" data-kicker="Person" markdown>

## Who may approve

Agents can plan, ask for and cancel their own changes; only people approve. The person who asked cannot approve. See [where approving works](integrations/kubernetes/delivery-setup.md#where-approving-works).

### Where you follow it

- The dashboard's Delivery tab, once it knows who you are.
- `pacto delivery status`, `pacto delivery plan` and `pacto delivery history`.
- Agents use `pacto mcp --delivery`. There is no approve tool.

</section>
<section data-for="person-to-stages" data-kicker="Arrow" markdown>

## Approves

The record names the person who approved, with the sign-in they used.

</section>
<section data-for="stages" data-kicker="Stage" markdown>

## Stages and records

Each service in each environment is a **Stage**, and it takes only versions published with `pacto publish` and signed. Every change that ends can leave a signed record in your registry once you turn on the recorder.

### What delivery needs

- Kubernetes 1.30 or later, with Flux or Argo CD.
- Your OCI registry, for contracts, versions and records.
- For a person to approve, a cluster that knows how recently they signed in.

### The four levels

| Level | Who moves a version |
|---|---|
| **observe** | Your GitOps tool; Pacto writes what it would have done |
| **advise** | A person asks or approves |
| **auto-nonbreaking** | Pacto for non-breaking changes, a person for the rest |
| **autonomous** | Pacto, unless a consumer would break or a check is Unknown |

### Cold start: begin by watching

A new Stage starts on observe and changes nothing.

### Earned autonomy: Pacto proposes, a person decides { #earned-autonomy-pacto-proposes-a-person-decides }

After 10 good versions by default, Pacto proposes the next level, and a different person approves each step up. [Ladder reference](integrations/kubernetes/delivery-setup.md#autonomy-reference) has the rules and [Leaving observe](integrations/kubernetes/delivery-setup.md#leaving-observe) the steps.

### The audit log { #audit-log }

- The dashboard's **Audit log** answers who changed what, where and when, from every artifact and referrer Pacto stored in your registries.
- A registry Pacto cannot read is Unknown: its events are left out of the counts, never read as none.
- [Where records live](investigate-a-problem.md#where-records-live) shows how to read the same history without Pacto.

</section>
<section data-for="after" data-kicker="Check" markdown>

## Checks after { #what-happens-to-a-change }

After Flux or Argo CD applies a version, Pacto checks that it does what its contract says, plus any health checks you add. A failure rolls the version back once, even an hour later. With nothing safe to go back to, the Stage freezes and waits for a person.

### Step-down: one failure costs one level

When a version Pacto shipped with no person fails, the Stage also drops one level and earns it back from zero. An Unknown never causes a step-down.

</section>
</div>

Building something new is choosing how deep to go, through five levels of
the same building blocks.

## Levels of building { #levels }

Each level opens the one below it:

```mermaid
flowchart TB
    %% caption: Building is choosing how deep to go. Stop at the highest level that does the job.
    accTitle: The levels of building
    accDescr: Level 1 is a service and the offerings it uses. Level 2 is an offering, which answers a level 3 interface and binds a level 4 adapter. The adapter needs a level 5 producer, which acts inside its scope. The platform, with its environments, ladders and gates, is where and under which rules every level runs.
    lservice("1 Service"):::service --> loffering("2 Offering"):::core
    loffering --> linterface("3 Interface"):::registry
    loffering --> ladapter("4 Adapter"):::external
    ladapter --> lproducer("5 Producer and scope"):::cluster
    lplatform[["The platform"]]:::stage -.-> lservice
```

- A newcomer can stay at level 1 for good: connect a service to what the platform offers.
- Going deeper is always the same step: open the box to see how it is made.
- Every level is a signed building block, planned the same way in the CLI, over MCP and in the dashboard.
- The platform is no level: it says where and under which rules every level runs.

<div class="pd-details" markdown>
<section data-for="lservice" data-kicker="Level 1" markdown>

## Level 1: service

The offerings a service uses and the values it sets.

- [Use what your platform offers](developers.md#service)
- A golden path is a ready service with its offerings: [Save it as a golden path](offer-to-teams.md#golden-path)

</section>
<section data-for="loffering" data-kicker="Level 2" markdown>

## Level 2: offering

What teams can request and how it is built.

- [Offering](offer-to-teams.md#offering)

</section>
<section data-for="linterface" data-kicker="Level 3" markdown>

## Level 3: interface

The fields a team fills, the same on every platform.

- [Interface](offer-to-teams.md#interface)

</section>
<section data-for="ladapter" data-kicker="Level 4" markdown>

## Level 4: adapter

How this platform turns a request into resources.

- [Adapter](offer-to-teams.md#adapter)

</section>
<section data-for="lproducer" data-kicker="Level 5" markdown>

## Level 5: producer and scope

What creates the resources and where it may act.

- [Producer and scope](offer-to-teams.md#producer-and-scope)

</section>
<section data-for="lplatform" data-kicker="Beside the levels" markdown>

## The platform

Where services run and under which rules: environments, ladders, gates, data sources and agent permissions.

- [Ladders and gates](integrations/kubernetes/delivery-operations.md#ladders)

</section>
</div>

## Try it

Ask which services depend on `payments-service` in the demo fleet, from a clone of the repository:

```bash
pacto fleet map --traverse payments-service --direction dependents --local examples/demo/bundles
```

## Next

Look up any term on this page in the [glossary](glossary.md).
