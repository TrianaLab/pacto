package main

import (
	"fmt"
	"testing/fstest"
	"time"

	"github.com/trianalab/pacto/v4/pkg/fleet"
)

// The starter catalog in the browser demo, with no new bundle: the
// postgresql offering's two providers each show who signed them (a GitHub
// workflow for postgresql, the organization's key for postgresql-ha), a
// second golden path starts its services with required readiness checks
// beside http-service, which has none, and the adapter says gift-cards'
// production database expires in five days, inside the expiry warning
// window, so PROVISIONING_EXPIRING stays a warning against the demo clock.

// demoOrgKeyHint is the organization key that signed postgresql-ha: the 64
// hex digits of its public key's SHA-256 fingerprint, as signing.Hint
// prints it.
const demoOrgKeyHint = "7c2e9a41d0b35f86e1a4c7d92b0f5e3a8c61d4f0b297e5a13c8d06f4e9b2a751"

// demoKeySigned is the provider whose newest revision the organization key
// signed. No publisher rule, pin or policy names that key yet, so it reads
// unverified, as a copied catalog does until a person accepts its signer.
// It is also the demo's imported building block: a person imported it from
// the acme-platform catalog, which the import's own trust list (blocks.publishers)
// accepted, and the suite ran here.
const demoKeySigned = "postgresql-ha"

// demoImportCatalog is the catalog demoKeySigned was imported from.
const demoImportCatalog = "acme-platform"

// demoExpiresIn is how far from the demo clock gift-cards' database
// expires.
const demoExpiresIn = 5 * 24 * time.Hour

// withKeyProvenance sets the organization key's signature on the newest
// revision of demoKeySigned, as the registry source's ProvenanceFunc would
// for a bundle signed with a key nothing accepts.
func withKeyProvenance(revs []fleet.RawRevision, source string) {
	i := -1
	for j, r := range revs {
		if r.Bundle.Contract.Service.Name == demoKeySigned && (i < 0 || newer(r, revs[i])) {
			i = j
		}
	}
	if i < 0 {
		return
	}
	revs[i].Provenance = &fleet.BundleProvenance{
		Signature: fleet.BundleSignature{Status: fleet.SignatureUnverified, Source: "none", Signer: demoOrgKeyHint, Bundles: 1,
			Reason: "Claims a signature by the organization key " + demoOrgKeyHint[:12] + ", not verified: no publisher rule, pin or policy of this installation names it yet."},
		Source: source, CheckedAt: demoNow(),
		Import: &fleet.BlockImport{Catalog: demoImportCatalog, Source: "registry.acme-platform.example/blocks/postgresql-ha@" + revs[i].Digest,
			PublisherVerdict: "passed", LocalVerdict: "passed", AsOf: demoNow().AddDate(0, 0, -6)},
	}
}

// demoWorkerPathPacto is the queue-worker golden path: a background worker
// whose services start with the readiness checks it requires. Its readiness
// expires a year after the demo clock, so it never reads expired.
const demoWorkerPathPacto = `pactoVersion: '2.4'
service:
  name: queue-worker
  version: 1.0.0
  owner:
    team: platform
  summary: A background worker that reads one queue, with the readiness checks production asks for
  template: {}
workload: job
state:
  type: stateless
  persistence:
    scope: local
    durability: ephemeral
  dataCriticality: low
readiness:
  minScore: 70
  expires: '%s'
  claims:
  - id: runbook
    type: url
    category: incident-response
    status: done
    evidence: https://runbooks.acme.com/queue-worker
    weight: 40
    description: A runbook for a stuck or failing queue
  - id: dashboard
    type: url
    category: observability
    status: done
    evidence: https://grafana.acme.com/d/queue-worker
    weight: 30
    description: A dashboard of queue depth and processing errors
  - id: load-test
    type: report
    category: testing
    status: done
    evidence: https://reports.acme.com/queue-worker/load
    weight: 30
    description: A load test at twice the expected queue rate
`

// demoWorkerPath is the queue-worker golden path, built in memory and never
// published.
func demoWorkerPath() fleet.RawRevision {
	b, doc, h := offeringBundle(fstest.MapFS{"pacto.yaml": {Data: fmt.Appendf(nil, demoWorkerPathPacto, demoNow().AddDate(1, 0, 0).Format(time.DateOnly))}})
	return fleet.RawRevision{Bundle: b, Document: doc, RequestedRef: requestedRef(demoRegistry, "queue-worker", "1.0.0"),
		ResolvedRef: demoRegistry + "queue-worker@" + h, Digest: h}
}

// withExpiry is r with the provider's expiry demoExpiresIn after the demo
// clock.
func withExpiry(r fleet.RawProvisioning) fleet.RawProvisioning {
	at := demoNow().Add(demoExpiresIn)
	r.ExpiresAt = &at
	return r
}
