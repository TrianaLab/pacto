# The service page

Open a service in the dashboard to see everything Pacto knows about it on one
page: who owns it, which contract it runs, what it depends on and where it runs.
An empty area always says why it is empty.

## What the page answers

The page header names the service, its owner and one sentence that says whether
it is OK, with the one action that fixes the most urgent problem. The page has
four tabs:

- **Overview** shows **Where it runs** with one box per environment that opens
  its Stage, what to do about the service (its part of the team's to-do list)
  beside the service's neighbourhood as an isometric drawing, **Uses** (the
  services and offerings it depends on) and **Is called by**.
- **Changes** shows the revision running now, the next draft, older versions and
  **What would my next change break?**, which counts the real callers of the
  draft.
- **History** lists what happened to the service, newest first.
- **Cost** shows what the service costs where Pacto can read it.

**More** in the header holds Change owner, Request a resource, View file,
Retire version and Deprecate. An empty area always says why it is empty.

## Overview

The Overview tab answers whether the service is OK above the fold, in this order:

- **Where it runs** draws the service's ladder: one box per environment with the
  versions it runs, its state and its clusters. The checks before each step sit
  between the boxes. A box opens its Stage, and **Environment** opens the
  environment's panel.
- **To do** is Home's to-do list narrowed to the service, in the same groups
  and cards, counted as **2 of the payments team's 21**. A Fix card says
  whether it keeps a release waiting. **Why?** opens the cause with its
  evidence, its owner and the next step. **Fix** opens the change on the exact
  contract line. An agent has no list here: agents propose and a person
  decides. On a wide screen the list sits beside the drawing **What is around
  it, and does every version fit?**, which shows the service's neighbourhood
  with the shared drawing controls and its table view; on a narrow screen it
  sits above the drawing.
- **Uses** lists the services and offerings the service depends on, dependencies
  and requested resources in one list, each with its state.
- **Is called by** names up to eight callers, counts the rest and counts the
  callers your permissions hide without naming them.

**All findings**, under **More details**, lists the findings the to-do list
does not already show.

Operations such as Promote, Freeze and Roll back live on each Stage page, the one
home of every operation on a Stage.

**More details**, a fold closed by default, holds the rest of what Pacto knows:
every finding, the golden path the service was created from, its targets, its
environments, its security, its observed runtime, its contract completeness,
its recent runs, its evidence and what Pacto cannot see.

## Owner and contract

The owner line under the title names the owning team. It reads **No declared
owner** when a readable contract revision exists and none of them names an owner,
and **Owner unknown** when Pacto could not read any of the service's contracts
and no operational target reports the contract it runs. The fleet counts both as
unowned, and both link to the service's `unowned` to-do item. A mark after an
owner that no revision declares, such as a resource's provider owner, says in its
tooltip where the owner comes from. **More** > **Change owner** proposes a new
owner through the same review and publish as every other change.

Under **More details**, **Contract completeness** draws one ring segment per
section, declared, inferred only, missing or unknown, and links to the contract.
**Where the values come from** marks each field of the current revision as
declared, accepted, attested or inferred in its tooltip, with its source and
when Pacto read it. Inferred values are muted and filterable.

## Dependencies

**Uses** lists every dependency the contract declares and every resource the
service requests. A dependency on a fleet service links to that service. An
**external** dependency is delivered outside Pacto and shows the version the
contract declares. An **unresolved** dependency matches nothing Pacto knows.
A dependency whose provider version falls outside the range the contract
accepts turns the dependency red and appears as a Fix in **To do**. Pacto
counts dependencies your Kubernetes permissions hide and never names them.

## Resources

