package main

import (
	"time"

	"github.com/trianalab/pacto/v5/examples/story"
	"github.com/trianalab/pacto/v5/pkg/contract"
	"github.com/trianalab/pacto/v5/pkg/envoffering"
	"github.com/trianalab/pacto/v5/pkg/evidence"
	"github.com/trianalab/pacto/v5/pkg/fleet"
)

// demoCollector is the cluster collector that reports the demo's evidence.
const demoCollector = "k8s-observer"

// fault is one way a demo report departs from the contract it is about.
type fault func(set *evidence.EvidenceSet)

// judged is t running c, with the verdict the compliance engine reaches on
// what the cluster collector reported at at (report): the demo emits the
// evidence and fleet.Judged derives compliance, findings and coverage.
func judged(t fleet.RawTarget, c *contract.Contract, at time.Time, faults ...fault) fleet.RawTarget {
	return fleet.Judged(t, *c, report(c, at, faults...))
}

// report is what the cluster collector observed of c at at: each assertion c
// declares answered as declared, then faults applied in order.
func report(c *contract.Contract, at time.Time, faults ...fault) evidence.EvidenceSet {
	prov := evidence.Provenance{Collector: demoCollector, DetectedAt: at}
	set := evidence.EvidenceSet{Source: "k8s", ObservedAt: at}
	add := func(o evidence.Observation) { set.Observations = append(set.Observations, o) }
	for _, i := range c.Interfaces {
		add(evidence.NewInterfaceObserved(evidence.SubjectRef{Kind: "interface", Name: i.Name}, i.Type, true, prov))
	}
	for _, cp := range c.Capabilities {
		if cp.Type != contract.CapabilityExtension && cp.AssertionKey() != envoffering.Capability {
			add(evidence.NewCapabilityObserved(evidence.SubjectRef{Kind: "capability", Name: cp.AssertionKey()}, true, prov))
		}
	}
	for _, d := range c.Dependencies {
		add(evidence.NewDependencyReachable(evidence.SubjectRef{Kind: "dependency", Name: d.Name}, true, prov))
	}
	for _, cfg := range c.Configurations {
		add(evidence.NewConfigurationPresent(evidence.SubjectRef{Kind: "configuration", Name: cfg.Name}, true, true, prov))
	}
	if c.Workload != "" {
		add(evidence.NewWorkloadObserved(evidence.SubjectRef{Kind: "service", Name: c.Service.Name}, c.Workload, prov))
	}
	if c.State != nil && c.State.Persistence.Durability == contract.DurabilityPersistent {
		add(evidence.NewPersistenceObserved(evidence.SubjectRef{Kind: "service", Name: c.Service.Name}, true, prov))
	}
	for _, f := range faults {
		f(&set)
	}
	return set
}

// unread is a collector that could read only the first keep observations:
// the rest come back insufficient.
func unread(keep int) fault {
	return func(set *evidence.EvidenceSet) {
		for i := keep; i < len(set.Observations); i++ {
			o := set.Observations[i]
			set.Observations[i], _ = evidence.NewUnobserved(o.Kind, o.Subject, evidence.Insufficient, o.Provenance)
		}
	}
}

// observed replaces the observation of kind about name with o(prov).
func observed(kind evidence.ObservationKind, name string, o func(evidence.SubjectRef, evidence.Provenance) evidence.Observation) fault {
	return func(set *evidence.EvidenceSet) {
		for i, x := range set.Observations {
			if x.Kind == kind && x.Subject.Name == name {
				set.Observations[i] = o(x.Subject, x.Provenance)
			}
		}
	}
}

// absent is the interface name not being served.
func absent(name string) fault {
	return observed(evidence.InterfaceObserved, name, func(s evidence.SubjectRef, p evidence.Provenance) evidence.Observation {
		return evidence.NewInterfaceObserved(s, "", false, p)
	})
}

// answers is the interface name answering as protocol p.
func answers(name string, p evidence.Protocol) fault {
	return observed(evidence.InterfaceObserved, name, func(s evidence.SubjectRef, pv evidence.Provenance) evidence.Observation {
		return evidence.NewInterfaceObservation(s, evidence.InterfaceObservation{Present: true, Protocol: p}, pv)
	})
}

// unreachable is the dependency name not answering.
func unreachable(name string) fault {
	return observed(evidence.DependencyReachable, name, func(s evidence.SubjectRef, p evidence.Provenance) evidence.Observation {
		return evidence.NewDependencyReachable(s, false, p)
	})
}

// failing is the capability name answering that it is not healthy.
func failing(name string) fault {
	return observed(evidence.CapabilityObserved, name, func(s evidence.SubjectRef, p evidence.Provenance) evidence.Observation {
		return evidence.NewCapabilityFailing(s, p)
	})
}

// calls is the service seen calling peer, a Pacto service no declared
// dependency names.
func calls(peer string) fault {
	return func(set *evidence.EvidenceSet) {
		set.Observations = append(set.Observations, evidence.NewDependencyObservation(evidence.SubjectRef{Kind: "dependency", Name: peer},
			evidence.DependencyObservation{Reachable: true, Undeclared: true}, evidence.Provenance{Collector: demoCollector, DetectedAt: set.ObservedAt}))
	}
}

// seenBy is every observation collected by collector.
func seenBy(collector string) fault {
	return func(set *evidence.EvidenceSet) {
		for i := range set.Observations {
			set.Observations[i].Provenance.Collector = collector
		}
	}
}

// bundleContract is src's contract of name at version.
func bundleContract(src *EmbedSource, name, version string) *contract.Contract {
	if e := src.byName[name][version]; e != nil {
		return e.bundle.Contract
	}
	panic("demo: no bundle " + name + " " + version)
}

// unobserved is the collector failing to read the observation of kind about
// name: it comes back insufficient.
func unobserved(kind evidence.ObservationKind, name string) fault {
	return observed(kind, name, func(s evidence.SubjectRef, p evidence.Provenance) evidence.Observation {
		o, _ := evidence.NewUnobserved(kind, s, evidence.Insufficient, p)
		return o
	})
}

// storyContract is the payments story's contract of name at version.
func storyContract(name, version string) *contract.Contract {
	b, err := story.Bundle(name, version)
	if err != nil {
		panic("demo: " + err.Error())
	}
	return b.Contract
}
