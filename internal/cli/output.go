package cli

import (
	"cmp"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"slices"
	"strings"
	"time"

	"github.com/spf13/cobra"
	"github.com/trianalab/pacto/v5/internal/app"
	"github.com/trianalab/pacto/v5/internal/discover"
	"github.com/trianalab/pacto/v5/internal/pactify"
	"github.com/trianalab/pacto/v5/pkg/block"
	"github.com/trianalab/pacto/v5/pkg/contract"
	"github.com/trianalab/pacto/v5/pkg/diff"
	"github.com/trianalab/pacto/v5/pkg/doc"
	"github.com/trianalab/pacto/v5/pkg/finding"
	"github.com/trianalab/pacto/v5/pkg/fleet"
	"github.com/trianalab/pacto/v5/pkg/graph"
	"github.com/trianalab/pacto/v5/pkg/sbom"
	"github.com/trianalab/pacto/v5/pkg/validation"
	"github.com/trianalab/pacto/v5/pkg/words"
)

// outputFormats is the closed --output-format vocabulary. checkOutputFormat
// validates against it and shell completion offers it, so the two cannot drift.
var outputFormats = []string{"text", "json", "markdown"}

// checkOutputFormat rejects an unknown --output-format before the command runs.
// formatResult's default arm serves text, so without this guard a typo produced
// text output and a zero exit — a CI step asking for JSON got prose and passed.
func checkOutputFormat(format string) error {
	if slices.Contains(outputFormats, format) {
		return nil
	}
	return fmt.Errorf("unsupported output format %q: only \"text\", \"json\" and \"markdown\" are supported", format)
}

// formatResult dispatches between JSON, markdown and text output.
// When markdownFn is nil and format is "markdown", it falls back to textFn.
func formatResult(cmd *cobra.Command, format string, result any, textFn, markdownFn func() error) error {
	switch format {
	case "json":
		return printJSON(cmd, result)
	case "markdown":
		if markdownFn != nil {
			return markdownFn()
		}
		return textFn()
	default:
		return textFn()
	}
}

func printInitResult(cmd *cobra.Command, result *app.InitResult, format string) error {
	return formatResult(cmd, format, result, func() error {
		w := cmd.OutOrStdout()
		if !result.Applied {
			printInitPlan(w, result)
			return nil
		}
		revealInit(cmd, w, initLines(result))
		printInitFindings(w, result)
		return nil
	}, nil)
}

// impliedClause names, in parentheses, what a validate run implied rather than
// read on a valid contract: " (pactoVersion 2.5 from this CLI, service.name payments from
// chart/Chart.yaml:2, service.version not declared)". It is empty when the
// contract did not load or declares everything.
func impliedClause(result *app.ValidateResult) string {
	if len(result.Stages) == 0 || result.Stages[0].Name != "load" || result.Stages[0].Status != validation.StagePass {
		return ""
	}
	var parts []string
	for _, inf := range result.Inferred {
		parts = append(parts, inf.Field+" "+inf.Value+" from "+inf.Source)
	}
	if result.VersionDeclared != nil && !*result.VersionDeclared {
		parts = append(parts, "service.version not declared")
	}
	if len(parts) == 0 {
		return ""
	}
	return " (" + strings.Join(parts, ", ") + ")"
}

func printValidateResult(cmd *cobra.Command, result *app.ValidateResult, format string) error {
	return formatResult(cmd, format, result, func() error {
		w := cmd.OutOrStdout()
		clause := impliedClause(result)
		if result.Valid {
			if useColor(w) {
				_, _ = fmt.Fprintf(w, "%s %s is valid%s\n", checkGlyph(true), result.Path, clause)
			} else {
				_, _ = fmt.Fprintf(w, "%s is valid%s\n", result.Path, clause)
			}
		} else {
			if useColor(w) {
				_, _ = fmt.Fprintf(w, "%s %s is invalid\n", crossGlyph(true), result.Path)
			} else {
				_, _ = fmt.Fprintf(w, "%s is invalid\n", result.Path)
			}
		}

		width := 0
		for _, st := range result.Stages {
			width = max(width, len(st.Name))
		}
		for _, st := range result.Stages {
			_, _ = fmt.Fprintln(w, strings.TrimRight(fmt.Sprintf("%s %-*s %s", strings.ToUpper(st.Status), width, st.Name, st.Reason), " "))
			for _, e := range st.Errors {
				at := ""
				if e.Line > 0 || e.File != "" {
					at = result.Where(contract.ValidationError{Line: e.Line, Column: e.Column, File: e.File}) + ": "
				}
				_, _ = fmt.Fprintf(w, "  %sERROR [%s] %s: %s\n", at, e.Code, e.Path, e.Message)
			}
			for _, wr := range st.Warnings {
				label := "WARN "
				if finding.SeverityFor(finding.Code(wr.Code), true) == finding.SeverityInfo {
					label = "INFO "
				}
				_, _ = fmt.Fprintf(w, "  %s [%s] %s: %s\n", label, wr.Code, wr.Path, wr.Message)
			}
		}
		if cc := result.ContractCompleteness; cc != nil {
			_, _ = fmt.Fprintln(w, completenessLine(cc))
		}
		_, _ = fmt.Fprintln(w, "Next: "+result.Next)

		return nil
	}, nil)
}

