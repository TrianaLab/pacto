package app

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"net/url"
	"path/filepath"
	"strings"
	"time"

	"github.com/trianalab/pacto/v5/pkg/refusal"

	"github.com/trianalab/pacto/v5/internal/discover"
	"github.com/trianalab/pacto/v5/internal/fleetsrc"
	"github.com/trianalab/pacto/v5/pkg/backstage"
	"github.com/trianalab/pacto/v5/pkg/contract"
	"github.com/trianalab/pacto/v5/pkg/fleet"
	"github.com/trianalab/pacto/v5/pkg/semver"
)

// maxSummaryRunes is the service.summary bound of the 2.5 schema.
const maxSummaryRunes = 200

// templateReadsNoWorkload is why a golden path's repository rungs that read
// a workload give nothing.
const templateReadsNoWorkload = "a golden path reads no workload"

// InferredTemplate reads the inferred golden path subject names,
// template:<namespace>/<name>, from the Backstage catalog at baseURL with the
// reader token: through the same source and fold the fleet snapshot uses, so
// the name rule and the bounds are the same. A catalog that cannot be read
// is a refusal with its sanitized reason, never "no such template".
func (s *Service) InferredTemplate(ctx context.Context, baseURL, token, subject string) (*fleet.InferredTemplate, error) {
	ref, ok := strings.CutPrefix(subject, fleet.TemplateSubjectPrefix)
	ns, name, slash := strings.Cut(ref, "/")
	if !ok || !slash || ns == "" || name == "" {
		return nil, refusal.New(refusal.NameInvalid, subject, subject+" names no golden path: a catalog template is template:<namespace>/<name>")
	}
	if !contract.ValidSlug(name) {
		// The fold skips such a name, so it is never found: say why.
		return nil, refusal.New(refusal.NameInvalid, subject, fmt.Sprintf("%q is no name a contract can carry: a golden path is named in lower-case letters, digits and dashes", name))
	}
	if baseURL == "" {
		return nil, refusal.New(refusal.TemplateCatalogUnset, "--backstage-url", "accepting a template reads the Backstage catalog: "+refusal.Arg("--backstage-url <url>")+"; the reader token comes from PACTO_BACKSTAGE_TOKEN").WithCLI(DeclareRequest{TemplateSubject: subject, Service: name}.templateCommand(""))
	}
	src, err := fleetsrc.NewBackstageSource(backstage.SourceKind, baseURL, token, s.env().now)
	if err != nil {
		return nil, refusal.New(refusal.TemplateCatalogUnset, "--backstage-url", "the Backstage URL cannot be read").WithCause(err)
	}
	col, _ := src.Collect(ctx) // ponytail: Collect never fails; its state says why
	u, _ := url.Parse(baseURL) // NewBackstageSource parsed it
	host := u.Host
	if st := col.State; st.Status == fleet.SourceUnavailable {
		return nil, refusal.New(refusal.TemplateCatalogUnavailable, "--backstage-url", "the catalog at "+host+" could not be read").WithCause(errors.New(st.Error.Message))
	}
	// ponytail: one memory source does no I/O, so the build cannot fail.
	snap, _ := fleet.Build(context.WithoutCancel(ctx), fleet.BuildOptions{Now: s.env().now}, fleet.NewMemorySource(src.ID(), src.Kind(), col))
	// The lookup reaches past the list cap: a listed template is never
	// refused as missing.
	t, known := fleet.NewQuery(snap).InferredTemplate(subject)
	if t != nil {
		return t, nil
	}
	msg := "no template " + ref + " in the catalog at " + host
	if !known {
		msg += " (the catalog read was partial, so it may hold one past the read)"
	}
	return nil, refusal.New(refusal.TemplateNotFound, subject, msg).WithCLI("pacto fleet entities --template --backstage-url " + baseURL)
}

