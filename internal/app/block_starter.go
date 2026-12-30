package app

import (
	"context"
	"encoding/json"
	"strings"
	"time"

	"github.com/trianalab/pacto/v5/pkg/block"
	"github.com/trianalab/pacto/v5/pkg/contract"
	"github.com/trianalab/pacto/v5/pkg/oci"
	"github.com/trianalab/pacto/v5/pkg/ociindex"
	"github.com/trianalab/pacto/v5/pkg/publish"
	"github.com/trianalab/pacto/v5/pkg/refusal"
	"github.com/trianalab/pacto/v5/pkg/semver"
)

// starterRecordType is the artifact type of the record an installation
// writes for each starter catalog version it imported.
const starterRecordType = "application/vnd.pacto.starter-import.v1+json"

// StarterActor is who the Audit log names for an installation's own import
// of the starter catalog.
const StarterActor = "Pacto"

// The outcomes of pacto block starter.
const (
	// StarterImported: the first import, published by the installation.
	StarterImported = "imported"
	// StarterProposed: an earlier version was imported, so the newer one is
	// a plan a person reviews and publishes; nothing was written.
	StarterProposed = "proposed"
	// StarterCurrent: this version, or a newer one, was imported already.
	StarterCurrent = "current"
	// StarterNone: no catalog was named and this build (a dev build)
	// publishes none of its own; nothing was read or written.
	StarterNone = "none"
)

// StarterResult is what an installation's starter catalog import did.
// Imported is the newest version recorded before it ran; Plan, on
// StarterProposed, the plan a person reviews.
type StarterResult struct {
	Outcome  string             `json:"outcome"`
	Catalog  string             `json:"catalog"`
	Imported string             `json:"imported,omitempty"`
	Record   string             `json:"record,omitempty"`
	Entries  []CatalogPublished `json:"entries,omitempty"`
	// Declarations are what the first import published, the Crossplane
	// Configuration of each package it copied after the first document:
	// what a cluster with no operator applies.
	Declarations string      `json:"declarations,omitempty"`
	Plan         *block.Plan `json:"-"`
}

// starterRecord is the signed body of the record of one import.
type starterRecord struct {
	Action  string             `json:"action"`
	Actor   string             `json:"actor"`
	Catalog string             `json:"catalog"`
	At      string             `json:"at"`
	Entries []CatalogPublished `json:"entries"`
}

// ImportStarter brings the starter catalog the catalog start of c names
// (Pacto's own at this binary's version when it names none) into c's
// registry through the catalog start of the offering kind. With no import
// recorded in <registry>/pacto-starter-catalog it plans and publishes the
// copy, keeping every entry whose repository holds any version (the
// platform's own wins by name), signed by the caller's signer (the
// installation key), then records "Pacto imported the starter catalog
// <version>", signed and tagged with the version, which the Audit log
// reads. A record of an older version only plans the copy for a person to
// review (StarterProposed): an upgrade never applies it. A record of this
// version or a newer one does nothing, so a rerun is a no-op.
func (s *Service) ImportStarter(ctx context.Context, k *block.Kernel, c block.Change) (StarterResult, error) {
	if c.Start == nil || c.Start.Catalog == nil {
		return StarterResult{}, refusal.New(refusal.ArgumentInvalid, "--start", "the starter import is a catalog start")
	}
	if _, err := semver.Parse(strings.TrimPrefix(s.Version, "v"), semver.Strict); c.Start.Catalog.Repo == "" && err != nil {
		return StarterResult{Outcome: StarterNone}, nil
	}
	ref, err := catalogPlanner{s}.packRef(*c.Start.Catalog)
	if err != nil {
		return StarterResult{}, err
	}
	c.Start = &block.Start{Catalog: &ref}
	registry := contract.TrimOCIScheme(c.Registry)
	if registry == "" {
		return StarterResult{}, refusal.New(refusal.NoRegistry, "--registry", "the starter catalog is imported into the installation registry: "+refusal.NameRegistry)
	}
	repo := oci.InstallationRepository(registry, oci.StarterRepository)
	reg := s.env().publishRegistry()
	tags, err := reg.Tags(ctx, repo)
	if err != nil {
		return StarterResult{}, refusal.New(refusal.RegistryUnreadable, repo, "listing the starter catalog imports in "+repo+": "+err.Error())
	}
	res := StarterResult{Catalog: ref.Repo + ":" + ref.Version, Imported: semver.Newest(tags)}
	if res.Imported != "" {
		if semver.Compare(ref.Version, res.Imported) <= 0 {
			res.Outcome = StarterCurrent
			return res, nil
		}
		p, err := k.PlanChange(ctx, c)
		res.Outcome, res.Plan = StarterProposed, &p
		return res, err
	}
	return s.firstStarterImport(ctx, k, c, repo, res)
}

// firstStarterImport publishes the plan of c, the installation's first
// import of the starter catalog, signed with the caller's key, then records
// it in repo tagged with the catalog's version.
func (s *Service) firstStarterImport(ctx context.Context, k *block.Kernel, c block.Change, repo string, res StarterResult) (StarterResult, error) {
	caller := BlockCallerOf(ctx)
	if caller.Declare.Signing.Key == "" {
		return res, refusal.New(refusal.SignerUnverified, "--sign-key", "the installation signs its starter catalog import: "+refusal.Arg("--sign-key <installation key>"))
	}
	sc, err := keyDeclareSigner(caller.Declare.Signing)
	if err != nil {
		return res, refusal.New(refusal.SignerUnverified, "--sign-key", err.Error())
	}
	caller.StarterImport = true
	if caller.Seen == nil {
		caller.Seen = &BlockSeen{}
	}
	ctx = WithBlockCaller(ctx, caller)
	p, err := k.PlanChange(ctx, c)
	if err != nil {
		return res, err
	}
	if _, err := k.Publish(ctx, p, block.Approval{}); err != nil {
		return res, err
	}
	res.Entries, res.Declarations = caller.Seen.Catalog, string(p.Declarations)
	version := c.Start.Catalog.Version
	now := s.env().now().UTC()
	body, _ := json.Marshal(starterRecord{Action: StarterImported, Actor: StarterActor, Catalog: res.Catalog, At: now.Format(time.RFC3339), Entries: res.Entries}) // plain data
	ann := map[string]string{ociindex.AnnAction: StarterImported, ociindex.AnnActor: StarterActor,
		ociindex.AnnObject: "the starter catalog " + version, ociindex.AnnCreated: now.Format(time.RFC3339)}
	reg := s.env().publishRegistry()
	d, err := reg.Write(ctx, repo, publish.Blob(starterRecordType, body, ann))
	if err == nil {
		err = publish.SignDigest(ctx, reg, sc.Signer, repo, d)
	}
	if err == nil {
		err = reg.Tag(ctx, repo, d, version)
	}
	if err != nil {
		return res, refusal.New(refusal.RegistryUnreadable, repo, "the starter catalog was copied, but recording the import failed: "+err.Error()+"; run it again to record it")
	}
	res.Outcome, res.Record = StarterImported, repo+":"+version+"@"+d
	return res, nil
}
