package mcp

import (
	"cmp"
	"context"
	"encoding/json"
	"regexp"
	"strconv"
	"strings"

	"github.com/trianalab/pacto/v4/pkg/refusal"

	"github.com/trianalab/pacto/v4/internal/app"
	"github.com/trianalab/pacto/v4/pkg/externalid"
	"github.com/trianalab/pacto/v4/pkg/fleet"
)

// The agent write contract: every MCP tool that writes to a registry on an
// agent's behalf follows it. A call plans by default (dry_run is true) and
// returns the plan with its intent digest; it writes only with dry_run false
// and that digest, and an agent's write is a draft a person accepts. Every
// refusal carries a stable code from pkg/refusal and the command a person
// runs about it. pacto_declare is its first tool and pacto_accept its second; pacto_publish_plan and
// pacto_publish stay outside it.

// Refused is a refused write: its code, the input it is about, what
// happened and the command a person runs about it.
type Refused = refusal.Refusal

// DraftRef is the draft a write left: its tag, the bundle it pushed
// (repo@digest) and whether it is signed.
type DraftRef struct {
	Tag       string `json:"tag"`
	Published string `json:"published"`
	Signed    bool   `json:"signed"`
}

// PullRequest is the pull request a stdio pacto_declare with pr opened:
// its URL, the login of the token that opened it, its branch and where the
// token came from.
type PullRequest struct {
	URL         string `json:"url"`
	Login       string `json:"login"`
	Branch      string `json:"branch"`
	TokenSource string `json:"tokenSource"`
}

// WriteResult is what a write tool answers: the plan and its intent digest,
// whether anything was written, the draft it left, the command a person
// accepts that draft with (the dashboard page for a created service), or the
// refusal; with pr, the pull request it opened after the write or why that
// failed (the write stays).
type WriteResult struct {
	Plan             any          `json:"plan,omitempty"`
	IntentDigest     string       `json:"intentDigest,omitempty"`
	Executed         bool         `json:"executed"`
	Draft            *DraftRef    `json:"draft,omitempty"`
	AcceptCLI        string       `json:"acceptCLI,omitempty"`
	Refusal          *Refused     `json:"refusal,omitempty"`
	PullRequest      *PullRequest `json:"pullRequest,omitempty"`
	PullRequestError *Refused     `json:"pullRequestError,omitempty"`
	// Refusals are every refused input of a pacto_create_service plan, each
	// at its field with the closest valid value and the fixes.
	Refusals json.RawMessage `json:"refusals,omitempty"`
}

// dryRun is whether a call only plans: an unset dry_run does.
func dryRun(arg *bool) bool { return arg == nil || *arg }

// RequireIntent refuses a write whose caller passed no intent digest, or
// one that is not the fresh plan's.
func RequireIntent(planned, passed string) *Refused {
	switch {
	case passed == "":
		return refusal.New(refusal.IntentRequired, "intent_digest", "writing needs the intent_digest of the plan you reviewed: call again with dry_run true, "+
			"review the plan, then pass its intent_digest with dry_run false")
	case passed != planned:
		return refusal.StalePlan("intent_digest", passed, planned)
	}
	return nil
}

// writeResultSchema is a write tool's output schema, with the catalog's
// refusal codes.
func writeResultSchema() map[string]any {
	str := map[string]any{"type": "string"}
	schema := refusalSchema()
	// A call that failed before it could tell whether it wrote answers only
	// its refusal: executed is unknown then, so it is left out.
	return map[string]any{"type": "object", "anyOf": []any{
		map[string]any{"required": []string{"executed"}}, map[string]any{"required": []string{"refusal"}}}, "properties": map[string]any{
		"plan":         map[string]any{},
		"intentDigest": str,
		"executed":     map[string]any{"type": "boolean"},
		"acceptCLI":    str,
		"draft": map[string]any{"type": "object", "properties": map[string]any{
			"tag": str, "published": str, "signed": map[string]any{"type": "boolean"}}},
		"refusal": schema,
		"pullRequest": map[string]any{"type": "object", "properties": map[string]any{
			"url": str, "login": str, "branch": str, "tokenSource": str}},
		"pullRequestError": schema,
		"refusals":         map[string]any{"type": "array", "items": schema},
	}}
}

