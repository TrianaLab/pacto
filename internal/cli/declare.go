package cli

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"path"
	"strings"

	"github.com/spf13/pflag"
	"k8s.io/client-go/dynamic"

	"github.com/trianalab/pacto/v5/internal/app"
	"github.com/trianalab/pacto/v5/internal/gitexport"
	"github.com/trianalab/pacto/v5/internal/k8sclient"
	"github.com/trianalab/pacto/v5/pkg/contract"
	"github.com/trianalab/pacto/v5/pkg/fleet"
	"github.com/trianalab/pacto/v5/pkg/refusal"
	"github.com/trianalab/pacto/v5/pkg/signing"
	"github.com/trianalab/pacto/v5/pkg/words"
)

// errDraftAndFromDraft refuses a run that would both write and accept a
// draft.
var errDraftAndFromDraft = errors.New("--draft writes a new draft and --from-draft accepts one: pass only one of them")

// signerFlags registers who signs a declared version or a draft, and the
// trust the owner policy is verified with.
func signerFlags(f *pflag.FlagSet, req *app.DeclareRequest) {
	f.StringVar(&req.Signing.Key, "sign-key", "", "sign with this key file: a key names no person, so the run writes a draft")
	f.StringVar(&req.Signing.OIDCIssuer, "oidc-issuer-url", "https://oauth2.sigstore.dev/auth", "OpenID Connect issuer of the Sigstore login")
	f.StringVar(&req.Signing.OIDCClient, "oidc-client-id", "sigstore", "OpenID Connect client of the Sigstore login")
	f.BoolVar(&req.Signing.Device, "device", false, "log in with a device code instead of a browser")
	f.StringVar(&req.Signing.FulcioURL, "fulcio-url", signing.PublicFulcio, "Fulcio to get the signing certificate from")
	f.StringVar(&req.Signing.TimestampURL, "timestamp-url", "", "timestamp authority to date the signature with")
	f.StringVar(&req.Signing.RekorURL, "rekor-url", signing.PublicRekor, "Rekor transparency log the signature is recorded in (with --sign-key: none unless set, as pacto mcp signs)")
	f.StringVar(&req.Signing.TrustedRoot, "trusted-root", "", "Sigstore trusted root JSON to verify with (default: public-good Sigstore)")
	f.StringVar(&req.DeliveryTrust, "delivery-trust", "", "the trust config the target snapshots that carry the owner policy are verified with: "+
		"a YAML file with a key scoped to each cluster (default $"+app.TrustEnv+")")
}

// ClusterContextNext is the next step of a plan that reads a cluster no
// kubeconfig context reaches.
const ClusterContextNext = "point the current kubeconfig context at the hub (kubectl config use-context <hub>, or KUBECONFIG=<file>), then run the same command"

// kubeconfigDynamic is the cluster client every command reads the cluster
// with: a kubeconfig that names no cluster is ClusterUnreachable with the
// step that fixes it, never client-go's bare "try setting
// KUBERNETES_MASTER" (unified audit R11-32, RC18).
func kubeconfigDynamic() (dynamic.Interface, error) {
	dyn, err := k8sclient.NewDynamic()
	if err != nil {
		return nil, refusal.New(refusal.ClusterUnreachable, "kubeconfig", "this command reads the cluster, and no kubeconfig context reaches one").
			WithCause(err).WithCLI(ClusterContextNext)
	}
	return dyn, nil
}

// clusterDynamic is the kubeconfig client a plan reads the cluster with:
// none without a registry (the plan is refused before any read), and none
// when the client fails, unless need names the read that cannot go without.
func clusterDynamic(registry, need string) (dynamic.Interface, error) {
	if registry == "" {
		return nil, nil
	}
	dyn, err := initDynamic()
	switch {
	case err != nil && need != "":
		// a coded refusal with the step that fixes it (unified audit R5-35):
		// with no cluster the read cannot run, so retrying never helps
		// refusal: words (need names the command in words)
		return nil, refusal.New(refusal.ClusterUnreachable, "kubeconfig", need+" reads the cluster, and no kubeconfig context reaches one").
			WithCause(err).WithCLI(ClusterContextNext)
	case err != nil:
		return nil, nil
	}
	return dyn, nil
}

