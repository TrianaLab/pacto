package main

import (
	"time"

	"github.com/trianalab/pacto/v4/pkg/fleet"
)

// This file holds what the demo's one pacto-installation source reads: the
// retail child installation, which runs its own Pacto and answers its fleet
// read only, with one child of its own (the retail kiosk installation). It
// has no build tag, so the TestDemoFederation test reads it on the host;
// buildDemoFleet feeds it to the browser demo. Nothing here is a published
// bundle.

// demoFederationSources are the retail child, read ten minutes ago, and the
// labs child, which did not answer.
func demoFederationSources() []fleet.Source {
	at := demoNow().Add(-10 * time.Minute)
	svc := func(domain, name, status string) fleet.FederatedService {
		return fleet.FederatedService{Domain: domain, Name: name, Status: status}
	}
	kiosk := fleet.FederationAnswer{Installation: "retail-kiosk", Version: "4.5.0", AsOf: at.Add(-5 * time.Minute),
		Completeness: fleet.CompletenessComplete, Total: 1, Services: []fleet.FederatedService{svc("kiosk", "kiosk-app", "Compliant")}}
	retail := &fleet.FederationAnswer{Installation: "retail", Version: "4.5.0", AsOf: at, Completeness: fleet.CompletenessComplete, Total: 3,
		Services: []fleet.FederatedService{
			svc("retail", "basket-service", "Compliant"),
			svc("retail", "pricing-service", "NonCompliant"),
			svc("stores", "store-locator", "Compliant"),
		},
		Children: []fleet.FederationAnswer{kiosk}}
	// the labs child did not answer its last read: unavailable since, its
	// last answer fourteen minutes old, so its part of the fleet is unknown
	last, now := demoNow().Add(-14*time.Minute), demoNow()
	labs := &fleet.Collection{State: &fleet.SourceState{Status: fleet.SourceUnavailable, ObservedAt: &now, LastSuccessfulSync: &last,
		Error: &fleet.SourceError{Code: fleet.InstallationUnread, Message: "installation labs did not answer: dial tcp: i/o timeout"}}}
	return []fleet.Source{fleet.NewMemorySource(fleet.SourceKindInstallation+":retail", fleet.SourceKindInstallation, &fleet.Collection{Installation: retail}),
		fleet.NewMemorySource(fleet.SourceKindInstallation+":labs", fleet.SourceKindInstallation, labs)}
}