// completenessLine is the one-line contract completeness of a validate run:
// "Completeness: 62% (5 of 8): missing configuration, readiness; inferred only: owner".
func completenessLine(cc *contract.ContractCompleteness) string {
	by := map[string][]string{}
	for _, s := range cc.Sections {
		by[s.State] = append(by[s.State], s.Section)
	}
	// ponytail: owner, summary and domain always apply, so a local contract always has a Percent.
	line := fmt.Sprintf("Completeness: %d%% (%d of %d)", *cc.Percent, cc.Declared, cc.Applicable)
	sep := ": "
	for _, part := range []struct{ label, state string }{{"missing ", contract.CompletenessMissing}, {"inferred only: ", contract.CompletenessInferred}, {"unknown: ", contract.CompletenessUnknown}} {
		if names := by[part.state]; len(names) > 0 {
			line += sep + part.label + strings.Join(names, ", ")
			sep = "; "
		}
	}
	return line
}

func printPackResult(cmd *cobra.Command, result *app.PackResult, format string) error {
	return formatResult(cmd, format, result, func() error {
		w := cmd.OutOrStdout()
		_, _ = fmt.Fprintf(w, "%sPacked %s@%s -> %s\n", okGlyph(w), result.Name, result.Version, result.Output)
		return nil
	}, nil)
}

func printPushResult(cmd *cobra.Command, result *app.PushResult, format string) error {
	return formatResult(cmd, format, result, func() error {
		w := cmd.OutOrStdout()
		verb := "Pushed"
		if result.Unchanged {
			verb = "Already published"
		}
		_, _ = fmt.Fprintf(w, "%s%s %s@%s -> %s\n", okGlyph(w), verb, result.Name, result.Version, result.Ref)
		_, _ = fmt.Fprintf(w, "Digest: %s\n", result.Digest)
		printIndex(cmd, result.Index)
		for _, wr := range result.Warnings {
			_, _ = fmt.Fprintf(w, "  WARN  [%s] %s: %s\n", wr.Code, wr.Path, wr.Message)
		}
		return nil
	}, nil)
}

func printPullResult(cmd *cobra.Command, result *app.PullResult, format string) error {
	return formatResult(cmd, format, result, func() error {
		w := cmd.OutOrStdout()
		_, _ = fmt.Fprintf(w, "%sPulled %s@%s -> %s/\n", okGlyph(w), result.Name, result.Version, result.Output)
		return nil
	}, nil)
}

func printDiffResult(cmd *cobra.Command, result *app.DiffResult, format string) error {
	return formatResult(cmd, format, result, func() error {
		w := cmd.OutOrStdout()
		rendered := graph.RenderDiffTreeColored(result.GraphDiff, diffColors(w))
		hasSBOM := result.SBOMDiff != nil && len(result.SBOMDiff.Changes) > 0
		hasDepSBOM := hasAnyDepSBOM(result.DependencyDiffs)

		_, _ = fmt.Fprintf(w, "Classification: %s\n", colorClassification(w, result.Classification))
		_, _ = fmt.Fprintf(w, "Required bump: %s\n", result.RequiredBump)

		if !hasDiffContent(result) && rendered == "" && !hasSBOM && !hasDepSBOM {
			_, _ = fmt.Fprintln(w, "No changes detected.")
			return nil
		}

		if len(result.Changes) > 0 {
			_, _ = fmt.Fprintf(w, "Changes (%d):\n", len(result.Changes))
			for _, c := range result.Changes {
				_, _ = fmt.Fprintf(w, "  [%s] %s (%s): %s%s\n",
					c.Classification, c.Path, c.Type, c.Reason, formatChangeValues(c))
			}
		}
		for _, dd := range result.DependencyDiffs {
			_, _ = fmt.Fprintf(w, "\nDependency %s [%s] (%d):\n", dd.Name, dd.Classification, len(dd.Changes))
			for _, c := range dd.Changes {
				_, _ = fmt.Fprintf(w, "  [%s] %s (%s): %s%s\n",
					c.Classification, c.Path, c.Type, c.Reason, formatChangeValues(c))
			}
			if dd.SBOMDiff != nil && len(dd.SBOMDiff.Changes) > 0 {
				printSBOMDiff(w, dd.SBOMDiff)
			}
		}

		if rendered != "" {
			_, _ = fmt.Fprintf(w, "\nDependency graph changes:\n%s", rendered)
		}

		if hasSBOM {
			printSBOMDiff(w, result.SBOMDiff)
		}
		printDiffAdvisories(w, result.Advisories)

		return nil
	}, func() error {
		return printDiffMarkdown(cmd, result)
	})
}

// hasDiffContent reports whether the diff has changes, dependency diffs or
// advisories to print.
func hasDiffContent(r *app.DiffResult) bool {
	return len(r.Changes) > 0 || len(r.DependencyDiffs) > 0 || len(r.Advisories) > 0
}

// printDiffAdvisories prints the possible breaks on inferred interfaces,
// each with the YAML that declares the interface.
func printDiffAdvisories(w io.Writer, advisories []diff.Advisory) {
	if len(advisories) == 0 {
		return
	}
	_, _ = fmt.Fprintln(w, "\nPossible breaks (inferred, advisory):")
	for _, a := range advisories {
		_, _ = fmt.Fprintf(w, "  possible break (inferred) %s\n  declare it:\n%s", a.Summary(), indent("    ", a.Declare))
	}
}

