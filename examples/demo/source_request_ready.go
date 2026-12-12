package main

import (
	"encoding/json"
	"time"

	"github.com/trianalab/pacto/v5/pkg/block"
	"github.com/trianalab/pacto/v5/pkg/delivery"
	"github.com/trianalab/pacto/v5/pkg/evidence"
	"github.com/trianalab/pacto/v5/pkg/fleet"
)

// demoReadyAfter is how long the platform's adapter takes, in the tab, to
// create what a person's request asked for (#600 M16 phase 12b: the
// "Request infrastructure" demo watches its request go Creating, then Ready).
const demoReadyAfter = 4 * time.Second

// requestReady is the adapter's report on what request c added to the
// published revision rev: each dependency and configuration it added,
// created and Ready in each environment the revision declares (one report
// with no environment when it declares none), named as delivery names a
// resource, with the Secret its keys are in.
func requestReady(rev fleet.RawRevision, c block.Change) []fleet.RawProvisioning {
	raw, _ := json.Marshal(c.Edit.Set) // decoded JSON values always encode
	var a requestArgs
	if json.Unmarshal(raw, &a) != nil || rev.Bundle == nil || rev.Bundle.Contract == nil {
		return nil
	}
	ct := rev.Bundle.Contract
	envs := []string{""}
	if len(ct.Environments) > 0 {
		envs = envs[:0]
		for _, e := range ct.Environments {
			envs = append(envs, e.Name)
		}
	}
	type use struct{ kind, name string }
	var uses []use
	for _, d := range a.AddDependencies {
		uses = append(uses, use{"dependency", d.Name})
	}
	for _, cf := range a.AddConfigurationRefs {
		uses = append(uses, use{"configuration", cf.Name})
	}
	var out []fleet.RawProvisioning
	for _, u := range uses {
		for _, env := range envs {
			name := delivery.ResourceName("", ct.Service.Name, u.name, env)
			out = append(out, fleet.RawProvisioning{Service: ct.Service.Name, Digest: rev.Digest, Kind: u.kind, Name: u.name,
				Environment: env, Provider: u.name, ExternalRef: name, ConnectionSecret: name + "-conn",
				Phase: string(evidence.PhaseReady), Outcome: string(evidence.Observed), Producer: demoAdapter, ProducerKeyID: demoAdapter + "-4b2a9c1e",
				ObservedAt: time.Now(), Verified: true})
		}
	}
	return out
}
