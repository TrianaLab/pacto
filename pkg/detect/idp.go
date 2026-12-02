package detect

import (
	"github.com/trianalab/pacto/v4/pkg/fleet"
	"github.com/trianalab/pacto/v4/pkg/refusal"
)

// EvidencePiece is the profile platform Evidence Server row: state (on, off or
// unknown) and why, the objects it read (the trust Secret goes there, never
// in why) and the detection's completeness and reason.
func EvidencePiece(state, why string, objects []Object, completeness, reason string) Entry {
	return Entry{Kind: "evidence", Value: state, Evidence: why, Source: "operator evidence gate",
		Completeness: completeness, Reason: reason, Objects: objects}
}

// RecorderStates are the values of the operator's --idp-recorder flag: what
// the chart decided about the delivery recorder under profile platform.
var RecorderStates = []string{"on", "off", "no-signer", "no-streams", "signer-incomplete", "delivery-off"}

// recorderWhy says why the recorder is in each of RecorderStates.
var recorderWhy = map[string]string{
	"on":                "signs every concluded operation",
	"off":               "delivery.recorder.enabled is false (an upgrade with --reuse-values carries the false an earlier chart defaulted to); set it to null to let profile platform decide",
	"no-signer":         "no signing method is set; set one of delivery.recorder.signing",
	"no-streams":        "no streams repository; set registry",
	"signer-incomplete": "the signing method fails a recorder check; see helm template with delivery.recorder.enabled=true",
	"delivery-off":      "profile hardened renders no Pacto delivery",
}

// RecorderPiece is the profile platform recorder row of state, one of
// RecorderStates: on, or off and why. Any other state is unknown.
func RecorderPiece(state string) Entry {
	why, ok := recorderWhy[state]
	if !ok {
		return UnknownEntry("recorder", "unknown recorder state "+state)
	}
	value := "off"
	if state == "on" {
		value = "on"
	}
	return Entry{Kind: "recorder", Value: value, Evidence: why, Source: "chart values", Completeness: Complete}
}

// ProvisionerPiece is the profile platform provider adapter row: state (on, off or
// unknown) and why, the details (the Evidence Server's reason when it is off
// for that reason) and the detection's completeness and reason.
func ProvisionerPiece(state, why string, details []string, completeness, reason string) Entry {
	return Entry{Kind: fleet.ProviderProvisioner, Value: state, Evidence: why, Details: details,
		Source: "operator provisioner gate", Completeness: completeness, Reason: reason}
}

// NamespaceGuardStates are the values of the operator's --idp-namespace-guard
// flag: what the chart decided about the namespace guard under profile platform.
var NamespaceGuardStates = []string{"on", "off", "adapter-disabled", "crossplane-namespace-unset", "hardened"}

// namespaceGuardWhy says why the chart left the guard off in each state but on.
var namespaceGuardWhy = map[string]string{
	"off":                        "platform.namespaceGuard.enabled is false",
	"adapter-disabled":           "the Crossplane adapter is off (crossplane.adapter.enabled is false or the delivery recorder is off), so nothing tells Crossplane objects apart; turn both on",
	"crossplane-namespace-unset": "no Crossplane namespace: set platform.crossplane.install or platform.namespaceGuard.crossplaneNamespace",
	"hardened":                   "profile hardened renders no namespace guard",
}

// NamespaceGuardPiece is the profile platform namespace guard row. State on is
// what the operator read from the cluster (why adds to the evidence), off with
// a why is a cluster read that found the guard does not refuse, unknown is a
// failed read (why is the reason) and the other NamespaceGuardStates come from
// the chart values. Any other state is unknown.
func NamespaceGuardPiece(state, why string) Entry {
	const kind = "namespace-guard"
	switch {
	case state == "on":
		evidence := "refuses hand-written claims and namespaced XRs (kinds the Crossplane adapter may create) with " + string(refusal.NamespaceNotOwned)
		if why != "" {
			evidence += "; " + why
		}
		return Entry{Kind: kind, Value: "on", Evidence: evidence, Source: "cluster", Completeness: Complete}
	case state == "off" && why != "":
		return Entry{Kind: kind, Value: "off", Evidence: why, Source: "cluster", Completeness: Complete}
	case state == "unknown":
		return UnknownEntry(kind, why)
	}
	why, ok := namespaceGuardWhy[state]
	if !ok {
		return UnknownEntry(kind, "unknown namespace guard state "+state)
	}
	return Entry{Kind: kind, Value: "off", Evidence: why, Source: "chart values", Completeness: Complete}
}