// printDiffAdvisoriesMarkdown is printDiffAdvisories as Markdown.
func printDiffAdvisoriesMarkdown(w io.Writer, advisories []diff.Advisory) {
	if len(advisories) == 0 {
		return
	}
	_, _ = fmt.Fprintf(w, "### Possible breaks (inferred, advisory)\n\n")
	for _, a := range advisories {
		_, _ = fmt.Fprintf(w, "- possible break (inferred) `%s`\n\n```yaml\n%s```\n\n", strings.ReplaceAll(a.Summary(), "`", "'"), a.Declare)
	}
}

func printDiffMarkdown(cmd *cobra.Command, result *app.DiffResult) error {
	w := cmd.OutOrStdout()
	_, _ = fmt.Fprintf(w, "## Contract Diff\n\n**Classification:** `%s`\n\n**Required bump:** `%s`\n\n", result.Classification, result.RequiredBump)

	hasChanges := hasDiffContent(result)
	rendered := graph.RenderDiffTree(result.GraphDiff)
	hasSBOM := result.SBOMDiff != nil && len(result.SBOMDiff.Changes) > 0
	hasDepSBOM := hasAnyDepSBOM(result.DependencyDiffs)

	if !hasChanges && rendered == "" && !hasSBOM && !hasDepSBOM {
		_, _ = fmt.Fprintln(w, "No changes detected.")
		return nil
	}

	if len(result.Changes) > 0 {
		_, _ = fmt.Fprintf(w, "### Changes (%d)\n\n", len(result.Changes))
		printDiffMarkdownTable(w, result.Changes)
	}

	for _, dd := range result.DependencyDiffs {
		_, _ = fmt.Fprintf(w, "### Dependency: %s (`%s`)\n\n", dd.Name, dd.Classification)
		if len(dd.Changes) > 0 {
			printDiffMarkdownTable(w, dd.Changes)
		}
		if dd.SBOMDiff != nil && len(dd.SBOMDiff.Changes) > 0 {
			printSBOMMarkdownTable(w, dd.Name, dd.SBOMDiff)
		}
	}

	if rendered != "" {
		_, _ = fmt.Fprintf(w, "### Dependency Graph Changes\n\n```\n%s```\n", rendered)
	}

	if hasSBOM {
		_, _ = fmt.Fprintf(w, "### SBOM Changes\n\n")
		printSBOMChangeRows(w, result.SBOMDiff.Changes)
	}
	printDiffAdvisoriesMarkdown(w, result.Advisories)

	return nil
}

func printGraphResult(cmd *cobra.Command, result *app.GraphResult, format string) error {
	return formatResult(cmd, format, result, func() error {
		w := cmd.OutOrStdout()
		_, _ = fmt.Fprint(w, graph.RenderTreeColored(result, treeColors(w)))
		return nil
	}, nil)
}

// treeColors returns ANSI colorizers when color is enabled for w, else the
// zero value (plain output).
func treeColors(w io.Writer) graph.TreeColors {
	if !useColor(w) {
		return graph.TreeColors{}
	}
	ansi := func(code string) func(string) string {
		return func(s string) string { return "\033[" + code + "m" + s + "\033[0m" }
	}
	return graph.TreeColors{
		Name:    ansi("1"),  // bold
		Version: ansi("36"), // cyan
		Marker:  ansi("2"),  // dim
		Error:   ansi("31"), // red
		Warn:    ansi("33"), // yellow
	}
}

// diffColors returns ANSI colorizers for diff trees when color is enabled for w.
func diffColors(w io.Writer) graph.DiffColors {
	if !useColor(w) {
		return graph.DiffColors{}
	}
	ansi := func(code string) func(string) string {
		return func(s string) string { return "\033[" + code + "m" + s + "\033[0m" }
	}
	return graph.DiffColors{Added: ansi("32"), Removed: ansi("31"), Changed: ansi("33")}
}

// colorClassification colors the diff classification string; passthrough off-TTY.
func colorClassification(w io.Writer, s string) string {
	if !useColor(w) {
		return s
	}
	switch s {
	case "BREAKING":
		return crossGlyph(true) + " \033[31m" + s + "\033[0m"
	case "NON_BREAKING":
		return checkGlyph(true) + " \033[32m" + s + "\033[0m"
	case "POTENTIAL_BREAKING":
		return "\033[33m" + s + "\033[0m"
	default:
		return s
	}
}

// interfaceDetails is the ", visibility, lifecycle" tail of an explained
// interface, leaving out what is not set.
func interfaceDetails(iface app.ExplainInterface) string {
	var s string
	if iface.Port != 0 {
		s += fmt.Sprintf(", port %d", iface.Port)
	}
	if iface.Visibility != "" {
		s += ", " + iface.Visibility
	}
	if iface.Lifecycle != nil {
		s += ", " + iface.Lifecycle.String()
	}
	if iface.CompatibilityEpoch != 0 {
		s += fmt.Sprintf(", compatibility epoch %d", iface.CompatibilityEpoch)
	}
	return s
}