A requested resource in **Uses** links to its offering, where **Requested by**
names the service. **More** > **Request a resource** opens the
[request](provision-infrastructure.md#resources-a-service-consumes) for this
service. The phase of a resource per environment is never the service's health.

![The catalog-service service page](assets/screenshots/dashboard-service-resources-light.png#only-light)
![The catalog-service service page](assets/screenshots/dashboard-service-resources-dark.png#only-dark)

## Environments

The **Environments** fold under **More details** lists each environment the
current revision declares or a target you can see reports. **Observed** names the
environments its targets run in, each linked to its Stage or its target.
**Declared** counts persistent, temporary and expired environments and names
each one. An expired environment is never deleted; see
[temporary environments](contract-reference/environments.md#temporary-environments).
The promotion order is drawn by **Where it runs**.

![The storefront-web service page](assets/screenshots/dashboard-service-environments-light.png#only-light)
![The storefront-web service page](assets/screenshots/dashboard-service-environments-dark.png#only-dark)

## Changes, History and Cost

- **Changes** shows the revision running now, the next draft and older
  versions, with **Compare** and **View file**. **What would my next change
  break?** opens with the unpublished draft selected, or says **No unpublished
  change yet**, and counts the service's real callers; see
  [a service's changes](service-changes.md).
- **History** is the Audit log filtered to the service, with the contract
  changes under it.
- **Cost** shows the service's OpenCost figures. A figure OpenCost does not
  report stays Unknown, and Pacto never estimates one.

**More** in the header holds Change owner, Request a resource, View file,
Retire version and Deprecate, the last two in red.

## Found running and external systems

A service found running with no contract is titled by its workload name and
offers **Describe it in a contract**, which opens **Build a service** started
from its running workload, named after it. An external system's page offers
no operate or retire action and says **Pacto can't check this yet: no contract
validation, no runtime signal**.

## Golden paths and created services

A service created from a [golden path](golden-paths.md) shows **created from**
under **More details**, linked to the path and its revision: its contract
records the origin, and Pacto did not observe the creation. When the path has a
newer revision, a note says how far behind the service is and gives the upgrade
command. Upgrading is your choice: nothing fails while it waits.

## Readiness, policies and configuration

The readiness bar tallies every known revision as passing, below its own
threshold, assessment expired or not assessed, and each bucket opens those revisions. **Policies** and
**Configuration** show what the current revision declares. For a schema inside
the bundle, the page shows its title, description and properties, read from the
bundle when the page is requested. A policy that references another contract
links to that contract, which holds its content. A configuration that
references another contract links to it and, once the reference resolves,
shows the provider, its version, the selected configuration and that
schema's content inline. An unresolved reference shows why. A schema Pacto
cannot read shows why too.

## Bundle signatures and referrers

Only a registry source checks signatures. When the dashboard reads a revision
from a registry, it lists the OCI referrers attached to the revision's digest,
reads who signed each Sigstore signature and checks that signer against a
publisher rule, a person's pin or a signed delivery policy
([which publishers Pacto accepts](integrations/kubernetes/delivery-security.md#which-publishers-pacto-accepts)).
`publish.sign` never decides. Revisions read from a local directory, the
cache or a catalog read **Not checked**.

| Status | When |
|---|---|
| `verified` | A signature verifies and its signer is accepted by the installation's rule, a pin, a verified policy or, for an [external system](external-catalog-reference.md), its release signer |
| `unverified` | A signature verifies, and no rule, pin or policy accepts its signer. The page names who signed in the reason and the rule's identity as the **Expected signer** |
| `unsigned` | No Sigstore bundle is attached to the digest, or the attached bundles hold no signature |
| `unknown` | Pacto could not decide: the registry could not list the referrers or returned only their first page, the revision has no digest, the trusted root could not be fetched, the checks ran out of time or the rule was `inferred`. The reason is shown |

- `source` says what decided: `rule`, `pin`, `policy`, `release`,
  `inferred` or `none`, shown as a mark on the revision page's **Checked
  against** row.
- When the dashboard reads the installation's `publishers.json` and pins from
  the cluster, it judges as the promoter does. Without them it infers a rule
  from where the revision lives, such as `ghcr.io/acme`, and an accepted
  signer reads `unknown` with source `inferred`: that rule matches any
  organization's CI on its own artifacts, so it never makes a signature
  verified.

A key or KMS signer reads `unknown` because the bundle carries no public key and
the dashboard never calls a contract's KMS. Legacy cosign `.sig` tags are not
read. On GHCR it reads `pacto publish`'s `pacto-sig-` tags, never the
`sha256-<hex>` index.

Each result is cached for 5 minutes, and a failed check for 1 minute. The
checks of one refresh share a 20 second budget. `pacto fleet` runs the same check on
each registry reference given with `--oci`. The result is the `provenance` field of each revision in
`pacto_fleet_get` and in `/api/fleet/entities/revision?key=<key>`.

## Vulnerability state

The service detail behind the page carries `security`
([statuses and reasons](vulnerabilities.md#statuses-and-reasons)):

- Read from `GET /api/fleet/entities/service?key=<key>` once a registry
  source read vulnerability evidence for one of the service's revisions.
- Each running revision, the worst first, at most 5 of `runningTotal`, and
  the newest revision.
- Per revision: packages, open vulnerabilities by severity, trusted VEX
  statements, accepted exceptions and the last scan with its scanner. Its
  status is `scanned`, or `unknown` with the reason.
- `untrusted` counts evidence no trusted publisher signed; it is never used.

## Declare an inferred service

An [inferred service](operational-graph-inferred.md) lists the drafts saved
for it. **Accept** or **Edit** on a draft opens **Declare this service**.

![The Declare panel of legacy-billing](assets/screenshots/dashboard-declare-panel-light.png#only-light)
![The Declare panel of legacy-billing](assets/screenshots/dashboard-declare-panel-dark.png#only-dark)

- **What it shows.** Opening it plans what
  [`pacto block publish service --start workload:<name>`](publishing.md#declare-a-running-service) would publish,
  reading the cluster with your own credentials: the version, the signer, one
  row per proposed range with an accept box and a mark for where it comes
  from, then `pacto.yaml`, `pacto.inferred.yaml` and the drafts, collapsed.
  Only a checked range is declared as accepted.
- **Who may.** A signed-in person, or anyone on a local dashboard. Signing,
  saving a draft and accepting one need `update` on the workload in its own
  cluster, the rule delivery applies to approvals. A sign-in link or a
  dashboard without sign-in plans nothing. The panel shows only on a
  dashboard with a registry to publish to (`--registry`, the chart's
  `registry` value). Elsewhere the page names the `pacto block publish service --start workload:<name>` command
  to run instead.
- **Sign.** With a signing client Fulcio trusts
  ([signing in the dashboard](integrations/kubernetes/dashboard-authentication.md#sign-declarations)),
  a person who signed in through OIDC gets **Sign as** their name. It asks for a
  fresh login with a second client, so the token Fulcio sees is never the
  session's, then shows the whole plan again and publishes on **Publish**.
- **Save draft.** Everywhere else, after a token sign-in or on a local
  dashboard, **Save draft** writes an unsigned, write-once `draft-<n>` tag on
  your behalf. A shared dashboard saves drafts only with its own push
  credential; without one the panel shows the reason and the command.
- **Accept a draft.** **Accept** on a draft written by `pacto block publish service --start workload:<workload> --draft`,
  an agent through `pacto_block_publish` or this panel first shows that draft's own
  plan, with every change nothing backs, and then signs it. A draft that
  changed since you read it is refused as stale. Drafts never become versions.
- **The command.** The panel always shows the CLI command that does the same
  in a terminal, such as
  `pacto block publish service --start workload:<workload> --registry <registry> --from-draft draft-<n>`.
  A second line gives the same command with `--pr`, which opens the pull
  request into the service's repository with your own Git token from your
  machine ([Open a pull request](publishing.md#open-a-pull-request)); the
  dashboard never holds a Git credential.
- **Links.** An old link with `?declare=1` opens **Build a service** started
  from the workload; with `?drafts=1` it opens the drafts.
- **Claim.** An external system's page opens the same panel from **Claim**
  in its Owner line to [claim it](inferred-contracts.md#claim-an-external-system).
  It asks for the owner team and an optional service name first and needs no
  workload right, because the owner rule decides. A shared dashboard only
  signs a claim.