// printDeclarePlan prints the plan block: what is published where, every
// range, who signs, where it was inferred from, then what the plan skipped,
// cannot back or notes, the cluster read's coverage and the policy note.
func printDeclarePlan(w io.Writer, p *app.DeclarePlan) {
	if p.Unchanged != "" {
		_, _ = fmt.Fprintf(w, "plan: %s unchanged since %s: nothing to publish\n", p.Service, p.Unchanged)
		printPullRequestPlan(w, p.PullRequest)
		return
	}
	from := "first declaration"
	if p.Baseline != nil {
		from = "from " + p.Baseline.Version
	}
	_, _ = fmt.Fprintf(w, "plan: oci://%s:%s (%s, contract only, deploy: %s)\n", p.BundleRepo, p.Version, from, p.Deploy)
	for _, r := range p.Ranges {
		_, _ = fmt.Fprintf(w, "  dependencies.%s.compatibility: %s\n", r.Dependency, rangeText(r))
	}
	_, _ = fmt.Fprintf(w, "state: %s, signed by %s\n", p.State, signerLine(p.Signer))
	if p.InferredFrom != "" {
		cluster := ""
		if p.Cluster != "" {
			cluster = " (cluster " + p.Cluster + ")"
		}
		_, _ = fmt.Fprintf(w, "inferredFrom %s%s\n", inferredFromText(p.InferredFrom), cluster)
	}
	printDeclareRepository(w, p)
	printPullRequestPlan(w, p.PullRequest)
	for _, s := range p.Skipped {
		_, _ = fmt.Fprintf(w, "skipped %s, signed by %s: %s\n", s.Tag, s.Signer, s.Why)
	}
	for _, u := range p.Unbacked {
		_, _ = fmt.Fprintf(w, "not backed by the cluster read or the baseline: %s\n", u)
	}
	if p.UnbackedUnchecked != "" {
		_, _ = fmt.Fprintf(w, "unbacked changes unknown: nothing was checked against the cluster and the baseline (%s)\n", p.UnbackedUnchecked)
	}
	for _, n := range p.Notes {
		_, _ = fmt.Fprintln(w, "note: "+n)
	}
	if n := len(p.Coverage); n > 0 {
		_, _ = fmt.Fprintf(w, "Cluster read: %d of %s complete\n", complete(p.Coverage), words.Count(n, "source", "sources"))
	}
	if p.PolicyNote != "" {
		_, _ = fmt.Fprintln(w, p.PolicyNote)
	}
	printDeclareDrafts(w, p)
	_, _ = fmt.Fprintln(w, "intent: "+p.IntentDigest)
}

// printPullRequestPlan prints the pull request --pr would open.
func printPullRequestPlan(w io.Writer, r *app.PRPlan) {
	if r == nil {
		return
	}
	_, _ = fmt.Fprintf(w, "pull request: %s %s, branch %s, files %s and %s, with %s\n", r.Kind, r.URL, r.Branch,
		path.Join(r.Folder, app.DefaultContractPath), path.Join(r.Folder, contract.InferredRecordFile), r.TokenSource)
}

// printDeclareRepository prints where the service's source lives and how
// it was found, or that it is unknown and why each rung gave nothing.
func printDeclareRepository(w io.Writer, p *app.DeclarePlan) {
	if p.Repository != nil {
		_, _ = fmt.Fprintln(w, "repository: "+app.RepositoryText(p.Repository))
		return
	}
	if len(p.RepositoryTried) > 0 {
		_, _ = fmt.Fprintln(w, "repository: unknown")
	}
	for _, n := range p.RepositoryTried {
		_, _ = fmt.Fprintf(w, "  tried %s: %s\n", n.Rung, n.Reason)
	}
}

// printDeclareDrafts prints the drafts waiting in the bundle repository, one
// line each: who asked, for whom and what it requests.
func printDeclareDrafts(w io.Writer, p *app.DeclarePlan) {
	if p.DraftsTotal == 0 {
		return
	}
	shown := ""
	if p.DraftsTotal > len(p.Drafts) {
		shown = fmt.Sprintf(" (newest %d of %d)", len(p.Drafts), p.DraftsTotal)
	}
	_, _ = fmt.Fprintf(w, "Drafts%s:\n", shown)
	for _, d := range p.Drafts {
		_, _ = fmt.Fprintln(w, "  "+draftLine(d))
	}
}