// DeclareArgs are pacto_declare's arguments.
type DeclareArgs struct {
	Service      string   `json:"service,omitempty"`
	Namespace    string   `json:"namespace,omitempty"`
	Dir          string   `json:"dir,omitempty"`
	Registry     string   `json:"registry,omitempty"`
	Accept       []string `json:"accept,omitempty"`
	OnBehalfOf   string   `json:"on_behalf_of,omitempty"`
	DryRun       *bool    `json:"dry_run,omitempty"`
	IntentDigest string   `json:"intent_digest,omitempty"`
	MaxItems     int      `json:"max_items,omitempty"`
	CallWindow   string   `json:"call_window,omitempty"`
	Draft        bool     `json:"draft,omitempty"`
	// PR, Repository, Folder and RepoMap are pacto declare's --pr,
	// --repository, --folder and --repo-map (RepoMap stdio only).
	PR         bool   `json:"pr,omitempty"`
	Repository string `json:"repository,omitempty"`
	Folder     string `json:"folder,omitempty"`
	RepoMap    string `json:"repo_map,omitempty"`
	// Owner, Name and Offering are set only on a claim (service
	// external:<identity>): the owning team, the service name the claim
	// publishes under and the platform offering it intends to join. Owner
	// also names the owner of an accepted offering.
	Owner    string `json:"owner,omitempty"`
	Name     string `json:"name,omitempty"`
	Offering string `json:"offering,omitempty"`
	// Version and From are set only on an offering acceptance (service
	// offering:<name>): the version it publishes and the inferred offering's
	// contribution ref.
	Version string `json:"version,omitempty"`
	From    string `json:"from,omitempty"`
}

// serviceNameRE is serviceNamePattern, the name an offering acceptance
// names.
var serviceNameRE = regexp.MustCompile(serviceNamePattern)

// Claim is the external system a claims and whether a is a claim.
func (a DeclareArgs) Claim() (string, bool) {
	return strings.CutPrefix(a.Service, fleet.ExternalSubjectPrefix)
}

// AcceptedOffering is the offering a accepts and whether a is an
// acceptance (service offering:<name>).
func (a DeclareArgs) AcceptedOffering() (string, bool) {
	return strings.CutPrefix(a.Service, fleet.OfferingSubjectPrefix)
}

// template is whether a accepts a golden path a catalog holds
// (service template:<namespace>/<name>).
func (a DeclareArgs) template() bool {
	return strings.HasPrefix(a.Service, fleet.TemplateSubjectPrefix)
}

// Verb is the command a person runs for a: pacto claim for a claim, pacto
// block plan for an offering or a template, else pacto declare.
func (a DeclareArgs) Verb() string {
	_, offer := a.AcceptedOffering()
	switch _, claim := a.Claim(); {
	case claim:
		return "pacto claim"
	case offer || a.template():
		return "pacto block plan"
	}
	return "pacto declare"
}