// fromTemplate writes the golden path a person accepts from an inferred
// template (Decision 10): a 2.5 pacto.yaml naming the template, its summary,
// service.template and the owner the change names, and a record that infers
// nothing. The golden path holds the contract only; the owner the catalog
// names stays a note when the change names none. Only a
// first acceptance into an empty repository is planned (Decision 19), so a
// name another service or golden path holds is never written over.
func (pl *declarePlanner) fromTemplate(ctx context.Context) error {
	t := pl.req.Template
	if !contract.ValidSlug(t.Name) {
		return refusal.New(refusal.NameInvalid, pl.req.TemplateSubject, fmt.Sprintf("%q is no name a contract can carry: a golden path is named in lower-case letters, digits and dashes", t.Name))
	}
	pl.plan.Service = t.Name
	tags, err := pl.reg.Tags(ctx, pl.repo())
	if err != nil {
		return refusal.New(refusal.RegistryUnreadable, pl.repo(), "listing the versions in "+pl.repo()+": "+err.Error())
	}
	if v := semver.Filter(tags); len(v) > 0 {
		return refusal.New(refusal.NameTaken, pl.repo(), fmt.Sprintf("%s already holds %s %s: a template is accepted only into an empty repository; publish later versions of a golden path with pacto publish, "+
			"or accept it with another --registry", pl.repo(), t.Name, v[0])).WithCLI("pacto publish <dir>")
	}
	pl.dir = filepath.Join(pl.scratch, t.Name)
	pl.rec = &contract.InferredRecord{Format: contract.InferredRecordFormat, Inputs: contract.InferredInputs{Pacto: pl.s.buildVersion()}, Fields: []contract.Inferred{}}
	pl.plan.Notes = append(pl.plan.Notes, templateNotes(t, pl.req.Owner)...)
	raw := templateContract(t)
	if pl.req.Owner != "" {
		// ponytail: templateContract writes a service mapping, so the owner sets.
		raw, _ = contract.SetServiceOwner(raw, contract.Owner{Team: pl.req.Owner})
	}
	return pl.writeFile(DefaultContractPath, raw)
}

// templateNotes say where the template was read, that the golden path holds
// the contract only and, when the change names no owner, which owner the
// catalog names.
func templateNotes(t *fleet.InferredTemplate, owner string) []string {
	read := ""
	if t.ObservedAt != nil {
		read = ", read " + t.ObservedAt.UTC().Format(time.RFC3339)
	}
	out := []string{"drafted from " + t.Entity + " in " + t.From + read,
		"the golden path holds the contract only: Backstage keeps the template's steps and skeleton; open it there to scaffold code"}
	if t.OwnerKey != "" && owner == "" {
		out = append(out, "Backstage names "+t.OwnerKey+" as owner: declare service.owner in a later version")
	}
	return out
}

// templateContract is the pacto.yaml of a template's golden path:
// service.summary is the catalog's description, else its title, cut to the
// schema's 200 characters, and left out when the catalog gives neither.
func templateContract(t *fleet.InferredTemplate) []byte {
	summary := ""
	if s := []rune(cmp.Or(t.Summary, t.Title)); len(s) > 0 {
		summary = "  summary: " + discover.Quote(string(s[:min(len(s), maxSummaryRunes)])) + "\n"
	}
	return fmt.Appendf(nil, "pactoVersion: \"2.5\"\nservice:\n  name: %s\n  version: %s\n%s  template: {}\n", discover.Quote(t.Name), firstDeclaration, summary)
}

// templateCommand is the pacto block command that replays a template's
// acceptance as a golden path: the catalog, the registry, the owner, the
// draft accepted and intent.
func (req DeclareRequest) templateCommand(intent string) string {
	ref, _ := strings.CutPrefix(req.TemplateSubject, fleet.TemplateSubjectPrefix)
	return blockCommand(intent, "golden-path/"+req.Service, "inferred:"+ref, "--backstage-url", cmp.Or(req.BackstageURL, "<backstage-url>"),
		"--registry", cmp.Or(req.Registry, "<registry>"), "--owner", req.Owner, "--from-draft", req.FromDraft)
}
