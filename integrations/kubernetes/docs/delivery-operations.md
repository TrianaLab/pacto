# Delivery reference: plan, propose and approve

How a change is planned, proposed and approved, for
[Pacto delivery](delivery.md).

Every change to what a Stage runs takes four steps: list the candidates, plan,
propose and approve. The plan tells you, before anything moves, which checks
pass and who would be asked. Setting up a Stage is in
[Delivery reference: setup and gates](delivery-setup.md).

Select a step for its command and what it checks:

```mermaid
flowchart LR
    %% caption: A change is planned, proposed and approved; a person can cancel or roll it back.
    accTitle: Plan, propose and approve
    accDescr: List candidates, plan a version, propose it with the plan's digest and approve it. A plan can name a consumer to ship first. Pacto raises its own operations for a new publisher or a provision. Roles decide who may do what, and a change can be cancelled or rolled back.
    cand("candidates"):::service --> plan("plan"):::core
    raised("Raised by Pacto"):::core --> plan
    plan --> propose("propose"):::core
    plan -.-> first[["Consumer first"]]:::stage
    propose --> approve{{"approve"}}:::gate
    approve --> cancel("Cancel or roll back"):::bad
    approve -.-> who(["Who may do what"]):::actor
```

- `candidates` lists the versions a Stage may take, and the operation records the digest.
- `plan` predicts each gate's verdict and the one question a person would be asked.
- `propose` refuses with `PlanStale` when anything moved since the plan.
- Agents propose and cancel their own changes; only people approve.
- `cancel` works until the Stage moves; after that, propose a rollback.

<div class="pd-details" markdown>
<section data-for="cand" data-kicker="Step 1 of 4" markdown>

## Candidates

To see first where
each Stage stands and why a version cannot move yet, run
`pacto delivery status --service <service> --why`; see
[status, progress and lifecycle](delivery-status.md).

```bash
pacto delivery candidates -n prod --stage payments
pacto delivery plan -n prod --stage payments --to 3.0.0
pacto delivery propose -n prod --stage payments --to 3.0.0 --intent-digest sha256:...
pacto delivery approve -n prod <operation> --decision approve
```

`candidates` lists the versions a Stage may take, with their digests. `--to`
takes a version, a tag or a digest; a version or a tag must name exactly one
candidate, or Pacto refuses it and says why. The operation records the digest.

</section>
<section data-for="plan" data-kicker="Step 2 of 4" markdown>

## What a plan says