// ArgsRefused refuses, before any read, arguments a's subject does not
// take: a claim takes owner, name, registry, draft and intent and names a
// valid external identity; an offering acceptance takes owner, version,
// from, registry, draft and intent; a workload takes no owner, name,
// offering, version or from. Its command carries only arguments the subject
// takes.
func (a DeclareArgs) ArgsRefused() *Refused {
	if name, ok := a.AcceptedOffering(); ok {
		return a.offeringRefused(name)
	}
	id, claim := a.Claim()
	switch {
	case a.Version != "" || a.From != "":
		return refusal.New(refusal.FieldNotAcceptable, "version", "version and from are an offering acceptance's (service offering:<name>): "+
			"call again without them").WithCLI(a.Command(""))
	case claim && a.workloadArgs():
		return refusal.New(refusal.FieldNotAcceptable, "namespace", "pacto claim takes owner, name, offering, registry, draft and intent: "+
			"call again without namespace, dir, accept, max_items, call_window, pr, repository, folder and repo_map").WithCLI(a.Command(""))
	case claim:
		if _, err := externalid.Parse(id); err != nil {
			return refusal.New(refusal.ExternalUnknown, "service", "service external:<identity> names no external identity: "+
				"find its identity with pacto fleet search").WithCLI("pacto claim <identity> --owner <team> --registry <registry>")
		}
	case a.template() && (a.workloadArgs() || a.claimArgs()):
		return refusal.New(refusal.FieldNotAcceptable, "namespace", "a golden path a catalog holds takes registry, draft and intent: "+
			"call again without namespace, dir, accept, max_items, call_window, pr, repository, folder, repo_map, owner, name and offering").WithCLI(a.Command(""))
	case a.claimArgs():
		return refusal.New(refusal.FieldNotAcceptable, "owner", "owner, name and offering are a claim's (service external:<identity>): "+
			"a workload's owner, name and offering come from its contract").WithCLI(a.Command(""))
	}
	return nil
}

// claimArgs is whether a sets an argument only a claim takes.
func (a DeclareArgs) claimArgs() bool {
	return a.Owner != "" || a.Name != "" || a.Offering != ""
}

// claimCommand is the pacto claim a person runs for a, a claim of id.
func (a DeclareArgs) claimCommand(id, reg, intent string) string {
	parts := []string{"pacto claim", id, "--owner", cmp.Or(a.Owner, "<team>")}
	if a.Name != "" {
		parts = append(parts, "--name", a.Name)
	}
	if a.Offering != "" {
		parts = append(parts, "--offering", a.Offering)
	}
	parts = append(parts, "--registry", reg)
	if intent != "" {
		parts = append(parts, "--intent", intent)
	}
	return strings.Join(parts, " ")
}

// workloadArgs is whether a sets an argument only a workload takes.
func (a DeclareArgs) workloadArgs() bool {
	return a.Namespace != "" || a.Dir != "" || len(a.Accept) > 0 || a.MaxItems != 0 || a.CallWindow != "" ||
		a.PR || a.Repository != "" || a.Folder != "" || a.RepoMap != ""
}

// offeringRefused refuses an acceptance of offering name that names no
// offering, or sets an argument it takes not.
func (a DeclareArgs) offeringRefused(name string) *Refused {
	switch {
	case !serviceNameRE.MatchString(name):
		return refusal.New(refusal.FieldNotAcceptable, "service", "service offering:<name> names a lower-case offering of at most 63 characters: "+
			"find its name with pacto_fleet_entities, kind offering and declaration inferred").WithCLI("pacto fleet offerings --inferred")
	case a.workloadArgs() || a.Name != "" || a.Offering != "":
		return refusal.New(refusal.FieldNotAcceptable, "namespace", "accepting an offering takes owner, version, from, registry, draft and intent: "+
			"call again without namespace, dir, accept, max_items, call_window, pr, repository, folder, repo_map, name and offering").WithCLI(a.Command(""))
	}
	return nil
}

// Command is the pacto declare (pacto claim for a claim) a person runs for
// a: it replays every argument the intent digest binds, and the digest when
// intent is set. Without --yes it prints the plan and writes nothing. A
// claim's command carries only the flags pacto claim defines.
func (a DeclareArgs) Command(intent string) string {
	reg := cmp.Or(a.Registry, "<registry>")
	if _, ok := a.AcceptedOffering(); ok {
		return a.offeringCommand(reg, intent)
	}
	if id, ok := a.Claim(); ok {
		return a.claimCommand(id, reg, intent)
	}
	if a.template() {
		_, name, _ := strings.Cut(a.Service, "/")
		return app.DeclareRequest{TemplateSubject: a.Service, Service: name, Registry: reg}.Command(intent)
	}
	parts := []string{"pacto declare", a.Service}
	if a.Namespace != "" {
		parts = append(parts, "--namespace", a.Namespace)
	}
	if a.Dir != "" {
		parts = append(parts, "--dir", a.Dir)
	}
	parts = append(parts, "--registry", reg)
	for _, n := range a.Accept {
		parts = append(parts, "--accept", n)
	}
	if a.MaxItems != 0 {
		parts = append(parts, "--max-items", strconv.Itoa(a.MaxItems))
	}
	if a.CallWindow != "" {
		parts = append(parts, "--call-window", a.CallWindow)
	}
	if a.PR {
		parts = append(parts, "--pr")
	}
	for _, f := range [][2]string{{"--repository", a.Repository}, {"--folder", a.Folder}, {"--repo-map", a.RepoMap}} {
		if f[1] != "" {
			parts = append(parts, f[0], f[1])
		}
	}
	if intent != "" {
		parts = append(parts, "--intent", intent)
	}
	return strings.Join(parts, " ")
}