// printExplainInterfaces lists each interface, with the guarantees it offers
// on a line of its own.
func printExplainInterfaces(w io.Writer, ifaces []app.ExplainInterface) {
	if len(ifaces) == 0 {
		return
	}
	_, _ = fmt.Fprintf(w, "\nInterfaces (%d):\n", len(ifaces))
	for _, iface := range ifaces {
		_, _ = fmt.Fprintf(w, "  - %s (%s: %s%s)\n", iface.Name, iface.Type, iface.Ref, interfaceDetails(iface))
		if g := iface.Guarantees; g != nil && g.Text(false) != "" {
			_, _ = fmt.Fprintf(w, "      guarantees: %s\n", g.Text(false))
		}
	}
}

// printExplainBreaks lists each announced break: its consumers, reason and
// expiry.
func printExplainBreaks(w io.Writer, breaks []contract.Break) {
	if len(breaks) == 0 {
		return
	}
	_, _ = fmt.Fprintf(w, "\nBreaks (%d):\n", len(breaks))
	for _, b := range breaks {
		expires := ""
		if b.Expires != "" {
			expires = ", expires " + b.Expires
		}
		_, _ = fmt.Fprintf(w, "  - %s: %s%s\n", strings.Join(b.Consumers, ", "), b.Reason, expires)
	}
}

// printExplainDependencies lists each dependency and, as declared, what it
// requires of each provider interface.
func printExplainDependencies(w io.Writer, deps []app.ExplainDependency) {
	if len(deps) == 0 {
		return
	}
	_, _ = fmt.Fprintf(w, "\nDependencies (%d):\n", len(deps))
	for _, dep := range deps {
		req := "optional"
		if dep.Required {
			req = "required"
		}
		switch {
		case dep.Ref != "":
			_, _ = fmt.Fprintf(w, "  - %s: %s (%s, %s)\n", dep.Name, dep.Ref, contract.RangeLabel(dep.Compatibility), req)
		case dep.External:
			_, _ = fmt.Fprintf(w, "  - %s: external, version %s (cannot be checked, %s)\n", dep.Name, dep.Version, req)
		default:
			_, _ = fmt.Fprintf(w, "  - %s: by name, compatibility %s (%s)\n", dep.Name, contract.RangeLabel(dep.Compatibility), req)
		}
		for _, r := range dep.Requires {
			_, _ = fmt.Fprintf(w, "      requires from %s\n", r)
		}
	}
}

// printExplainConfigurations lists each configuration with its inline values
// and its effective values in each environment.
func printExplainConfigurations(w io.Writer, configs []app.ExplainConfiguration) {
	if len(configs) == 0 {
		return
	}
	_, _ = fmt.Fprintf(w, "\nConfigurations (%d):\n", len(configs))
	for _, c := range configs {
		_, _ = fmt.Fprintf(w, "  - %s\n", c.Summary())
		for _, line := range c.ValueLines() {
			_, _ = fmt.Fprintf(w, "      %s\n", line)
		}
	}
}

// printEnvironments lists each environment with its file and declared
// fields, when there are any, marking one expired at or before asOf (a zero
// asOf marks none). The text names no time, so it stays deterministic.
func printEnvironments(w io.Writer, envs []contract.Environment, asOf time.Time) {
	if len(envs) == 0 {
		return
	}
	_, _ = fmt.Fprintf(w, "\nEnvironments (%d):\n", len(envs))
	for _, env := range envs {
		expired := ""
		if env.ExpiredAt(asOf) {
			expired = ", expired"
		}
		_, _ = fmt.Fprintf(w, "  - %s%s\n", env.Summary(), expired)
	}
}

// printEnvironmentDifferences lists each configuration value the compared
// environments disagree on, one environment per line so many environments
// never make one long line, or why they could not be compared.
func printEnvironmentDifferences(w io.Writer, result *app.ExplainResult) {
	if result.EnvironmentDifferencesError != "" {
		_, _ = fmt.Fprintf(w, "\nDifferences between environments: %s\n", result.EnvironmentDifferencesError)
		return
	}
	if len(result.ComparedEnvironments) == 0 {
		return
	}
	_, _ = fmt.Fprintf(w, "\nDifferences between %s (%d):\n", strings.Join(result.ComparedEnvironments, ", "), len(result.EnvironmentDifferences))
	if len(result.EnvironmentDifferences) == 0 {
		_, _ = fmt.Fprintln(w, "  no differences")
	}
	for _, d := range result.EnvironmentDifferences {
		at := d.Configuration
		if d.Path != "" {
			at += "." + d.Path
		}
		_, _ = fmt.Fprintf(w, "  %s\n", at)
		width := 0
		for _, env := range result.ComparedEnvironments {
			width = max(width, len(env))
		}
		for _, env := range result.ComparedEnvironments {
			value := "not set"
			if v, ok := d.Values[env]; ok {
				b, _ := json.Marshal(v) // values decoded from YAML always marshal
				value = string(b)
			}
			_, _ = fmt.Fprintf(w, "    %-*s  %s\n", width, env, value)
		}
	}
}

