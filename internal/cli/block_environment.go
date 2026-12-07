package cli

import (
	"cmp"
	"fmt"
	"io"
	"strings"

	"github.com/trianalab/pacto/v4/internal/app"
	"github.com/trianalab/pacto/v4/pkg/delivery"
)

// environmentActions name what an environment change does, as the plan
// prints it.
var environmentActions = map[string]string{delivery.ProvisionCreate: "provision", delivery.ProvisionUpdate: "update", delivery.ProvisionDelete: "retire"}

// printPlanEnvironment prints an environment plan as aligned lines: a
// refused plan prints each refusal and its next step; otherwise the
// operation, who declared it, what it produces, the target, the baseline
// the offering installs, the join, the gates, who approves and the expiry.
func printPlanEnvironment(w io.Writer, ep *app.EnvironmentPlan) {
	line := func(k, v string) { _, _ = fmt.Fprintf(w, "%-11s %s\n", k, v) }
	if refusals := ep.Refusals; len(refusals) > 0 {
		for _, r := range refusals {
			line("refused", string(r.Code)+": "+r.Message)
			line("next", r.CLI)
		}
		return
	}
	p := ep.Plan.Provision
	if p == nil || len(p.Changes) == 0 {
		line("operation", "none: environment "+ep.Name+" is as declared")
		printEnvironmentGates(line, ep)
		return
	}
	c := p.Changes[0]
	line("operation", environmentActions[c.Action]+" Environment "+ep.Name+" (offering "+offeringLabel(ep, c)+")")
	if o := ep.Owner; o != nil {
		by := "the installation ladder"
		if o.Service != nil {
			by = o.Service.Name + " " + o.Version
		}
		line("declared", "by "+by+" (lifetime "+cmp.Or(o.Lifetime, "not declared")+", owner "+cmp.Or(o.Owner, "not declared")+")")
	}
	line("produces", "cluster "+ep.Name+"  identity: kubeconfig secret "+delivery.EnvironmentNamespaceOf(ep.Name)+"/"+ep.Name+"-kubeconfig + OIDC issuer")
	if ep.Target != "" {
		line("target", ep.Target)
	}
	if ep.Offering != nil && ep.Offering.Service.Summary != "" {
		line("baseline", ep.Offering.Service.Summary)
	}
	if c.Action != delivery.ProvisionDelete && ep.Offering != nil {
		line("join", "automatic when ready, linked to Environment "+ep.Name+" and offering revision "+ep.Offering.Service.Version)
	}
	printEnvironmentGates(line, ep)
	if o := ep.Owner; o != nil && o.Expires != "" {
		line("expires", o.Expires+", then retired (stateful resources: deletionPolicy "+c.DeletionPolicy+")")
	}
	if ep.WhatIf {
		line("what-if", "these values differ from the declaration, so the plan has no intent: declare them with pacto_edit add_environments (or edit environments[] in pacto.yaml) and publish")
	}
}

// printEnvironmentGates prints the gates and who approves.
func printEnvironmentGates(line func(k, v string), ep *app.EnvironmentPlan) {
	gates := make([]string, len(ep.Plan.Verdicts))
	for i, v := range ep.Plan.Verdicts {
		gates[i] = v.Gate + " " + string(v.Result)
	}
	line("gates", strings.Join(gates, "; "))
	switch {
	case ep.Plan.Floor.Human:
		line("approval", "a person: "+strings.Join(ep.Reasons, "; "))
	case ep.Owner != nil:
		line("approval", "none ("+cmp.Or(ep.Owner.Lifetime, "lifetime not declared")+", non-production)")
	}
}

// offeringLabel is the offering a change renders as <slug>@<version> and
// its short digest.
func offeringLabel(ep *app.EnvironmentPlan, c delivery.ProvisionChange) string {
	label := c.Offering
	if ep.Offering != nil {
		label += "@" + ep.Offering.Service.Version
	}
	if d := c.OfferingDigest; d != "" {
		label += " " + d[:min(len(d), 11)] + "..."
	}
	return label
}
