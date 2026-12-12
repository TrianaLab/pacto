// Package predicate names the in-toto predicates both the block kernel and
// pkg/delivery write, spelled once so the kernel needs no delivery import.
package predicate

const (
	// Acceptance is a person's signed acceptance of proposed dependency
	// fields, or of an announced break.
	Acceptance = "delivery.pacto.trianalab.io/acceptance/v1"
	// ClusterJoin is a person's signed decision on a cluster member.
	ClusterJoin = "delivery.pacto.trianalab.io/cluster-join/v1"
	// OutsidePlan is a cluster's signed record of a write made outside a
	// plan, as its change recorder saw it.
	OutsidePlan = "delivery.pacto.trianalab.io/outside-plan/v1"
	// ProvisionIntent is a signed request to provision an offering.
	ProvisionIntent = "delivery.pacto.trianalab.io/provision-intent/v1"
	// Settings is the signed declaration of the installation's own kinds.
	Settings = "delivery.pacto.trianalab.io/settings/v1"
)
