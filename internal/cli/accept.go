package cli

import (
	"cmp"
	"fmt"
	"io"
	"strings"

	"github.com/trianalab/pacto/v5/internal/app"
	"github.com/trianalab/pacto/v5/pkg/digest"
	"github.com/trianalab/pacto/v5/pkg/fleet"
	"github.com/trianalab/pacto/v5/pkg/impact"
	"github.com/trianalab/pacto/v5/pkg/words"
)

// printAcceptPlan prints what the record accepts, who may accept, what is
// already attached and the intent digest.
func printAcceptPlan(w io.Writer, p *app.AcceptPlan) {
	_, _ = fmt.Fprintf(w, "plan: accept for %s %s (%s)\n", p.Service, p.Version, p.Subject)
	for _, r := range p.Ranges {
		switch {
		case strings.HasSuffix(r.Field, ".ref"):
			_, _ = fmt.Fprintf(w, "  %s: %s (from %s; this bundle repository becomes declared)\n", r.Field, r.Value, r.Source)
		case r.Value != r.Proposed:
			_, _ = fmt.Fprintf(w, "  %s: %s (proposed %s from %s)\n", r.Field, r.Value, r.Proposed, r.Source)
		default:
			_, _ = fmt.Fprintf(w, "  %s: %s (from %s)\n", r.Field, r.Value, r.Source)
		}
	}
	if b := p.Break; b != nil {
		_, _ = fmt.Fprintf(w, "  break: %s %s (announcement %s, %s)\n", b.Provider, b.Version, b.Announcement, expiryText(p.Expires))
	}
	_, _ = fmt.Fprintln(w, "who may accept: "+p.WhoMayAccept)
	if p.Draft != "" {
		_, _ = fmt.Fprintf(w, "draft: %s, on behalf of %s\n", p.Draft, cmp.Or(p.OnBehalfOf, "nobody named"))
	}
	for _, a := range p.Existing {
		line := fmt.Sprintf("attached: %s by %s (%s)", a.State, a.By, a.Record)
		if a.Reason != "" {
			line += ": " + a.Reason
		}
		_, _ = fmt.Fprintln(w, line)
	}
	for _, n := range p.Notes {
		_, _ = fmt.Fprintln(w, "note: "+n)
	}
	_, _ = fmt.Fprintln(w, "intent: "+p.IntentDigest)
}

// acceptOutcome is the line saying what was written: the signed record and
// how readers judge it, or the draft and how a person accepts it.
func acceptOutcome(res *app.AcceptResult) string {
	p := res.Plan
	_, name := fleet.ParseServiceKey(fleet.ServiceKey(p.Service))
	if res.Draft != "" {
		return "draft " + res.Draft + " written for " + p.WhoMayAccept + "; a person accepts it with " + res.AcceptCLI
	}
	what := fmt.Sprintf("%s for %s %s", words.Count(len(p.Ranges), "range", "ranges"), name, p.Version)
	if len(p.Ranges) == 1 {
		what = "1 range for " + name + " " + p.Version
	}
	if b := p.Break; b != nil {
		_, provider := fleet.ParseServiceKey(fleet.ServiceKey(b.Provider))
		what = "break " + provider + " " + b.Version + " for " + name
	}
	repo, dgst, _ := strings.Cut(res.Record, "@")
	record := "record " + repo + "@" + digest.Short(dgst)
	switch res.State {
	case impact.AcceptRouted:
		return "routed: " + res.Signer.Subject + " is not the declared owner of " + name + "; the acceptance is kept and " + res.Reason + "\n" + record
	case impact.AcceptCounted:
		return "accepted " + what + ", signed by " + res.Signer.Subject + " (" + res.Signer.Issuer + ")\n" + record
	}
	return "signed " + what + " as " + res.Signer.Subject + ", but it does not count (" + res.State + "): " + res.Reason + "\n" + record
}

// expiryText says when a break expires, or that its expiry is unknown.
func expiryText(expires string) string {
	if expires == "" {
		return "expiry unknown: run pacto ci or declare expires"
	}
	return "expires " + expires
}