// RefusalCLI is the command a person runs about a refusal of code that
// names none: the pull request codes add what the person passes, every
// other code replays the plan.
func (a DeclareArgs) RefusalCLI(code refusal.Code) string {
	pr := a
	pr.PR = true
	switch code {
	case refusal.GitHostUnknown:
		return pr.Command("") + " --git-host github|gitlab|bitbucket|gitea"
	case refusal.PullRequestFailed:
		return pr.Command("") + " --yes"
	case refusal.GitTokenMissing, refusal.PullRequestNeedsLocalToken:
		return pr.Command("")
	}
	return a.Command("")
}

// RefusalMCP is the pacto_declare call an agent makes about a refusal of
// code: a replays as a dry run. A person code or a plan-binding code gets
// none ("", so the catalog's read or plan tool stays): no next step routes
// an agent around a person or re-proposes a stale plan.
func (a DeclareArgs) RefusalMCP(code refusal.Code) string {
	if e, _ := refusal.Lookup(code); e.Person || code == refusal.PlanStale || code == refusal.IntentRequired {
		return ""
	}
	dry := true
	a.DryRun, a.IntentDigest = &dry, ""
	data, _ := json.Marshal(a) // ponytail: plain fields always marshal; omitempty keeps an unset one out of the replay, since "" fails its pattern
	return "pacto_declare " + string(data)
}

// Declarer plans and writes declarations for pacto_declare. The command
// layer supplies it, so this package never depends on the app service: Plan
// returns the plan as JSON (its intentDigest member is the plan's digest),
// Execute the run's result as JSON (plan, executed, tag, published, draft,
// signed). A refusal is the *Refused, never an error.
type Declarer interface {
	Plan(ctx context.Context, a DeclareArgs) (json.RawMessage, *Refused, error)
	Execute(ctx context.Context, a DeclareArgs) (json.RawMessage, *Refused, error)
}

// declaredRun is the part of a Declarer's JSON pacto_declare reads.
type declaredRun struct {
	Service      string          `json:"service"`
	IntentDigest string          `json:"intentDigest"`
	AcceptCLI    string          `json:"acceptCLI"`
	Unchanged    string          `json:"unchanged"`
	Plan         json.RawMessage `json:"plan"`
	Executed     bool            `json:"executed"`
	Tag          string          `json:"tag"`
	Published    string          `json:"published"`
	Draft        bool            `json:"draft"`
	Signed       bool            `json:"signed"`
	// PullRequest and PullRequestError are a stdio run's pull request.
	PullRequest      *PullRequest `json:"pullRequest"`
	PullRequestError *Refused     `json:"pullRequestError"`
	// Repository is the plan's repository, which a failed pull request's
	// command names.
	Repository *struct {
		URL string `json:"url"`
	} `json:"repository"`
}

// offeringCommand is the pacto block command a person runs for a, with
// the flags that command defines. The --detected whose installation key
// verifies from is the person's own: a stdio server's is its own
// --detected, which a person's machine may not read.
func (a DeclareArgs) offeringCommand(reg, intent string) string {
	return app.DeclareRequest{Service: a.Service, From: a.From, Detected: "k8s:<namespace>/<configmap>", Registry: reg, Version: cmp.Or(a.Version, "<version>"),
		Owner: a.Owner}.Command(intent)
}