func printExplainResult(cmd *cobra.Command, result *app.ExplainResult, format string) error {
	return formatResult(cmd, format, result, func() error {
		w := cmd.OutOrStdout()
		if result.Version == "" {
			_, _ = fmt.Fprintf(w, "Service: %s (version not declared)\n", result.Name)
		} else {
			_, _ = fmt.Fprintf(w, "Service: %s@%s\n", result.Name, result.Version)
		}
		if !result.Owner.IsEmpty() {
			_, _ = fmt.Fprintf(w, "Owner: %s\n", result.Owner.DisplayString())
		}
		if result.Domain != "" {
			_, _ = fmt.Fprintf(w, "Domain: %s\n", result.Domain)
		}
		if result.Offering != "" {
			_, _ = fmt.Fprintf(w, "Offering: %s\n", result.Offering)
		}
		if result.Summary != "" {
			_, _ = fmt.Fprintf(w, "Summary: %s\n", result.Summary)
		}
		if result.Lifecycle != nil {
			_, _ = fmt.Fprintf(w, "Lifecycle: %s\n", result.Lifecycle)
		}
		printExplainGoldenPath(w, result.Template, result.Origin)
		_, _ = fmt.Fprintf(w, "Pacto Version: %s\n", result.PactoVersion)

		if result.Workload != "" {
			_, _ = fmt.Fprintf(w, "\nWorkload: %s\n", result.Workload)
		}

		if result.State != nil {
			_, _ = fmt.Fprintf(w, "\nState:\n")
			_, _ = fmt.Fprintf(w, "  Type: %s\n", result.State.Type)
			_, _ = fmt.Fprintf(w, "  Persistence: %s/%s\n", result.State.Scope, result.State.Durability)
			_, _ = fmt.Fprintf(w, "  Data Criticality: %s\n", result.State.DataCriticality)
		}

		if len(result.Capabilities) > 0 {
			_, _ = fmt.Fprintf(w, "\nCapabilities (%d):\n", len(result.Capabilities))
			for _, cap := range result.Capabilities {
				if cap.Ref != "" {
					_, _ = fmt.Fprintf(w, "  - %s: %s\n", cap.Type, cap.Ref)
				} else {
					_, _ = fmt.Fprintf(w, "  - %s\n", cap.Type)
				}
			}
		}

		printExplainInterfaces(w, result.Interfaces)
		printExplainBreaks(w, result.Breaks)
		printExplainDependencies(w, result.Dependencies)
		printExplainConfigurations(w, result.Configurations)

		asOf, _ := time.Parse(time.RFC3339, result.AsOf) // zero when absent: nothing reads expired
		printEnvironments(w, result.Environments, asOf)
		printEnvironmentDifferences(w, result)

		if result.Readiness != nil {
			printReadiness(w, result.Readiness)
		}
		printExplainInferred(w, result)

		return nil
	}, nil)
}

// printExplainInferred prints what the inferred record holds, apart from the
// declared contract: one line per field with its source, then the YAML that
// would declare them, each top-level key once, and the configuration keys as
// one JSON object for the configuration schema's properties.
func printExplainInferred(w io.Writer, result *app.ExplainResult) {
	defer printDiscoveryFindings(w, result)
	defer printExplainDeclaration(w, result) // a declaration with no field still says who declared it
	if !result.InferredUnreadable && len(result.Inferred) == 0 {
		return
	}
	_, _ = fmt.Fprintln(w, "\nInferred (not part of the contract):")
	if result.InferredUnreadable {
		_, _ = fmt.Fprintln(w, "  Pacto could not read the inferred record")
		return
	}
	printExplainExternals(w, result)
	var heads []string
	bodies := map[string]string{}
	var config []string
	for _, f := range result.Inferred {
		line := explainInferredLine(f)
		if strings.HasPrefix(f.Field, "configuration.") {
			config = append(config, f.Declare)
			if strings.HasSuffix(f.Value, "writeOnly") {
				line += " (value not read)"
			}
		} else if f.Declare != "" {
			head, body, _ := strings.Cut(f.Declare, "\n")
			if _, seen := bodies[head]; !seen {
				heads = append(heads, head)
			}
			bodies[head] += body
		}
		if f.External == nil { // the summary above lists it
			_, _ = fmt.Fprintln(w, line)
		}
	}
	if len(heads) > 0 {
		_, _ = fmt.Fprintln(w, "\nTo declare in pacto.yaml:")
		for _, head := range heads {
			_, _ = fmt.Fprint(w, indent("  ", head+"\n"+bodies[head]))
		}
	}
	if len(config) > 0 {
		_, _ = fmt.Fprintln(w, "\nTo declare in the configuration schema, under properties:")
		_, _ = fmt.Fprintf(w, "  {%s}\n", strings.Join(config, ", "))
	}
}

// declarationFrom is what a declaration was inferred from as explain
// words it: the workload, external <identity>, offering <producer>/<service>
// or a folder.
func declarationFrom(inferredFrom string) string {
	if id, ok := contract.InferredFromExternal(inferredFrom); ok {
		return "external " + id
	}
	return cmp.Or(inferredFromText(inferredFrom), "a folder")
}

