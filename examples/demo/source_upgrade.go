package main

import (
	"fmt"
	"strings"
	"testing/fstest"
	"time"

	"github.com/trianalab/pacto/v4/pkg/fleet"
)

// The queue-worker golden path ships a second revision in the browser demo,
// with no new bundle: 1.1.0 raises its readiness bar, and receipt-mailer,
// created from 1.0.0, reads behind its golden path with the command that
// plans the upgrade, while the path counts its services per revision.

// demoWorkerPathNext is queue-worker 1.1.0: 1.0.0 with a higher readiness
// minimum score.
func demoWorkerPathNext() fleet.RawRevision {
	pacto := fmt.Sprintf(demoWorkerPathPacto, demoNow().AddDate(1, 0, 0).Format(time.DateOnly))
	pacto = strings.Replace(strings.Replace(pacto, "version: 1.0.0", "version: 1.1.0", 1), "minScore: 70", "minScore: 80", 1)
	b, doc, h := offeringBundle(fstest.MapFS{"pacto.yaml": {Data: []byte(pacto)}})
	return fleet.RawRevision{Bundle: b, Document: doc, RequestedRef: requestedRef(demoRegistry, "queue-worker", "1.1.0"),
		ResolvedRef: demoRegistry + "queue-worker@" + h, Digest: h}
}

// demoBehindServicePacto is receipt-mailer, created from queue-worker
// 1.0.0 (its digest fills the origin).
const demoBehindServicePacto = `pactoVersion: '2.4'
service:
  name: receipt-mailer
  version: 0.3.0
  owner:
    team: checkout
  summary: Emails a receipt for every settled order
  origin:
    ref: %squeue-worker:1.0.0
    digest: %s
workload: job
state:
  type: stateless
  persistence:
    scope: local
    durability: ephemeral
  dataCriticality: low
`

// demoBehindService is receipt-mailer 0.3.0, a service still on the
// queue-worker revision path came from.
func demoBehindService(path fleet.RawRevision) fleet.RawRevision {
	b, doc, h := offeringBundle(fstest.MapFS{"pacto.yaml": {Data: fmt.Appendf(nil, demoBehindServicePacto, demoRegistry, path.Digest)}})
	return fleet.RawRevision{Bundle: b, Document: doc, RequestedRef: requestedRef(demoRegistry, "receipt-mailer", "0.3.0"),
		ResolvedRef: demoRegistry + "receipt-mailer@" + h, Digest: h}
}
