package main

import (
	"fmt"
	"regexp"
	"slices"
	"strings"

	"github.com/Masterminds/semver/v3"

	"github.com/trianalab/pacto/v5/examples/story"
	"github.com/trianalab/pacto/v5/pkg/block"
	"github.com/trianalab/pacto/v5/pkg/contract"
	"github.com/trianalab/pacto/v5/pkg/delivery"
	"github.com/trianalab/pacto/v5/pkg/fleet"
	"github.com/trianalab/pacto/v5/pkg/refusal"
)

// A new offering from the starter catalog (Build > Offer something >
// + New offering > Starters): the tab plans the starter's offering under the
// name, version and owner the reader gave and, once a person publishes it,
// folds its first revision into the fleet the tab reads, so Offerings lists
// it at once. The tab copies no catalog into a registry: the revision stands
// for the copy a live host publishes.

// demoStarterSchema is the closed parameter space a starter offering's
// copy offers in the tab: one size, as the found resources offer.
const demoStarterSchema = `{"type":"object","additionalProperties":false,"properties":{"size":{"type":"string","enum":["small","medium","large"],"default":"small"}}}`

// startsFromStarter says c starts an offering from the starter catalog.
func startsFromStarter(c block.Change) bool {
	return c.Kind == block.KindOffering && c.Start != nil && c.Start.Catalog != nil
}

// planStarter is the offering c copies from the starter catalog, or the
// first check it fails, in the order the found path checks.
func planStarter(c block.Change) (block.Plan, error) {
	v, verr := semver.StrictNewVersion(c.Version)
	switch {
	case c.Version == "":
		return block.Plan{}, refusal.New(refusal.VersionRequired, "version", "set the version the offering is published at")
	case verr != nil || v.Prerelease() != "":
		return block.Plan{}, refusal.New(refusal.VersionConflict, "version", "The version "+c.Version+" is no release version: set MAJOR.MINOR.PATCH")
	case c.Owner == "":
		return block.Plan{}, block.OwnerRequiredFirst(c.Name, "offered")
	}
	text := fmt.Sprintf("pactoVersion: %q\nservice:\n  name: %s\n  version: %s\n  offering: %s\n  summary: %s, copied from the starter catalog Pacto ships\n  domain: platform\n  owner:\n    team: %s\nconfigurations:\n- name: provisioning\n  schema: %s\n  required: true\n",
		contract.Current(), c.Name, c.Version, c.Name, c.Name, c.Owner, demoOfferingSchema)
	files := map[string][]byte{contractFile: []byte(text), demoOfferingSchema: []byte(demoStarterSchema)}
	return block.Plan{Name: c.Name, Declarations: []byte(text), Files: files, IntentDigest: filesDigest(files)}, nil
}

// starterRevision is the first revision of the starter offering p plans,
// published by who: signed by the person, whom the signed policy's
// publisher rule for team platform covers (platformTrust), so a team can
// request it at once.
func starterRevision(p block.Plan, who string) (fleet.RawRevision, error) {
	rev, err := requestRevision(p, who)
	if err == nil {
		rev.Provenance.Signature = judgedSignature(platformTrust, p.Name, delivery.PublisherIdentity{Issuer: demoSignIssuer, Subject: who})
	}
	return rev, err
}

// platformTrust is the signed delivery policy's publisher rule for team
// platform: any member of it, signing in to the demo, publishes a starter
// offering.
var platformTrust = func() demoTrust {
	var users []string
	for _, p := range []story.Persona{story.Dana, story.Alice, story.Carol, story.Sam, story.Lena, story.Pat} {
		if slices.ContainsFunc(p.Groups, func(g string) bool { return contract.SameTeam(g, demoPlatformTeam) }) {
			users = append(users, regexp.QuoteMeta(p.User))
		}
	}
	return demoTrust{source: delivery.PublisherSourcePolicy, rules: []delivery.PublisherRule{{Name: "team platform", Issuer: demoSignIssuer,
		Subject: "^(" + strings.Join(users, "|") + ")$", Repository: "^$"}}}
}()