// printExplainDeclaration prints who the record says declared the service,
// or for a draft who proposed it and what it requests, and how completely
// the cluster was read. Explain checks no signature, so it says the signer
// is unchecked.
func printExplainDeclaration(w io.Writer, result *app.ExplainResult) {
	switch d := result.Declaration; {
	case d == nil:
	case d.State == contract.DeclarationDraft:
		from, accept := declarationFrom(d.InferredFrom), "pacto block plan service --start workload:"+result.Name
		if _, _, _, ok := contract.InferredFromOffering(d.InferredFrom); ok {
			accept = "pacto block plan offering/" + result.Name + " --start inferred:<ref>"
		}
		if id, ok := contract.InferredFromExternal(d.InferredFrom); ok {
			accept = "pacto block plan service --start external:" + id
			if result.Name != fleet.ExternalKey(id).ServiceName() {
				accept = "pacto block plan service/" + result.Name + " --start external:" + id
			}
		}
		_, _ = fmt.Fprintf(w, "\nDraft by %s for %s (asserted) from %s, awaiting a person: accept it with %s --from-draft <tag>; %s\n",
			cmp.Or(d.Asker.Subject, "nobody (unsigned)"), cmp.Or(d.OnBehalfOf, "nobody named"), from, accept, app.DeclarationSignerNote)
		for _, r := range d.Requested {
			_, _ = fmt.Fprintf(w, "  requests %s %s\n", r.Field, r.Range)
		}
	default:
		_, _ = fmt.Fprintf(w, "\nDeclared by %s (%s) from %s; %s\n", d.Asker.Subject, d.Asker.Issuer, declarationFrom(d.InferredFrom), app.DeclarationSignerNote)
	}
	if d := result.Declaration; d != nil && d.Repository != nil {
		_, _ = fmt.Fprintf(w, "Repository (the record claims): %s\n", app.RepositoryText(d.Repository))
	}
	if n := len(result.InferredCoverage); n > 0 {
		k := 0
		for _, c := range result.InferredCoverage {
			if c.State == contract.CoverageComplete {
				k++
			}
		}
		_, _ = fmt.Fprintf(w, "Cluster read: %d of %s complete\n", k, words.Count(n, "source", "sources"))
	}
	if h := result.InferredHidden; h != nil {
		_, _ = fmt.Fprintf(w, "Hidden from the cluster read: %s, %s\n", words.Count(h.Services, "service", "services"), words.Count(h.Callers, "caller", "callers"))
	}
}

// explainInferredLine is the line explain prints for the inferred field f.
func explainInferredLine(f contract.Inferred) string {
	line := fmt.Sprintf("  %s  inferred  %s  from %s", f.Field, f.Value, explainSource(f.Source))
	if f.AsOf != "" {
		line += " (read from the cluster " + f.AsOf
		if f.Completeness == contract.CoveragePartial {
			line += ", partial"
		}
		line += ")"
	}
	if f.Proposed != "" {
		line += "; proposed " + f.Proposed
	}
	if f.Class == contract.InferredClassOwnerFile {
		line += "; read from an owner file, not verified"
	}
	if f.Confidence == contract.ConfidencePossible {
		line += "; possible (a naming convention)"
	}
	if len(f.Outranks) > 0 {
		line += "; outranks " + strings.Join(mapStrings(f.Outranks, explainSource), ", ")
	}
	return line
}

// printExplainExternals prints the plan line for the external dependencies
// the inferred record holds, when it holds any, one line per dependency
// under it.
func printExplainExternals(w io.Writer, result *app.ExplainResult) {
	if !slices.ContainsFunc(result.Inferred, func(f contract.Inferred) bool { return f.External != nil }) {
		return
	}
	summary := pactify.ExternalSummary(result.Inferred, discover.ExternalUnread(result.InferredFindings, result.InferredFindingsDropped))
	_, _ = fmt.Fprintf(w, "  %s\n", summary[0])
	for _, l := range summary[1:] {
		_, _ = fmt.Fprintf(w, "    %s\n", l)
	}
}

// explainSource is source as explain prints it: a file read from the
// repository outside the bundle is named as such.
func explainSource(source string) string {
	if rel, ok := strings.CutPrefix(source, "repository:"); ok {
		return rel + " (repository file, not in the bundle)"
	}
	return source
}

func mapStrings(in []string, f func(string) string) []string {
	out := make([]string, len(in))
	for i, s := range in {
		out[i] = f(s)
	}
	return out
}

// printDiscoveryFindings prints what discovery could not read or choose in
// the folder, in the record's order: a truncation first. A message that does
// not name its source (a chart dependency) is prefixed with it.
func printDiscoveryFindings(w io.Writer, result *app.ExplainResult) {
	if len(result.InferredFindings) == 0 {
		return
	}
	_, _ = fmt.Fprintln(w, "\nDiscovery findings:")
	for _, f := range result.InferredFindings {
		msg := f.Message
		if f.Source != "." && !strings.Contains(msg, f.Source) {
			msg = explainSource(f.Source) + "  " + msg
		}
		_, _ = fmt.Fprintf(w, "  %s  %s\n", f.Code, msg)
	}
	if result.InferredFindingsDropped > 0 {
		_, _ = fmt.Fprintf(w, "  and %d more\n", result.InferredFindingsDropped)
	}
}

