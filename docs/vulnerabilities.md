# Know who a vulnerability affects

When a new CVE lands, ask Pacto one question: which revisions carry the
vulnerable package, where each one runs, who owns it and which services
depend on it. The answer comes from evidence your CI attached to each image.
Pacto never scans an image itself and ships no vulnerability database.

## How evidence gets attached

[`pacto ci --publish`](ci.md) builds each image a contract declares, then runs
the tools already on the runner's `PATH`. It makes an SBOM from the pushed
digest with `syft`, else `trivy`, when the contract declares none, and scans
that SBOM with `grype`, else `trivy`, else `osv-scanner`. It attaches the SBOM,
the scan and every VEX document in the contract directory's `vex/` folder to
the image digest as signed OCI referrers. With no tool on `PATH`, the publish
still succeeds, attaches nothing and names each image in its notes: those
images read unknown.

Each image artifact of the contract decides with two keys
([publish reference](contract-reference/publish.md#vulnerability-evidence)):

- `sbom`: the SBOM file your build writes, attached instead of a generated one.
- `scan`: the scan result your build writes (`.json` or `.sarif`), or `none`
  to turn off generation and scanning for that artifact.

Pacto reads OSV, Trivy JSON, Grype JSON, SARIF, OpenVEX and CycloneDX VEX
into one model, whatever tool attached them. A VEX statement applies to the
image it is attached to; one whose products name another image digest is
ignored.

New vulnerabilities appear after a release, so run
[`pacto ci scan`](cli-reference.md#pacto-ci-scan) on a daily schedule. It
scans the newest and running versions again from their signed SBOMs and
attaches the checkout's VEX documents an image lacks. The
[GitHub Action](github-actions.md#scheduled-scans) runs it on a `schedule`.

## Ask the question

The same question has one name on every surface and returns the same JSON:

| CLI | MCP | Dashboard API |
| --- | --- | --- |
| `pacto fleet affected CVE-2026-0001` | `pacto_fleet_affected` with `query: CVE-2026-0001` | `GET /api/fleet/affected?query=CVE-2026-0001` |

A query is a vulnerability id, such as a CVE or GHSA id, matched against signed
scans, or a package range, matched against signed SBOMs:

```bash
pacto fleet affected CVE-2026-0001 --running
pacto fleet affected 'openssl@<3.0.14'
pacto fleet affected 'pkg:golang/golang.org/x/net@<0.23.0' --status affected,unknown
```

A range is a semver constraint, or `=<version>` for a version semver cannot
read. Each item names the revision, the matching packages, the severity, the
fixed version, the VEX statement or exception that covers it, the targets
that run it, its owner and the consumers that depend on it. Affected items
come first, running revisions first, then by severity. A scan older than
`--max-scan-age`, else the installation's `vulnerabilities.scanMaxAge`, reads
`scanTooOld`, and the answer names that age in `maxScanAge`. Every answer carries
`asOf` and `completeness`, and pages 50 items at a time with a cursor.

## Statuses and reasons

| Status | Meaning |
| --- | --- |
| `affected` | Trusted evidence shows the vulnerability or the package |
| `underInvestigation` | A trusted VEX statement says so; it still counts as affected |
| `notAffected` | A trusted VEX statement says `not_affected` or `fixed` |
| `notFound` | A trusted, fresh scan or SBOM has no match. The CLI prints "no match in the scan of" its time |
| `unknown` | Pacto cannot tell, and `reason` says why |

| Reason | When |
| --- | --- |
| `noSbom` | No trusted SBOM is attached |
| `notScanned` | A vulnerability query against an SBOM with no scan |
| `scanTooOld` | The newest trusted scan is older than `maxScanAge` (default `168h`), or carries no time |
| `evidenceUnsigned` | Evidence is attached and none is signed by a publisher the installation trusts |
| `evidenceUnreadable` | Evidence could not be read, or a scan or the revision's evidence is over a bound |
| `sbomTooLarge` | The SBOM is over a bound, such as 20 000 packages or 4 MiB |
| `versionUnreadable` | A package query whose version semver cannot read and that is no exact match |
| `indexIncomplete` | The registry index had not read the repository |

Unknown is never safe. No surface says a query affects nothing while the
answer holds an unknown item. Only evidence signed by a publisher the
installation trusts counts: an unsigned clean scan or VEX statement can
neither clear nor mark a revision, and the summary counts it as `untrusted`.

SARIF from a tool that writes no package lines yields findings with no
package, so a package query never matches them.

## The service security state

A service's entity carries `security` for each running revision, the worst
first, and for its newest revision. Each lists its packages, open
vulnerabilities by severity, VEX statements, accepted exceptions and the last
scan with its scanner. Its status is `scanned`, or `unknown` with the reason.
Read it with
`pacto fleet entity service <key>`, `pacto_fleet_entity` or the
[service page](dashboard-service-page.md#vulnerability-state).

## The Stage gate

The installation sets the gate's limits in the operator chart's values:

```yaml
vulnerabilities:
  severityThreshold: critical   # critical, high, medium or low
  scanMaxAge: 168h              # a Go duration
```

A Stage opts into the `pacto.vulnerabilities` gate, and may tighten either
limit. A looser value is ignored and named in the verdict:

```yaml
spec:
  gates:
    vulnerabilities:
      minSeverity: high
      maxScanAge: 72h
```

On a promote, a revision whose contract declares no `image` artifact passes. A finding at or above
`minSeverity` in trusted evidence, with no trusted VEX statement and no
unexpired exception covering it, rejects the promote. A finding of unknown
severity meets every threshold. Otherwise, an image with no SBOM, no trusted
scan, a stale scan or only unsigned evidence holds the promote for a person,
who can [accept the unknown](integrations/kubernetes/delivery.md#what-unknown-means).
A rejection beats a hold, and nobody approves a rejection.

A Stage is a building block. Change its gate through the same plan and
publish as any other block, and the promoter applies the newest signed Stage
from `<registry>/pacto-stages`:

```bash
pacto block plan stage/payments-production --registry ghcr.io/acme \
  --set spec.gates.vulnerabilities.minSeverity=critical
```

Only a person publishes it; an agent writes a draft. The same limits on a
ladder step are a gate block of type `vulnerability`.

## Exceptions

The service's owner accepts one vulnerability until a date, at most 30 days
ahead; an exception signed with a later date covers nothing:

```bash
pacto block plan service/oci://ghcr.io/acme/reports \
  --accept-vulnerability CVE-2026-0001 --until YYYY-MM-DD --reason 'not reachable'
```

On MCP, `pacto_block_plan` takes `accept_vulnerability: {id, until, reason}`.

The newest record per service, version and vulnerability wins. To extend or
shorten an exception, plan it again with a new `--until`. To end it, withdraw
it:

```bash
pacto block plan service/oci://ghcr.io/acme/reports \
  --withdraw-vulnerability CVE-2026-0001 --reason 'fixed in 1.6.1'
```

On MCP, send `accept_vulnerability: {id, reason, withdraw: true}`. A withdrawal
with no exception in force is refused with `ExceptionNotFound`.
Only a person who owns the service signs the exception; an agent writes a
draft a person accepts. The exception is attached to the newest published
version and covers that version only: a later version needs its own. An
expired exception covers nothing. The promoter and every client read the same
exceptions, and only from a person the installation's
`delivery.identities` signers name. Under the chart's `declare` owner policy
the promoter and every client also count a member of the owner's team, or of
the team the bundle's record attests when the contract declares no owner.

## Refusal codes

The gate and `pacto ci` cite four codes from the
[refusal reference](refusal-reference.md#delivery):

- `VulnerabilityBlocksPromotion`: a vulnerability at or above the threshold
  that nothing covers.
- `VulnerabilityUnknown`: no SBOM, no scan or unread evidence.
- `ScanTooOld`: a scan older than `maxScanAge`, or a declared scan file older
  than the build.
- `EvidenceUnsigned`: only evidence no trusted publisher signed.