`plan` predicts each gate's verdict and the one question a person would be
asked. Its `next` lines say which teams must sign, that an agent cannot answer
and that an operation nobody decides before its approval deadline (24 hours
unless the Stage's `deadlines.approval` says otherwise) concludes Expired. A
Rejected plan asks nobody anything; its failing verdict says what to do first.
A promote held for a person on a frozen Stage also lists the `StageFrozen`
conflict, and `next` says that even once approved it waits until a person
unfreezes the Stage. `propose` with the plan's intent digest refuses with
`PlanStale` if anything moved since. The digest also binds the reason and the
on-behalf-of person, so pass the same ones you planned with: when they explain
the difference, `PlanStale` names them.

</section>
<section data-for="propose" data-kicker="Step 3 of 4" markdown>

## Propose

`propose` with the plan's intent digest raises the operation. It refuses with
`PlanStale` if anything moved since the plan; see
[What a plan says](#what-a-plan-says).

</section>
<section data-for="approve" data-kicker="Step 4 of 4" markdown>

## Approve

`approve` decides as your kubeconfig signs you in. Where the Stage asks for a
recent sign-in, it makes you log in again in your browser through its own
`pacto-approve` client instead, so it needs the issuer the cluster trusts
(`--oidc-issuer-url` or `PACTO_DELIVERY_OIDC_ISSUER_URL`). Where the
installation accepts signed approvals, it signs your decision keyless after a
fresh login and pushes it to the registry, and `--intent <record reference>`
approves with no kubeconfig. See
[approve from the terminal](delivery-identity.md#approve-from-the-terminal).

</section>
<section data-for="first" data-kicker="Order" markdown>

## When another service must move first

When a promote breaks a consumer, the plan names a version of that consumer to
ship first: one that accepts both the running and the new provider version,
fits the other services there, is newer than what runs and was offered by its
upstream Stage. It shows in `plan`, `explain`, `status.plan.order` and the
dashboard's **Update these first**. While a change waits, the promoter plans
again, so a consumer that moved stops being asked and one newly broken is
asked. Pacto never promotes the other service itself.

Only consumers in the same environment count. A Pacto's
`delivery.pacto.trianalab.io/environment` label places it; without one, it is
where a Stage's Kustomization applies (`targetNamespace`), even if you deployed
it there for another environment, so label it then. A Pacto that cannot be
placed counts everywhere and, as a consumer, asks a person.

</section>
<section data-for="raised" data-kicker="Promoter" markdown>

## Operations Pacto raises { #confirm-a-new-publisher }

Only the promoter raises an Operation of type
`delivery.pacto.trianalab.io/trust`, named `<stage>-trust-<10 hex>` after the
signer, when a Stage that watches the registry finds a CI signer no rule, pin
or policy covers. Its `spec.params.publisher` holds the signer's issuer, subject
and repository, and its plan holds for a person. Approve it like any held
operation. It changes no pointer: a confirmed signer becomes a pin, and its
versions still pass every gate. See
[confirm a new signer](delivery-security.md#confirm-a-new-signer).

### Provision an offering

Under profile idp, the promoter raises an Operation of type
`delivery.pacto.trianalab.io/provision`, named `<stage>-provision-<10 hex>`,
when the revision running in the Stage's environment asks an accepted offering
for a change. Its plan lists every create, update, replace and delete, and its
`spec.params.planDigest` binds the approval to those changes. A destructive
change or a production environment always waits for a person. It moves no
pointer: `Succeeded` means the signed intent was handed to the provider's
adapter, and Resources shows what the adapter reports. Plan one with
`pacto delivery plan --type provision`. See
[Provision with the first-party adapter](../../first-party-adapter.md).

</section>
<section data-for="who" data-kicker="Roles" markdown>

## Who may do what

| Identity | May | May not |
|---|---|---|
| Agent (its service account or `pacto:agents`) | propose, read and cancel its own operations | approve, freeze, unfreeze, write status, edit the pointer |
| Person | propose, read and cancel any operation, approve a question when they may update the workload (and, with team narrowing, are in a team asked), freeze, unfreeze | write status (beyond clearing a Stage's `upstreamSeen`) |
| Break-glass (`pacto:break-glass`) | override and edit `spec.ref.digest` | |
| Promoter | write status, raise its own operations and open an `autonomy-ramp` | sign or push |
| Recorder | write the record fields and finalizer, an Approval's `status.record`, `spec.record` and `spec.signedAt`; sign and push records | anything else |

Admission requires an Approval's `spec.by` and `spec.groups` to match the
requesting user, and a `spec.authTime` to match its login time. The promoter
does not count a login older than `delivery.promoter.authFreshness` when you
[set one](delivery-identity.md#a-recent-sign-in-to-decide), an approval from
the operation's own actor or
whoever it acts for, one from someone who may not update the Stage's
workload, one from outside the teams asked when team narrowing is on, one given before the
question was last asked, an accepted unknown where an approval is needed or an
approval once the version shipped. The operation's `status.message` says why
an Approval does not count. Once given, an Approval's spec cannot
change; the promoter makes its operation its owner, so deleting the operation
deletes its Approvals. A break-glass edit of the pointer is never undone: it
is recorded as a witnessed override and the Stage freezes.

Only the promoter may create an `autonomy-ramp` operation, the
[service-wide raise](delivery-environments.md#the-service-wide-raise), and
names ending in `-ramp-<10 hex>` are reserved to it. Its `params.stages` is
part of the intent digest, so the approval binds exactly the Stages it lists.
An approval of it counts only when the approver may update the workload of
the first Stage and of every listed Stage.

With the [recorder](delivery-signed-approvals.md) on, an
Approval counts only once its signed record exists and verifies. The recorder
signs an Approval made in the cluster on behalf of its author; an approval a
person signed keyless counts once the promoter verifies its record itself,
dated by the signature's verified time.

</section>
<section data-for="cancel" data-kicker="Undo" markdown>

## Cancel and roll back

`cancel` works until the pointer moves; after that,
propose `--type rollback --undoes <operation>`. A rollback
runs no gates, so only a person or break-glass may roll back a rollback or an
override: an agent proposes a promote of that version instead, which the gates
judge. One check applies to a rollback a person or agent raises: when a
consumer's range does not accept the version it returns to (checkout moved to
`^3` and the rollback goes back to 2.x), that consumer's team approves it
first. Nothing Pacto cannot see holds a rollback, and the promoter's own
rollbacks never wait. An agent may
cancel only an operation it proposed; a rollback or freeze the promoter raised,
or anyone else's operation, is cancelled by a person or break-glass. Once an
operation has moved the pointer nobody deletes it, not even break-glass:
re-checks, rollbacks and history cite it. Only the promoter (after
`delivery.recorder.operationTTL`, and never the one the Stage runs) and the
namespace controller remove it. With the recorder off, history names any seq
whose Operation is gone. Names ending in `-rollback`, `-freeze` or `-stepdown`,
and `<stage>-auto-` or `<stage>-witnessed-` names, are the promoter's own:
admission refuses them to everyone else, so nobody can take the name of a
rollback before the promoter raises it.

`pacto mcp --delivery` gives agents the tools
[Which tools exist](../../mcp-integration.md#which-tools-exist) lists, with
propose and cancel only when the apiserver says the caller is an agent.

</section>
</div>

## Try it

See which versions the `payments` Stage in prod may take:

```bash
pacto delivery candidates -n prod --stage payments
```

## Next

See where each Stage stands and why a version cannot move yet: [Status, progress and lifecycle](delivery-status.md).