// indent prefixes every line of text with prefix.
func indent(prefix, text string) string {
	return prefix + strings.ReplaceAll(strings.TrimSuffix(text, "\n"), "\n", "\n"+prefix) + "\n"
}

// printExplainGoldenPath prints the golden path marker and the declared
// origin of a 2.4 contract.
func printExplainGoldenPath(w io.Writer, t *contract.Template, o *contract.Origin) {
	if t != nil {
		line := "Golden path"
		if len(t.Plugins) > 0 {
			names := make([]string, 0, len(t.Plugins))
			for _, p := range t.Plugins {
				names = append(names, p.Name)
			}
			line += ": plugins " + strings.Join(names, ", ")
		}
		_, _ = fmt.Fprintln(w, line)
	}
	if o != nil {
		_, _ = fmt.Fprintf(w, "Created from: %s (%s), declared\n", o.Ref, o.Digest)
	}
}

// printReadiness renders the readiness summary, per-check table and revision
// history for the text output of `pacto explain`.
func printReadiness(w io.Writer, r *app.ExplainReadiness) {
	gate := "PASS"
	if !r.Passing {
		gate = "FAIL"
	}
	_, _ = fmt.Fprintf(w, "\nReadiness:\n")
	_, _ = fmt.Fprintf(w, "  Score: %d\n", r.Score)
	_, _ = fmt.Fprintf(w, "  Gate: %s (score %d / minScore %d)\n", gate, r.Score, r.MinScore)
	_, _ = fmt.Fprintf(w, "  Earned Weight: %d\n", r.EarnedWeight)
	_, _ = fmt.Fprintf(w, "  Total Weight: %d\n", r.TotalWeight)
	if r.Expired {
		_, _ = fmt.Fprintf(w, "  Expires: %s (EXPIRED)\n", r.Expires)
	} else if r.DaysRemaining != nil {
		_, _ = fmt.Fprintf(w, "  Expires: %s (%s remaining)\n", r.Expires, words.Count(*r.DaysRemaining, "day", "days"))
	} else {
		_, _ = fmt.Fprintf(w, "  Expires: %s\n", r.Expires)
	}
	_, _ = fmt.Fprintf(w, "  Status: %d done, %d partial, %d not-done, %d deferred\n",
		r.DoneCount, r.PartialCount, r.NotDoneCount, r.DeferredCount)

	_, _ = fmt.Fprintf(w, "\n  Checks:\n")
	for _, ch := range r.Checks {
		category := ch.Category
		if category == "" {
			category = "—"
		}
		line := fmt.Sprintf("    - %-16s %-14s %-9s weight=%d earned=%d",
			ch.ID, category, ch.Status, ch.Weight, ch.EarnedWeight)
		if ch.Excluded {
			line += " (excluded)"
		}
		if ch.Evidence != "" {
			line += " evidence=" + ch.Evidence
		}
		_, _ = fmt.Fprintln(w, line)
	}

	if len(r.Revisions) > 0 {
		_, _ = fmt.Fprintf(w, "\n  Revision History:\n")
		for _, rev := range r.Revisions {
			_, _ = fmt.Fprintf(w, "    - %s  v%s  %s: %s\n", rev.Date, rev.Version, rev.Author, rev.Description)
		}
	}
}

func printGenerateResult(cmd *cobra.Command, result *app.GenerateResult, format string) error {
	return formatResult(cmd, format, result, func() error {
		w := cmd.OutOrStdout()
		_, _ = fmt.Fprintf(w, "Generated %d file(s) using %s\n", result.FilesCount, result.Plugin)
		_, _ = fmt.Fprintf(w, "Output: %s/\n", result.OutputDir)
		if result.Message != "" {
			_, _ = fmt.Fprintf(w, "Message: %s\n", result.Message)
		}
		return nil
	}, nil)
}

func printDocResult(cmd *cobra.Command, result *app.DocResult, format string) error {
	return formatResult(cmd, format, result, func() error {
		_, _ = fmt.Fprint(cmd.OutOrStdout(), result.Markdown)
		if result.Path != "" {
			_, _ = fmt.Fprintf(cmd.ErrOrStderr(), "Wrote %s\n", result.Path)
		}
		return nil
	}, nil)
}

func printSBOMDiff(w io.Writer, result *sbom.Result) {
	_, _ = fmt.Fprintf(w, "\nSBOM changes (%d):\n", len(result.Changes))
	for _, c := range result.Changes {
		switch c.Type {
		case sbom.PackageAdded:
			_, _ = fmt.Fprintf(w, "  + %s@%s\n", c.Package, c.NewValue)
		case sbom.PackageRemoved:
			_, _ = fmt.Fprintf(w, "  - %s@%s\n", c.Package, c.OldValue)
		case sbom.PackageModified:
			_, _ = fmt.Fprintf(w, "  ~ %s %s: %s -> %s\n", c.Package, c.Field, c.OldValue, c.NewValue)
		}
	}
}

func printDiffMarkdownTable(w io.Writer, changes []diff.Change) {
	_, _ = fmt.Fprintln(w, "| Classification | Path | Type | Reason | Old | New |")
	_, _ = fmt.Fprintln(w, "|---|---|---|---|---|---|")
	for _, c := range changes {
		_, _ = fmt.Fprintf(w, "| %s | `%s` | %s | %s | %s | %s |\n",
			c.Classification, doc.EscapeMarkdownCell(c.Path), c.Type, doc.EscapeMarkdownCell(c.Reason),
			formatMDValue(c.OldValue), formatMDValue(c.NewValue))
	}
	_, _ = fmt.Fprintln(w)
}