// draftLine is one draft as the plan lists it.
func draftLine(d app.DraftView) string {
	if d.State == "unreadable" {
		return d.Tag + " unreadable: " + d.Reason
	}
	// Only a signature proves who asked: an unsigned record's asker is a claim.
	by := "an agent"
	switch {
	case d.Signed && d.Asker.Subject != "":
		by = d.Asker.Subject
	case d.Asker.Class == contract.SignerClassHuman:
		by = "a person"
	}
	line := d.Tag + " by " + by
	if d.OnBehalfOf != "" {
		line += " for " + d.OnBehalfOf
	}
	if len(d.Requested) > 0 {
		line += ", requests " + strings.Join(d.Requested, ", ")
	}
	if !d.Signed {
		line += " (unsigned)"
	}
	if d.Reason != "" {
		line += " (" + d.Reason + ")"
	}
	return line
}

// rangeText is one dependency's declared range, what proposed it and
// whether this run accepted it.
func rangeText(r app.DeclaredRange) string {
	var why []string
	if r.Accepted {
		why = append(why, "accepted by you")
	} else if r.Proposed != "" {
		why = append(why, "proposed "+r.Proposed)
	}
	if r.Observed != "" {
		why = append(why, "observed "+r.Observed)
	}
	if len(why) == 0 {
		return r.Compatibility
	}
	return r.Compatibility + " (" + strings.Join(why, "; ") + ")"
}

// signerLine names who signs a plan, and why it writes what it writes.
func signerLine(s app.SignerView) string {
	who := s.Subject
	switch {
	case s.Source == "login" && who == "":
		who = "you, after a Sigstore login at " + s.Issuer
	case s.Source == "none":
		who = "nobody (an unsigned draft)"
	case who == "":
		who = "a " + s.Source + " that names no person"
	default:
		who += " via " + s.Issuer
	}
	if s.Why != "" {
		who += " (" + s.Why + ")"
	}
	return who
}

// complete counts the coverage rows read in full.
func complete(rows []contract.InferredCoverage) int {
	n := 0
	for _, r := range rows {
		if r.State == contract.CoverageComplete {
			n++
		}
	}
	return n
}

// printDeclareResult prints what a run wrote, after the plan its OnPlan
// printed.
func printDeclareResult(w io.Writer, res *app.DeclareResult) {
	p := res.Plan
	id, claim := contract.InferredFromExternal(p.InferredFrom)
	_, _, _, offer := contract.InferredFromOffering(p.InferredFrom)
	switch {
	case p.Unchanged != "":
		printDeclarePlan(w, &p)
	case !res.Executed:
		return
	case claim:
		printClaimResult(w, res, id)
	case offer:
		printOfferingResult(w, res)
	case res.Draft:
		_, _ = fmt.Fprintf(w, "wrote %s (%s): a person accepts it %s\n", res.Tag, res.Published, acceptWay(p))
	default:
		_, _ = fmt.Fprintf(w, "signed as %s via %s\n", p.Signer.Subject, p.Signer.Issuer)
		_, _ = fmt.Fprintf(w, "published %s (inferredFrom %s)\n", res.Published, inferredFromText(p.InferredFrom))
	}
	if r := res.PullRequest; r != nil {
		_, _ = fmt.Fprintf(w, "opened %s as %s (%s)\n", r.URL, r.Login, r.TokenSource)
	}
}

// exportPR opens the pull request of a block publish --pr run with the person's
// own Git token: the host kind and the token are resolved before anything
// is written, and the files committed are the exact ones written.
type exportPR struct {
	d       deps
	req     app.DeclareRequest
	gitHost string
	kind    gitexport.Kind
	token   string
}

// resolve detects p's Git host and finds the person's token for it,
// refusing the run when either is unknown. It makes no request to the host.
func (x *exportPR) resolve(ctx context.Context, p *app.DeclarePlan) error {
	r := p.Repository // ponytail: a --pr plan without a repository is refused (RepositoryUnknown)
	kind, e := gitexport.Detect(r.URL, x.gitHost, os.Getenv)
	if e != nil {
		return refusal.New(e.Code, "--git-host", e.Message)
	}
	fill := x.d.gitCredentialFill
	if fill == nil {
		fill = gitexport.CredentialFill
	}
	token, source, e := gitexport.Token(ctx, kind, r.URL, os.Getenv, fill)
	if e != nil {
		return refusal.New(e.Code, "--pr", e.Message)
	}
	tag := p.Version
	if p.State == contract.DeclarationDraft {
		tag = "<next draft tag>"
	}
	x.kind, x.token = kind, token
	p.PullRequest = &app.PRPlan{Kind: string(kind), URL: r.URL, Folder: r.Folder, Branch: gitexport.Branch(p.Service, tag), TokenSource: source}
	return nil
}

