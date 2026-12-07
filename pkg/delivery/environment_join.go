package delivery

import (
	"net/url"
	"strings"
	"time"

	"github.com/trianalab/pacto/v4/pkg/contract"
	"github.com/trianalab/pacto/v4/pkg/evidence"
	"github.com/trianalab/pacto/v4/pkg/fleet"
)

// ProducedClusterWhy says why reports do not bind cluster uid and its key
// keyID to environment, "" when they do: the newest verified provisioning
// report of environment is Ready and names that cluster and that member
// key. Anyone can publish a snapshot under any uid; only the adapter's
// signed report binds the key, so a missing, unverified, not-Ready or other
// report never binds.
func ProducedClusterWhy(reports []fleet.RawProvisioning, environment, uid, keyID string) string {
	newest := NewestEnvironmentReport(reports, environment)
	switch {
	case newest == nil:
		return "no verified provisioning report of environment " + environment
	case newest.Phase != string(evidence.PhaseReady):
		return "the newest report of environment " + environment + " is " + newest.Phase + ", not Ready"
	case newest.Cluster == nil:
		return "the newest report of environment " + environment + " names no cluster"
	case newest.Cluster.UID != uid:
		return "the newest report of environment " + environment + " names cluster " + newest.Cluster.UID
	case strings.TrimPrefix(newest.Cluster.MemberKeyID, "sha256:") != strings.TrimPrefix(keyID, "sha256:"):
		return "the newest report of environment " + environment + " names another member key than " + short("sha256:"+keyID)
	}
	return ""
}

// NewestEnvironmentReport is the newest verified provisioning report of
// environment among reports, nil for none.
func NewestEnvironmentReport(reports []fleet.RawProvisioning, environment string) *fleet.RawProvisioning {
	var newest *fleet.RawProvisioning
	for i, r := range reports {
		if r.Verified && r.Name == fleet.EnvironmentUse && r.Environment == environment && (newest == nil || reportAt(r).After(reportAt(*newest))) {
			newest = &reports[i]
		}
	}
	return newest
}

// reportAt is when r was accepted, else observed.
func reportAt(r fleet.RawProvisioning) time.Time {
	if r.AcceptedAt != nil {
		return *r.AcceptedAt
	}
	return r.ObservedAt
}

// EnvironmentReadiness judges whether the environment member s was
// produced for is ready for deliveries at now: the recorder joined it (its
// join counts only while the newest report says Ready and names its key),
// its snapshot is fresh, it takes requests and, when offering declares a readiness, that
// readiness passes (ReadinessVerdict). Anything not known is Unknown, which
// never passes.
func EnvironmentReadiness(s ClusterJoinState, offering *contract.Contract, offeringErr string, now time.Time) Verdict {
	unknown := func(why string) Verdict {
		return Verdict{Gate: GateReadiness, Phase: "pre", Result: Unknown, Message: why,
			Citation: map[string]string{"code": CodeReadinessUnknown, "status": CodeGateUnverified}}
	}
	switch {
	case s.Provision == nil || s.State != JoinApproved:
		return unknown("the cluster has not joined as the member of an environment")
	case s.Status != fleet.SourceAvailable:
		return unknown("the snapshot of environment " + s.Provision.Environment + " is not fresh")
	case s.Requests == nil:
		return unknown("the member of environment " + s.Provision.Environment + " does not take requests yet")
	case offering == nil:
		return unknown("the offering of environment " + s.Provision.Environment + " could not be read: " + offeringErr)
	case offering.Readiness == nil:
		return Verdict{Gate: GateReadiness, Phase: "pre", Result: Pass, Message: "environment " + s.Provision.Environment + " is ready"}
	}
	return ReadinessVerdict(offering, now)
}

// AutomaticJoinTrust is the trust an automatic join of hub is verified with:
// the hub recorder's key, as the installation's pin signer names it
// (PublisherConfig.PinSigner), scoped to hub's environment streams only.
// why says why there is none: no pin signer, or one that does not parse.
func AutomaticJoinTrust(pinSigner []byte, hub string) (*TrustConfig, string) {
	if len(pinSigner) == 0 {
		return nil, "the installation names no recorder key (delivery.recorder.signing.publicKey or keyless recorder signing)"
	}
	t, err := ParseTrust(pinSigner)
	if err != nil {
		return nil, "the installation's recorder key does not parse: " + err.Error()
	}
	for i := range t.Keys {
		t.Keys[i].Name, t.Keys[i].Role, t.Keys[i].Streams = "hub-recorder", "", []string{"environments/" + url.PathEscape(hub) + "/*"}
	}
	return &t, ""
}