func formatMDValue(v any) string {
	if v == nil {
		return ""
	}
	return "`" + doc.EscapeMarkdownCell(fmt.Sprintf("%v", v)) + "`"
}

func formatChangeValues(c diff.Change) string {
	switch c.Type {
	case diff.Modified:
		if c.OldValue != nil && c.NewValue != nil {
			return fmt.Sprintf(" [%v -> %v]", c.OldValue, c.NewValue)
		}
	case diff.Added:
		if c.NewValue != nil {
			return fmt.Sprintf(" [+ %v]", c.NewValue)
		}
	case diff.Removed:
		if c.OldValue != nil {
			return fmt.Sprintf(" [- %v]", c.OldValue)
		}
	}
	return ""
}

func nonEmpty(s string) any {
	if s == "" {
		return nil
	}
	return s
}

func hasAnyDepSBOM(deps []app.DependencyDiff) bool {
	for _, dd := range deps {
		if dd.SBOMDiff != nil && len(dd.SBOMDiff.Changes) > 0 {
			return true
		}
	}
	return false
}

func printSBOMMarkdownTable(w io.Writer, name string, result *sbom.Result) {
	_, _ = fmt.Fprintf(w, "#### SBOM Changes: %s\n\n", name)
	printSBOMChangeRows(w, result.Changes)
}

// printSBOMChangeRows renders the shared SBOM markdown table (header + rows).
func printSBOMChangeRows(w io.Writer, changes []sbom.Change) {
	_, _ = fmt.Fprintln(w, "| Package | Type | Field | Old | New |")
	_, _ = fmt.Fprintln(w, "|---|---|---|---|---|")
	for _, c := range changes {
		_, _ = fmt.Fprintf(w, "| `%s` | %s | %s | %s | %s |\n",
			doc.EscapeMarkdownCell(c.Package), c.Type, doc.EscapeMarkdownCell(c.Field),
			formatMDValue(nonEmpty(c.OldValue)), formatMDValue(nonEmpty(c.NewValue)))
	}
	_, _ = fmt.Fprintln(w)
}

func printLockResult(cmd *cobra.Command, r *app.LockResult, format string) error {
	return formatResult(cmd, format, r, func() error {
		w := cmd.OutOrStdout()
		if r.UpToDate {
			_, _ = fmt.Fprintf(w, "%spacto.lock is up to date (%s, %s)\n", okGlyph(w), words.Count(r.Dependencies, "dependency", "dependencies"), words.Count(r.References, "reference", "references"))
			return nil
		}
		_, _ = fmt.Fprintf(w, "%swrote %s (%s, %s)\n", okGlyph(w), r.Path, words.Count(r.Dependencies, "dependency", "dependencies"), words.Count(r.References, "reference", "references"))
		return nil
	}, nil)
}

// planOutUsage is --out on every command that plans: one idiom saves a
// plan (product review #706, M1).
const planOutUsage = "write the plan as JSON to this file, as --output-format json prints it, and print it as text"

// addPlanOut registers --out on a command that plans.
func addPlanOut(cmd *cobra.Command) {
	cmd.Flags().String("out", "", planOutUsage)
}

// emitPlan is the one ending of every command addPlanOut covers: it
// writes plan to the --out file, when there is one, and in text prints the
// plan's field-level changes before its summary (product review #706, M1).
// JSON and markdown (a PR comment) stay the document alone.
func emitPlan(cmd *cobra.Command, format string, plan any, changes []block.FieldChange) error {
	if format == "text" {
		printPlanChanges(cmd.OutOrStdout(), changes)
	}
	return savePlan(cmd, plan)
}

// savePlan writes plan to the --out file, when there is one.
func savePlan(cmd *cobra.Command, plan any) error {
	file, _ := cmd.Flags().GetString("out")
	if file == "" {
		return nil
	}
	raw, err := json.MarshalIndent(plan, "", "  ")
	if err == nil {
		err = os.WriteFile(file, append(raw, '\n'), 0o644)
	}
	if err == nil {
		_, _ = fmt.Fprintf(cmd.ErrOrStderr(), "wrote %s\n", file)
	}
	return err
}

// printPlanChanges is the one printer of what a plan changes: a changes: line
// per field (printFieldChange), "changes: none" when nothing does.
func printPlanChanges(w io.Writer, changes []block.FieldChange) {
	if len(changes) == 0 {
		_, _ = fmt.Fprintln(w, "changes: none")
	}
	for _, f := range changes {
		printFieldChange(w, f)
	}
}

// versionChange is the change of one versioned thing from was to now, none
// when they are the same.
func versionChange(key, was, now string) []block.FieldChange {
	if was == now {
		return nil
	}
	return block.FieldChangesOf(map[string]any{key: was}, map[string]any{key: now})
}

func printJSON(cmd *cobra.Command, v any) error {
	enc := json.NewEncoder(cmd.OutOrStdout())
	enc.SetIndent("", "  ")
	return enc.Encode(v)
}