// export opens the pull request after res was written, or for an unchanged
// plan with the baseline bundle's own files. A failure keeps what was
// published and says how to retry.
func (x *exportPR) export(ctx context.Context, res *app.DeclareResult) error {
	p := &res.Plan
	if p.PullRequest == nil {
		// An unchanged plan wrote nothing and never reached OnPlan.
		if err := x.resolve(ctx, p); err != nil {
			return err
		}
	}
	dec := gitexport.Declaration{Service: p.Service, Tag: res.Tag, Bundle: res.Published, State: contract.DeclarationDeclared, Signer: p.Signer.Subject,
		Rung: p.Repository.Rung}
	what := "published " + res.Published
	switch {
	case !res.Executed:
		// The baseline's own state, and the identity it counted by.
		dec.Tag, dec.Bundle, dec.Signer = p.Unchanged, p.Baseline.Bundle, p.Baseline.Signer
		dec.State = cmp.Or(p.Baseline.State, "published")
		what = p.Service + " is unchanged since " + p.Unchanged
	case res.Draft:
		dec.State, dec.OnBehalfOf = contract.DeclarationDraft, x.req.OnBehalfOf
		if !res.Signed {
			dec.Signer = ""
		}
	}
	r := p.Repository
	opened, e := gitexport.Open(ctx, gitexport.Request{Kind: x.kind, URL: r.URL, Folder: r.Folder, Files: res.Files, Token: x.token,
		Confirmed: r.Rung == contract.RepositoryRungGiven && !x.req.Agent, Declaration: dec, Transport: x.d.gitTransport})
	if e != nil {
		res.PullRequestError = refusal.New(e.Code, "--pr", e.Message)
		return fmt.Errorf("%s; the pull request failed: %s; rerun pacto block publish with --pr to retry", what, e.Message)
	}
	res.PullRequest = &app.PullRequestResult{URL: opened.URL, Login: opened.Login, Branch: opened.Branch, TokenSource: p.PullRequest.TokenSource}
	return nil
}

// printClaimResult prints what a claim of external system id wrote: the
// claimed version and who signed it, or the draft and the command a person
// accepts it with.
func printClaimResult(w io.Writer, res *app.DeclareResult, id string) {
	p := res.Plan
	if res.Draft {
		_, _ = fmt.Fprintf(w, "wrote %s of %s%s (%s): a person accepts it with %s\n", res.Tag, fleet.ExternalSubjectPrefix, id, res.Published, p.AcceptCLI)
		return
	}
	_, _ = fmt.Fprintf(w, "claimed %s%s -> oci://%s:%s\n", fleet.ExternalSubjectPrefix, id, p.BundleRepo, p.Version)
	_, _ = fmt.Fprintf(w, "  signed by %s (person), inferredFrom: %s, no Git write\n", p.Signer.Subject, id)
}

// printOfferingResult prints what an offering acceptance wrote: the
// declared version and who signed it, or the draft and the command a person
// accepts it with.
func printOfferingResult(w io.Writer, res *app.DeclareResult) {
	p := res.Plan
	if res.Draft {
		_, _ = fmt.Fprintf(w, "wrote %s of %s%s (%s): a person accepts it with %s\n", res.Tag, fleet.OfferingSubjectPrefix, p.Service, res.Published, p.AcceptCLI)
		return
	}
	_, _ = fmt.Fprintf(w, "declared %s%s -> oci://%s:%s\n", fleet.OfferingSubjectPrefix, p.Service, p.BundleRepo, p.Version)
	_, _ = fmt.Fprintf(w, "  signed by %s (person), inferredFrom: %s, producer signature checked, no Git write\n", p.Signer.Subject, inferredFromText(p.InferredFrom))
}

// inferredFromText is a declaration's inferredFrom as the CLI prints it:
// an accepted offering as offering <producer>/<service> and its digest,
// anything else as it is.
func inferredFromText(from string) string {
	if producer, service, digest, ok := contract.InferredFromOffering(from); ok {
		return "offering " + producer + "/" + service + " (" + digest + ")"
	}
	return from
}

// acceptWay is how a person accepts the draft p planned: the command, else
// the dashboard page a created service is reviewed on, else that page by
// name, never an empty command (cold test r14).
func acceptWay(p app.DeclarePlan) string {
	switch {
	case p.AcceptCLI != "":
		return "with " + p.AcceptCLI
	case p.AcceptURL != "":
		return "on " + p.AcceptURL
	}
	return "in the dashboard's Create service, where it is reviewed and signed"
}
