# Release C security audit report

This report records the release-C security audit (plan id SEC-C, story #452).
It is written from the committed ledger,
[`release-c-findings.yaml`](release-c-findings.yaml), which
`TestReleaseCSecurityLedgerIsClosed` checks on every pull request
(`SEC_C_FINAL=1` refuses any open row).

## Scope

| Item | Value |
|---|---|
| Base (`C_BASE`) | `b0d768f62` (`chore: version packages (#616)`), the last release-B Version PR on `main`: core `v4.6.0` and operator `v6.6.0`. The `v4.6.1` tag is not reachable from `main`, so it is not used as the base |
| Head audited | `0801e3361` on `feat/sec2-trust` (PR #648). The merged head is `c09e29b9f`: this report (`c94f2c2de`) and two test-only commits after the audited head (`c68e647ed`, `c09e29b9f`). PR #648 merged into `main` as the squash commit `1c8b47135` |
| Diff size | `git diff --shortstat b0d768f62...0801e3361`: 4936 files changed, 584981 insertions, 51287 deletions (published demo bundles and generated files included). At the merged head (`b0d768f62...c09e29b9f`, the same tree as `1c8b47135`): 4937 files changed, 585420 insertions, 51287 deletions |
| Earlier carriers | PR #641 (batch-1 integration), PR #646 (wave 8 follow-ups) and PR #648 (this branch); a fixed row cites its commit or the PR that carried it |

## Method

- **Threat model by actor.** Thirteen actors (A1 to A13): a malicious or
  compromised agent, a team member with only service rights, a compromised CI
  identity, a malicious producer or package publisher, a malicious golden path
  author, a compromised child installation, a compromised cluster member, an
  outside attacker reaching the dashboard, Evidence Server or registry, an
  insider with break-glass, a hostile external-check provider, a registry
  writer, an Argo CD or Flux object editor and the confused deputy and replay
  of signed records. Each refusal has one test that checks it.
- **Kind baseline.** Each of the 28 kind-baseline findings (S-01 to S-28) was
  verified in code with its own test and mutation check (phases P1 to P3).
- **Phases.** P0 inventories and the ledger; P1 to P3 the kind baseline; P4
  authority; P5 the network edge; P6 the OCI supply chain; P7 the CI and
  GitHub Action supply chain; P8 secrets; P9 the scanners; P10 the kind attack
  scenario; P11 the red team round; P12 an independent round of eight chunk
  reviewers, ten actor reviewers and refuters, with fix phases P12-fixA to
  P12-fixM; P13 and P13b post-quantum readiness.
- **Scanners.** `/security-review` over the release-C diff, CodeQL (default
  setup, PR ref), govulncheck, npm audit, Trivy (per image) and dependency
  review. On PR #648 at `c0559f21f` (2026-12-08) CodeQL read 0 open alerts and
  Trivy, dependency review and `security-required` were green.
- **Kind cases.** `tests/acceptance/kind/security-attacks.sh` runs
  15 cases on one cluster, each asserting a refusal (or, for
  `team_flux_in_listed_namespace`, that a team's ordinary deploy is
  admitted): `operator_creates_only_its_dashboard_rbac_by_name`, `pacto_identities_never_write_workloads`, `dashboard_anonymous_write_refused`, `spec_verify_edit_refused`, `no_canary_in_logs`, `post_quantum_trust_rule`, `operator_post_quantum_records`, `member_handoff_outside_placement_refused`, `environment_installer_reads_no_other_environment`, `installer_account_only_for_compositions`, `installer_namespace_writers`, `installer_listed_namespace_reads`, `team_flux_in_listed_namespace`, `privileged_field_exposed`, `written_outside_block_refused`. Other kind scenarios
  (least privilege, environment offerings, multi-cluster, delivery and the
  catalog scenarios) cover the rest in CI.
- **One finding, one regression test, one mutation check.** Every fixed row
  names its test and the mutation that turned it red; every refuted row names
  the test that pins the refusal it relied on.

## Results

201 findings: 175 fixed and 26 refuted, none open.

| Severity | Fixed | Refuted | Open |
|---|---|---|---|
| critical | 4 | 0 | 0 |
| high | 33 | 14 | 0 |
| medium | 87 | 9 | 0 |
| low | 51 | 3 | 0 |

| Source | Fixed | Refuted | Open |
|---|---|---|---|
| codeql | 1 | 0 | 0 |
| kind-baseline | 28 | 0 | 0 |
| p12-independent | 66 | 0 | 0 |
| red-team | 7 | 2 | 0 |
| security-review | 16 | 1 | 0 |
| threat-model:A1 | 4 | 5 | 0 |
| threat-model:A10 | 8 | 1 | 0 |
| threat-model:A11 | 3 | 0 | 0 |
| threat-model:A12 | 1 | 1 | 0 |
| threat-model:A13 | 0 | 2 | 0 |
| threat-model:A2 | 2 | 1 | 0 |
| threat-model:A3 | 10 | 5 | 0 |
| threat-model:A4 | 12 | 2 | 0 |
| threat-model:A6 | 3 | 0 | 0 |
| threat-model:A7 | 4 | 0 | 0 |
| threat-model:A8 | 8 | 5 | 0 |
| threat-model:A9 | 2 | 1 | 0 |

| Owner | Fixed | Refuted | Open |
|---|---|---|---|
| #600 | 15 | 7 | 0 |
| 452-R1 | 11 | 0 | 0 |
| 508-S9 | 1 | 0 | 0 |
| 510-S10 | 13 | 2 | 0 |
| 510-S2 | 1 | 0 | 0 |
| 511-S9 | 35 | 6 | 0 |
| 512-S7 | 11 | 5 | 0 |
| 514-S4 | 3 | 0 | 0 |
| 515-S11 | 0 | 2 | 0 |
| 515-S13 | 35 | 3 | 0 |
| 515-S14 | 24 | 0 | 0 |
| 515-S15 | 2 | 0 | 0 |
| 515-S5 | 16 | 0 | 0 |
| 515-S8 | 8 | 1 | 0 |

## Kind baseline (S-01 to S-28)

- **S-01** (511-S9, fixed): A gate provider got the promoter's gate input on an internal address, or answered without bound. Test: `pkg/delivery.TestGatesReadAnAnswerOverOneMiBAsUnknown`.
- **S-02** (512-S7, fixed): An offering exposed a field that grants access through a path the classes missed (hostPID, hostIPC, automountServiceAccountToken, labels,.... Test: `pkg/block.TestPrivilegedTunableIsTierNotTunable`.
- **S-03** (515-S5, fixed): Installing an XRD, a Composition or a provider package needs write on apiextensions.crossplane.io and pkg.crossplane.io; if core held it, whoever.... Test: `integrations/kubernetes/internal/controller.TestCoreHoldsNoInstallRBAC`.
- **S-04** (515-S5, fixed): A provider-kubernetes Object or provider-helm Release passes an allowlist of managed-resource kinds while its manifest is a ClusterRole, and a.... Test: `pkg/schemax.TestPrivilegedPaths`.
- **S-05** (515-S14, fixed): An import wrote the acceptance, then the overlay that narrows it, and a crash or registry error fell between the two writes. Test: `internal/app.TestImportOverlayMissingIsNotAccepted`.
- **S-06** (511-S9, fixed): Settings self-adoption copied chart values into a published settings artifact. Test: `internal/app.TestSelfAdoptionPublishesNoSecret`.
- **S-07** (511-S9, fixed): The person who asked for a change, or an agent naming itself or that person, approved it; or the promoter's bind reached a role other than the.... Test: `pkg/delivery.TestAdmitPrincipal`.
- **S-08** (511-S9, fixed): An agent-access change widened an agent's tools or namespaces through a rollback by digest, edit.reset or a contract or golden path declaring an.... Test: `internal/app.TestAgentNarrowsAloneAndWaitsForAPersonToWiden`.
- **S-09** (515-S14, fixed): A child installation's federation credential reached the child's /mcp, which served write tools, and cycle detection compared endpoint strings. Test: `internal/cli.TestFederationScopeRefusesWrites`.
- **S-10** (515-S5, fixed): Crossplane resolves package dependencies automatically and Helm https charts cannot be digest-pinned. Test: `integrations/kubernetes/internal/idpinstalls.TestIdpInstallsRefusesUnpinnedChart`.
- **S-11** (515-S8, fixed): A golden path shipped a CI workflow or a file under .git, a name with .., an absolute path or a symlink, or a Backstage template was used live. Test: `pkg/block.TestCheckTemplatePath`.
- **S-12** (511-S9, fixed): An impact gate set to allow on unknown, or a fleet source that is down, let a change ship whose consumers Pacto cannot see. Test: `pkg/delivery.TestImpactGateUnresolvedConfigRef`.
- **S-13** (512-S7, fixed): Two plans from the same block head both publish, or a delete planned while nothing used the block publishes after a consumer appeared. Test: `pkg/block.TestPublishRefusesStaleBase`.
- **S-14** (515-S14, fixed): A source read as the operator's own federated identity sent its projected token to an endpoint impersonating Argo CD. Test: `internal/app.TestInstalledSourcesTokenBoundToHost`.
- **S-15** (511-S9, fixed): A scale-override set replicas outside the contract range or quota, or fought a self-healing applier, or outlived its window. Test: `integrations/kubernetes/internal/delivery.TestScaleOverrideRecordsBeforeItWrites`.
- **S-16** (511-S9, fixed): Lowering the write-scale level shrank RBAC before the objects Pacto manages were handed over. Test: `internal/app.TestSettingsPlanLoweringTheLevel`.
- **S-17** (512-S7, fixed): During the managed-by migration selectors on the new value miss objects written with pacto-operator, and the upgrade guide did not name the.... Test: `tests/architecture.TestMigrationNamesTheManagedByWindow`.
- **S-18** (515-S13, fixed): The vcluster composition exported an admin kubeconfig Secret into the XR's namespace with no rule on who reads it, and expired environments were.... Test: `integrations/kubernetes/internal/admission/offeringonly.TestCompositionInstallerActsOnlyForCompositions`.
- **S-19** (511-S9, fixed): With the registry down or a newer declaration unverifiable, the operator fell back to chart defaults. Test: `integrations/kubernetes/internal/delivery.TestRecordListingFailureKeepsLastLadder`.
- **S-20** (512-S7, fixed): The test render redacted a Secret only at the top level, so a Secret wrapped in a provider-kubernetes Object's manifest or a List's items left the.... Test: `pkg/block.TestRenderScrubsSecretsAndWriteOnly`.
- **S-21** (515-S8, fixed): The AI gateway's per-service quota keyed on a header a workload can forge, a gateway that could not enforce the quota still read as a ready model,.... Test: `tests/catalog.TestModelQuotaKeyedByIdentity`.
- **S-22** (515-S14, fixed): Removing a cluster member that hosts environments had no path and no InUse refusal. Test: `internal/app.TestMemberUses`.
- **S-23** (515-S5, fixed): A provider downgrade strands CRD storage versions in use. Test: `pkg/producer.TestProducerDowngradeRefusesStrandedStorageVersion`.
- **S-24** (511-S9, fixed): A gate's policy bundle referenced by tag. Test: `pkg/block.TestCheckDocumentJudgesAGateByItsType`.
- **S-25** (511-S9, fixed): A change window in free-text time. Test: `pkg/delivery.TestChangeWindowRequiresIANATimezone`.
- **S-26** (511-S9, fixed): rotate-secret wrote the new value into its operation record or a log, or a partial rotation could not resume. Test: `pkg/delivery.TestRotateSecretRecordHasNoValue`.
- **S-27** (515-S14, fixed): A newer child installation returned refusal codes an older parent does not know. Test: `pkg/fleet.TestUncataloguedChildCodeMarksPartial`.
- **S-28** (515-S8, fixed): A restore into a different namespace overwrote whatever was there. Test: `pkg/delivery.TestRestoreOverNonEmptyNamespaceNeedsPersonAndListsObjects`.

## Residual risk

Each item below is a bounded property of a closed finding, never an open
finding. The control that bounds it is named.

- **Break-glass writes.** Members of `delivery.identities.breakGlassGroups`
  are exempt from the composition installer's one writer rule (SEC-C-270).
  Bound: break-glass is a named group only a person is placed in, and every
  write stays in the API server audit log.
- **The vcluster writer is checked by name.** Any `vc-*` account of a
  `pacto-env-<environment>` namespace but `vc-workload-*` writes uncomposed
  Secrets and ConfigMaps there. Bound: only the writers, the kubelet and the
  ServiceAccount controller create a ServiceAccount or mint its token in
  that namespace (SEC-C-278).
- **An installer release's kubeconfig.** In a listed namespace a release that
  runs as the composition installer may name a kubeconfig Secret a person
  wrote. Bound: helm-controller then acts as that kubeconfig's identity on the
  person's own target cluster, never as the installer (SEC-C-265); its chart
  comes only from a `pacto-installer-` source the writers created
  (SEC-C-277).
- **Open insecure-registry entries.** A host listed alone in
  `PACTO_INSECURE_REGISTRIES` is dialed on its own ports, whatever its name
  resolves to (SEC-C-025). Bound: only a person sets that list.
- **Record ordering by claimed time.** A registry writer that claims a recent
  past `dev.pacto.at` can order its records first (SEC-C-040). Bound: a
  missing or unverifiable record reads as held, and a time in the reader's
  future or no RFC 3339 time reads as none.
- **Argo CD chart installs.** Argo CD pulls a Helm chart by version and
  verifies no signature (SEC-C-041). Bound: `pacto cluster install` warns
  and points to Flux, which pins the chart digest and verifies the keyless
  release signature.
- **Image SBOMs cover linux/amd64.** The signed SPDX attestation describes
  the index's linux/amd64 child (SEC-C-044). Bound: every image index is signed
  and its build provenance attested, and Pacto pins images by digest.
- **The crossplane CLI.** The checked bundle checksum pinned in the
  repository is all that is verified until crossplane signs its CLI
  (SEC-C-055). Bound: a version bump fails the test until its checksum is
  checked.
- **Keyless signatures stay classical.** Keyless Sigstore signing stays ECDSA
  until sigstore-go and cosign ship post-quantum certificates. Bound:
  `requirePostQuantum` refuses a classical or keyless signature on any listed
  kind (`PostQuantumSignatureRequired`), and `FluxSignatureUnsupported`
  refuses an ML-DSA deploy artifact a Flux OCIRepository would read.
- **Suites run in CI.** The heavy suites (coverage gate, integration,
  acceptance, the kind scenarios and the full docs check) run once in CI on
  the integration PR. Bound: the five required checks block the merge.

## Delegation

The maintainer delegated release C to the orchestrator until 2026-12-09.
The orchestrator ran the audit, its fix phases and PR #648 under that
delegation. The maintainer signed off on 2026-12-09.

## Sign-off

Signed off by: Eduardo Díaz Asencio Date: 2026-12-09 Commit: 1c8b47135
