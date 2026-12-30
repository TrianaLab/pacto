package main

import (
	"testing/fstest"
	"time"

	"github.com/trianalab/pacto/v5/pkg/contract"
	"github.com/trianalab/pacto/v5/pkg/delivery"
	"github.com/trianalab/pacto/v5/pkg/fleet"
	"github.com/trianalab/pacto/v5/pkg/lock"
)

// gapService is the demo service whose repository has no CI connected, and
// gapAsker the person who published it by hand.
const (
	gapService = "ledger-export"
	gapAsker   = "dana@acme.example"
)

// gapPacto is ledger-export 0.1.0 as dana declared it.
const gapPacto = `pactoVersion: "2.5"
service:
  name: ledger-export
  version: 0.1.0
  owner:
    team: data-platform
  summary: Exports the ledger to the data warehouse every night
`

// demoAdoptionGap is a person publishing a service by hand: dana declared
// ledger-export 0.1.0, signed with her own identity, and the record of the
// declaration names its repository from the image's source label. No CI
// publish from that repository was verified, so the fleet raises an adoption
// gap. The revision is built in memory and never published.
func demoAdoptionGap(now time.Time) fleet.RawRevision {
	rec := &contract.InferredRecord{Format: contract.InferredRecordFormat, Inputs: contract.InferredInputs{Pacto: "demo"},
		Declaration: &contract.InferredDeclaration{State: contract.DeclarationDeclared,
			Asker: contract.InferredSigner{Subject: gapAsker, Issuer: handoverIssuer, Class: contract.SignerClassHuman},
			Repository: &contract.InferredSourceRepository{URL: "https://github.com/trianalab/" + gapService,
				Rung: contract.RepositoryRungImageLabel, Folder: ".", FolderRung: contract.FolderRungDefault}}}
	fsys := fstest.MapFS{"pacto.yaml": {Data: []byte(gapPacto)}, contract.InferredRecordFile: {Data: rec.Marshal()}}
	c, doc, err := contract.ParseDocument([]byte(gapPacto))
	if err != nil {
		panic(err) // a constant above
	}
	h, err := lock.HashFS(fsys)
	if err != nil {
		panic(err) // an in-memory FS
	}
	return fleet.RawRevision{
		Bundle:       &contract.Bundle{Contract: c, RawYAML: []byte(gapPacto), FS: fsys},
		RequestedRef: requestedRef(demoRegistry, gapService, "0.1.0"), ResolvedRef: demoRegistry + gapService + "@" + h, Digest: h, Document: doc,
		Provenance: &fleet.BundleProvenance{
			// a person's signature: the declaration it carries is judged, never a publisher rule or pin
			Signature: judgedSignature(trianalabTrust(), gapService, delivery.PublisherIdentity{Issuer: handoverIssuer, Subject: gapAsker}),
			Signers:   []fleet.VerifiedSigner{{Subject: gapAsker, Issuer: handoverIssuer, Class: contract.SignerClassHuman}},
			Source:    "local", CheckedAt: now,
		},
	}
}
