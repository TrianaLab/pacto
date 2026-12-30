package ci

import (
	"cmp"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"path"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/trianalab/pacto/v5/internal/mdsafe"
	"github.com/trianalab/pacto/v5/pkg/impact"
	"github.com/trianalab/pacto/v5/pkg/words"
)

// CommentMarker starts the sticky pull request comment, so a later run finds
// and updates it.
const CommentMarker = "<!-- pacto-ci -->"

// MaxCommentBody bounds a comment body below GitHub's 65 536 limit.
const MaxCommentBody = 65000

// truncatedNote ends a body that dropped detail sections to fit.
const truncatedNote = "Truncated: the plan artifact holds every row"

// The comment modes: auto posts nothing when there is nothing to say and one
// line when all is clear, always posts the full comment, off posts nothing.
const (
	CommentAuto   = "auto"
	CommentAlways = "always"
	CommentOff    = "off"
)

// CommentModes are the modes in the order the flag lists them.
var CommentModes = []string{CommentAuto, CommentAlways, CommentOff}

// CommentOptions are what the comment links to and how much it says: the
// dashboard base URL, the CI run that holds the plan artifact, the commit
// checked and the mode. AuditLog says the dashboard serves the Audit log, so
// the comment links it.
type CommentOptions struct {
	DashboardURL, RunURL, Commit, Mode string
	AuditLog                           bool
}

// AuditLogRoute is the dashboard route of the Audit log.
const AuditLogRoute = "#/audit"

// AuditLogServed reports whether the dashboard at dashboardURL says, in
// its capabilities, that it serves the Audit log. Anything else (no URL, a
// dashboard the run cannot reach or that needs a sign-in, an answer
// without the capability) is false, so the comment never links a route
// the dashboard does not have.
// ponytail: the capability key arrives with the dashboard's Audit log view (#600); until then every answer reads false.
func AuditLogServed(ctx context.Context, c *http.Client, dashboardURL string) bool {
	d := linkURL(dashboardURL)
	if d == "" {
		return false
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, strings.TrimSuffix(d, "/")+"/api/capabilities", nil)
	if err != nil {
		return false
	}
	resp, err := c.Do(req)
	if err != nil {
		return false
	}
	defer func() { _ = resp.Body.Close() }()
	var caps struct {
		AuditLog bool `json:"auditLog"`
	}
	return resp.StatusCode == http.StatusOK && json.NewDecoder(io.LimitReader(resp.Body, 1<<20)).Decode(&caps) == nil && caps.AuditLog
}

// Comment is what a pull request shows for a plan: Body to post (when
// Quiet, only over an earlier comment, and empty in off mode), Summary the
// full comment for the check run and the step summary, Annotations for the
// check run and Inline the review comments on the changed pacto.yaml lines.
type Comment struct {
	Body        string
	Summary     string
	Quiet       bool
	Annotations []Annotation
	Inline      []Inline
}

// Annotation is one check-run annotation: Level is notice, warning or
// failure.
type Annotation struct {
	Path    string
	Line    int
	EndLine int
	Level   string
	Title   string
	Message string
}

// Inline is one review comment on lines Line to EndLine of Path: Body is
// the rendered comment, Code and Replace the suggestion it carries.
type Inline struct {
	Path    string
	Line    int
	EndLine int
	Code    string
	Replace string
	Body    string
}

// The verdicts of a comment, worst first.
const (
	verdictRefused   = "refused"
	verdictBreaks    = "breaks"
	verdictUnknown   = "unknown"
	verdictSafe      = "safe"
	verdictUnchanged = "unchanged"
)

// RenderComment renders the pull request comment for p from the plan alone.
// Every text a pull request can shape is a code span or a reduced mermaid
// label; the body fits MaxCommentBody.
func RenderComment(p *Plan, o CommentOptions) Comment {
	v, n := planVerdict(p)
	shown := shownRows(p)
	full := renderFull(p, o, v, n, shown)
	c := Comment{Body: full, Summary: full, Annotations: annotations(p), Inline: inlines(p)}
	switch o.Mode {
	case CommentOff:
		c.Body, c.Quiet = "", true
	case CommentAlways:
	default:
		if line, quiet, ok := oneLine(p, o, v, shown); ok {
			c.Body, c.Quiet = CommentMarker+"\n"+line+"\n", quiet
		}
	}
	return c
}

// planVerdict is the plan's one verdict and the count its heading names.
func planVerdict(p *Plan) (string, int) {
	switch {
	case p.Refused != "" || slices.ContainsFunc(p.Rows, func(r Row) bool { return r.State == StateRefused }):
		return verdictRefused, 0
	case slices.ContainsFunc(p.Rows, func(r Row) bool { return r.Impact.Gate == impact.GateBlocked }):
		return verdictBreaks, len(brokenConsumers(p))
	case unverified(p):
		return verdictUnknown, countRows(p, func(r Row) bool { return r.Impact.Gate == impact.GateUnverified }) + p.Unreadable
	case slices.ContainsFunc(p.Rows, changedRow):
		return verdictSafe, len(p.Rows)
	}
	return verdictUnchanged, len(p.Rows)
}

// unverified reports whether anything in p is unknown: an unverified row,
// an unreadable folder, an unverified gate or a partial snapshot. Unknown is
// never read as safe.
func unverified(p *Plan) bool {
	return p.Gate == impact.GateUnverified || p.Unreadable > 0 || p.Snapshot.Completeness == "partial" ||
		slices.ContainsFunc(p.Rows, func(r Row) bool { return r.Impact.Gate == impact.GateUnverified })
}

// brokenConsumers are the distinct consumers a row's change breaks.
func brokenConsumers(p *Plan) []string {
	var out []string
	for _, r := range p.Rows {
		for _, c := range r.Consumers {
			if c.Verdict == VerdictBreaks && !slices.Contains(out, c.Service) {
				out = append(out, c.Service)
			}
		}
	}
	return out
}

// countRows counts the rows f holds for.
func countRows(p *Plan, f func(Row) bool) int {
	n := 0
	for _, r := range p.Rows {
		if f(r) {
			n++
		}
	}
	return n
}

// changedRow reports whether r's contract changed.
func changedRow(r Row) bool { return r.Changed == "yes" }

// shownRows are the rows with something to say: changed, refused, failed,
// not clear, carrying refusals or behind their golden path.
func shownRows(p *Plan) []Row {
	var out []Row
	for _, r := range p.Rows {
		if changedRow(r) || r.Impact.Gate != impact.GateClear || len(r.Refusals) > 0 || r.Behind != nil || (r.State != "" && r.State != StatePublished && r.State != StateUnchanged) {
			out = append(out, r)
		}
	}
	return out
}

// oneLine is the one line auto mode posts when there is little to say:
// nothing changed (quiet, posted only to shrink an earlier comment) or all
// clear with no consumer affected. ok is false when the full comment is
// needed: always for a golden path change, a service behind its path or a
// row its author must fix. An unread ladder alone keeps the line: no row
// author can fix it, and quiet stays the default on a runner with no cluster.
func oneLine(p *Plan, o CommentOptions, v string, shown []Row) (line string, quiet, ok bool) {
	if len(p.GoldenPaths) > 0 || slices.ContainsFunc(p.Rows, func(r Row) bool { return len(fixItems(&Plan{}, r)) > 0 }) {
		return "", false, false
	}
	tail := ""
	if c := shortSHA(o.Commit); c != "" {
		tail = " · " + c
	}
	checked := words.Count(len(p.Rows), "service", "services") + " checked"
	switch {
	case v == verdictUnchanged && len(shown) == 0:
		return "✓ No contract changed · " + checked + tail, true, true
	case v == verdictSafe && !slices.ContainsFunc(p.Rows, func(r Row) bool { return r.ConsumersTotal > 0 }):
		return "✓ Safe to merge · " + checked + ", no consumer affected" + tail, false, true
	}
	return "", false, false
}

// block is one part of the full comment; drop orders what goes first when
// the body is too long (0 never goes).
type block struct {
	text string
	drop int
}

// The drop order of the detail sections: the agent prompt goes last, as
// it names what to fix.
const (
	dropPromotions = iota + 1
	dropReadiness
	dropRefusals
	dropMermaid
	dropChanges
	dropConsumers
	dropAgent
	dropLast = dropAgent
)

// renderFull is the full comment: marker, verdict, badges, sentence, one
// section group per shown row, then the links line.
//
// A change that revises golden paths leads with their sections; a service
// it also changes follows under its own verdict, so a breaking change is
// never hidden behind a golden path's comment.
func renderFull(p *Plan, o CommentOptions, v string, n int, shown []Row) string {
	var bs []block
	marker, tail := CommentMarker+"\n", ""
	if len(p.GoldenPaths) > 0 {
		bs, tail = goldenSections(p, o), goldenLink(o)
		shown = slices.DeleteFunc(slices.Clone(shown), func(r Row) bool {
			return slices.ContainsFunc(p.GoldenPaths, func(g GoldenPathChange) bool { return g.Name == r.Service })
		})
		if len(shown) == 0 {
			return assemble(bs, "\n"+goldenLinks(p, o)+"\n")
		}
		marker = "\n"
	}
	bs = append(bs, block{text: marker + "## " + heading(p, v, n) + "\n\n" + badges(p, v, shown) + "\n\n" + sentence(p, v, n) + "\n"})
	// Beside golden paths a lone service is named too.
	named, level := len(shown) > 1 || len(p.GoldenPaths) > 0, "###"
	if named {
		level = "####"
	}
	for _, r := range shown {
		if named {
			bs = append(bs, block{text: "\n### " + mdsafe.Code(r.Service) + " " + ver(r.Baseline) + " → " + ver(rowTo(r)) + "\n"})
		}
		bs = append(bs, rowBlocks(p, o, r, level)...)
	}
	return assemble(bs, "\n"+tail+links(p, o, shown)+"\n")
}

// assemble joins the blocks and tail within MaxCommentBody: it drops the
// detail sections in drop order, then cuts at a line, and names the cut.
func assemble(bs []block, tail string) string {
	var s string
	for lvl := 0; lvl <= dropLast; lvl++ {
		var b strings.Builder
		for _, x := range bs {
			if x.drop == 0 || x.drop > lvl {
				b.WriteString(x.text)
			}
		}
		s = b.String()
		if lvl > 0 {
			s += "\n" + truncatedNote + "\n"
		}
		if len(s)+len(tail) <= MaxCommentBody {
			return s + tail
		}
	}
	note := "\n" + truncatedNote + "\n"
	return truncate(s, MaxCommentBody-len(tail)-len(note)) + note + tail
}

// heading is the verdict heading, naming the one changed row when there is
// exactly one.
func heading(p *Plan, v string, n int) string {
	var h string
	switch v {
	case verdictRefused:
		if p.Refused != "" { // cmp.Or would read a refused row a refused run may not have
			return "✕ Refused: " + mdsafe.Code(p.Refused)
		}
		return "✕ Refused: " + mdsafe.Code(refusedReason(p))
	case verdictBreaks:
		h = "✕ Breaks " + words.Count(n, "consumer", "consumers")
	case verdictUnknown:
		h = "? Pacto cannot verify " + words.Count(n, "service", "services")
		if n == 0 {
			h = "? Pacto cannot verify this change"
		}
	case verdictSafe:
		h = "✓ Safe to merge"
	default:
		return "✓ No contract changed"
	}
	if i := slices.IndexFunc(p.Rows, changedRow); i >= 0 && countRows(p, changedRow) == 1 {
		r := p.Rows[i]
		h += " · " + mdsafe.Code(r.Service) + " " + ver(r.Baseline) + " → " + ver(rowTo(r))
	}
	return h
}

// refusedReason is the reason of the first refused row.
func refusedReason(p *Plan) string {
	i := slices.IndexFunc(p.Rows, func(r Row) bool { return r.State == StateRefused })
	return p.Rows[i].Reason
}

// rowTo is the version a row publishes or would publish.
func rowTo(r Row) string { return cmp.Or(r.To, r.Next) }

// sentence is the one plain sentence under the badges.
func sentence(p *Plan, v string, n int) string {
	switch v {
	case verdictRefused:
		return "Pacto refused this run before it built, signed or published anything."
	case verdictBreaks:
		return "This change breaks " + words.Count(n, "consumer", "consumers") + breakOwners(p) + ". Fix the contract or coordinate with their owners before merging."
	case verdictUnknown:
		return "Pacto cannot verify every consumer of this change, so it does not mark it safe. Each service below says what is missing."
	case verdictSafe:
		return words.Count(len(p.Rows), "service", "services") + " checked. Every consumer Pacto found stays compatible."
	}
	return words.Count(len(p.Rows), "service", "services") + " checked. No contract changed."
}

// maxOwners bounds the owners the breaks sentence names.
const maxOwners = 3

// breakOwners is " owned by a and b" over the distinct owners of the
// consumers the plan's rows break, at most maxOwners and "and N more"; ""
// when none declares an owner.
func breakOwners(p *Plan) string {
	var owners []string
	for _, r := range p.Rows {
		for _, c := range r.Consumers {
			if o := cmp.Or(c.Owner, c.OwnerKey); c.Verdict == VerdictBreaks && o != "" && !slices.Contains(owners, o) {
				owners = append(owners, o)
			}
		}
	}
	if len(owners) == 0 {
		return ""
	}
	if len(owners) > maxOwners {
		owners = append(owners[:maxOwners], strconv.Itoa(len(owners)-maxOwners)+" more")
	}
	last := len(owners) - 1
	if last == 0 {
		return " owned by " + mdsafe.Cell(owners[0])
	}
	return " owned by " + mdsafe.Cell(strings.Join(owners[:last], ", ")) + " and " + mdsafe.Cell(owners[last])
}

// badges are the impact, compliance, readiness and production badges.
func badges(p *Plan, v string, shown []Row) string {
	impactValue := map[string][2]string{
		verdictRefused: {"refused", colourRed}, verdictBreaks: {"breaking", colourRed}, verdictUnknown: {"unknown", colourGrey},
		verdictSafe: {"safe", colourGreen}, verdictUnchanged: {"unchanged", colourGrey},
	}[v]
	out := []string{badge("impact", impactValue[0], impactValue[1])}
	if len(shown) > 0 {
		c := worstCompliance(shown)
		out = append(out, badge("compliance", cmp.Or(complianceLabel[c], c), complianceColour[c]))
	}
	if len(shown) == 1 {
		if d := shown[0].Readiness; d != nil && d.After != nil {
			out = append(out, badge("readiness", strconv.Itoa(*d.After), readinessColour(d)))
		}
	}
	if value, colour := productionBadge(p, shown); value != "" {
		out = append(out, badge("production", value, colour))
	}
	return strings.Join(out, " ")
}

// colourApproval is the badge colour of a promotion that waits for a person.
const colourApproval = "6a5acd"

// productionBadge is the production badge over the changed rows: unknown
// when the ladder was not read, blocked when a production gate fails, needs
// approval when the plan cannot judge one, gates pass when every one is
// met; "" when no changed row reaches production.
func productionBadge(p *Plan, shown []Row) (string, string) {
	if !slices.ContainsFunc(shown, changedRow) {
		return "", ""
	}
	if p.PromotionsUnknown != "" {
		return "unknown", colourGrey
	}
	value, colour, rank := "", "", 0
	for _, r := range shown {
		for _, pr := range r.Promotions {
			if !pr.Production {
				continue
			}
			v, c, k := "gates pass", colourGreen, 1
			for _, g := range pr.Gates {
				switch {
				case g.Met == nil && k < 2:
					v, c, k = "needs approval", colourApproval, 2
				case g.Met != nil && !*g.Met:
					v, c, k = "blocked", colourRed, 3
				}
			}
			if k > rank {
				value, colour, rank = v, c, k
			}
		}
	}
	return value, colour
}

// complianceColour is each compliance value's badge colour.
var complianceColour = map[string]string{
	ComplianceCompliant: colourGreen, ComplianceNonCompliant: colourRed, ComplianceInvalid: colourRed, ComplianceWarning: colourAmber,
	ComplianceUnknown: colourGrey, ComplianceNotRunning: colourGrey,
}

// complianceLabel is the badge text of a compliance value that is no
// plain word.
var complianceLabel = map[string]string{ComplianceNotRunning: "not running"}

// worstCompliance is the worst compliance over rows: invalid, noncompliant,
// warning, unknown (also for a row whose snapshot was not read), not
// running, then compliant.
func worstCompliance(rows []Row) string {
	order := []string{ComplianceInvalid, ComplianceNonCompliant, ComplianceWarning, ComplianceUnknown, ComplianceNotRunning, ComplianceCompliant}
	worst := len(order) - 1
	for _, r := range rows {
		i := slices.Index(order, r.Compliance)
		if i < 0 {
			i = slices.Index(order, ComplianceUnknown)
		}
		worst = min(worst, i)
	}
	return order[worst]
}

// readinessColour is red below the minimum, amber when the score dropped,
// else green.
func readinessColour(d *ReadinessDelta) string {
	switch {
	case d.Min != nil && *d.After < *d.Min:
		return colourRed
	case d.Before != nil && *d.After < *d.Before:
		return colourAmber
	}
	return colourGreen
}

// rowBlocks are a row's sections: the behind line, who it affects, the
// impact diagram, what changed, what merging triggers, readiness and
// compliance, refusals and the agent prompt.
func rowBlocks(p *Plan, o CommentOptions, r Row, level string) []block {
	var bs []block
	if r.Behind != nil {
		bs = append(bs, block{text: "\n" + behindLine(o, *r.Behind) + "\n"})
	}
	if r.Impact.Gate != impact.GateClear && r.Impact.Text != "" {
		bs = append(bs, block{text: "\n" + gateMark(r) + " " + mdsafe.Code(r.Impact.Text) + "\n"})
	}
	if len(r.Consumers) > 0 {
		bs = append(bs, block{text: consumersTable(r, level), drop: dropConsumers}, block{text: mermaid(r), drop: dropMermaid})
	}
	if r.Changes != nil {
		bs = append(bs, block{text: changesList(r.Changes, level), drop: dropChanges})
	}
	if t := promotionsLine(p, r); t != "" {
		bs = append(bs, block{text: "\n" + level + " What merging triggers\n\n" + t + "\n", drop: dropPromotions})
	}
	if r.Readiness != nil || r.Compliance != "" {
		bs = append(bs, block{text: readinessDetails(r), drop: dropReadiness})
	}
	if t := vulnerabilitiesLine(r); t != "" {
		bs = append(bs, block{text: "\n**Vulnerabilities** · " + t + "\n", drop: dropReadiness})
	}
	if len(r.Refusals) > 0 {
		bs = append(bs, block{text: refusalsDetails(r), drop: dropRefusals})
	}
	if fix := fixItems(p, r); len(fix) > 0 {
		bs = append(bs, block{text: agentDetails(o, r, fix), drop: dropAgent})
	}
	return bs
}

// gateMark is ✕ for a blocked row, else ?.
func gateMark(r Row) string {
	if r.Impact.Gate == impact.GateBlocked {
		return "✕"
	}
	return "?"
}

// consumersTable is "Who this affects": one row per consumer.
func consumersTable(r Row, level string) string {
	var b strings.Builder
	b.WriteString("\n" + level + " Who this affects\n\n| Consumer | Verdict | Team | Environment | Confidence |\n|---|---|---|---|---|\n")
	for _, c := range r.Consumers {
		envs := make([]string, len(c.Environments))
		for i, e := range c.Environments {
			envs[i] = mdsafe.Cell(e)
		}
		b.WriteString("| " + mdsafe.Cell(consumerName(r, c)) + " | " + mdsafe.Cell(c.Verdict) + " | " + mdsafe.Cell(cmp.Or(c.Owner, c.OwnerKey, noOwner)) + " | " + cmp.Or(strings.Join(envs, ", "), "—") +
			" | " + confidence(c.Confidence) + " |\n")
	}
	if more := r.ConsumersTotal - len(r.Consumers); more > 0 {
		b.WriteString("| and " + strconv.Itoa(more) + " more in the plan artifact | | | | |\n")
	}
	return b.String()
}

// consumerName is c's service name, qualified by its domain when another
// consumer of r shares the name.
func consumerName(r Row, c Consumer) string {
	for _, o := range r.Consumers {
		if o.Service == c.Service && o.Domain != c.Domain && c.Domain != "" {
			return c.Domain + "/" + c.Service
		}
	}
	return c.Service
}

// confidence is the Confidence cell, keeping declared, observed and
// inferred apart; anything else reads unknown.
func confidence(c string) string {
	switch impact.Confidence(c) {
	case impact.ConfidenceObserved:
		return "✓ observed"
	case impact.ConfidenceCorroborated:
		return "✓ declared and observed"
	case impact.ConfidenceContractual:
		return "contractual"
	case impact.ConfidenceDeclared:
		return "? declared only"
	case impact.ConfidenceInferred:
		return "? inferred"
	}
	return "? unknown"
}

// maxMermaidConsumers bounds the consumer nodes of the impact diagram.
const maxMermaidConsumers = 12

// mermaid is the impact diagram: the changed service and its consumers,
// each edge marked by its verdict.
func mermaid(r Row) string {
	var b strings.Builder
	b.WriteString("\n```mermaid\nflowchart LR\n  P[\"" + mermaidLabel(r.Service+" "+rowTo(r)) + "\"]:::changed\n")
	shown := r.Consumers[:min(len(r.Consumers), maxMermaidConsumers)]
	for i, c := range shown {
		class, mark := edge(c)
		fmt.Fprintf(&b, "  C%d[\"%s\"]:::%s\n  C%d -- \"%s\" --> P\n", i, mermaidLabel(consumerName(r, c)), class, i, mark)
	}
	if more := r.ConsumersTotal - len(shown); more > 0 {
		fmt.Fprintf(&b, "  M[\"and %d more\"]:::unknown\n  M -.-> P\n", more)
	}
	b.WriteString("  classDef changed fill:#f6e2d6,stroke:#9e4a24,color:#2b2722\n" +
		"  classDef broken fill:#fee2e2,stroke:#b91c1c,color:#450a0a\n" +
		"  classDef unknown fill:#fef9c3,stroke:#a16207,color:#422006\n" +
		"  classDef ok fill:#dcfce7,stroke:#15803d,color:#052e16\n```\n")
	return b.String()
}

// edge is a consumer's diagram class and edge mark: broken ✕, ok ✓ only
// when the table reads its confidence without a ?, else unknown ?.
func edge(c Consumer) (string, string) {
	switch {
	case c.Verdict == VerdictBreaks:
		return "broken", "✕"
	case c.Verdict == VerdictCompatible && !strings.HasPrefix(confidence(c.Confidence), "?"):
		return "ok", "✓"
	}
	return "unknown", "?"
}

// changesList is "What changed in the contract": breaking, compatible and
// unknown changes in turn.
func changesList(c *Changes, level string) string {
	return "\n" + level + " What changed in the contract\n\n" + changeBullets(c)
}

// changeBullets are c's breaking, compatible and unknown changes, one bullet
// each.
func changeBullets(c *Changes) string {
	var b strings.Builder
	for _, g := range []struct {
		label string
		cs    []Change
		total int
	}{{"✕ **Breaking:**", c.Breaking, c.BreakingTotal}, {"✓ Compatible:", c.Compatible, c.CompatibleTotal}, {"? Unknown:", c.Unknown, c.UnknownTotal}} {
		for _, ch := range g.cs {
			b.WriteString("- " + g.label + " " + mdsafe.Code(ch.Path) + " " + ch.Type)
			if ch.Reason != "" {
				b.WriteString(" · " + mdsafe.Code(ch.Reason))
			}
			b.WriteString("\n")
		}
		if more := g.total - len(g.cs); more > 0 {
			b.WriteString("- " + g.label + " and " + strconv.Itoa(more) + " more in the plan artifact\n")
		}
	}
	return b.String()
}

// readinessDetails is the "Readiness and compliance" section, collapsed
// over the checks whose status changed, one line when none did.
func readinessDetails(r Row) string {
	var summary []string
	if d := r.Readiness; d != nil {
		s := "readiness " + score(d.Before) + " → " + score(d.After)
		if d.Min != nil {
			s += " (minimum " + strconv.Itoa(*d.Min) + ")"
		}
		summary = append(summary, s)
	}
	summary = append(summary, "compliance "+cmp.Or(r.Compliance, ComplianceUnknown))
	if r.Readiness == nil || len(r.Readiness.Checks) == 0 {
		return "\n**Readiness and compliance** · " + strings.Join(summary, " · ") + "\n"
	}
	var b strings.Builder
	b.WriteString("\n<details>\n<summary><b>Readiness and compliance</b> · " + strings.Join(summary, " · ") + "</summary>\n\n| Check | Before | After |\n|---|---|---|\n")
	for _, c := range r.Readiness.Checks {
		b.WriteString("| " + mdsafe.Cell(c.Name) + " | " + mdsafe.Cell(c.Before) + " | " + mdsafe.Cell(c.After) + " |\n")
	}
	b.WriteString("\n</details>\n")
	return b.String()
}

// promotionsLine is the "What merging triggers" line of a changed row: its
// rungs in ladder order with their gates, or why the ladder was not read;
// "" for an unchanged row or one merging promotes nowhere.
func promotionsLine(p *Plan, r Row) string {
	if !changedRow(r) {
		return ""
	}
	if p.PromotionsUnknown != "" {
		return "? " + Note{Says: "Pacto could not read the installation ladder: " + mdsafe.Code(p.PromotionsUnknown),
			Means: "this comment cannot say which environments merging promotes into", Do: "confirm them with the platform team"}.String()
	}
	rungs := make([]string, len(r.Promotions))
	for i, pr := range r.Promotions {
		rung := mdsafe.Code(pr.Environment)
		if pr.Production && slices.ContainsFunc(pr.Gates, func(g Gate) bool { return g.Met == nil }) {
			rung += " ⏸ **needs approval**"
		}
		for j, g := range pr.Gates {
			sep := " · "
			if j == 0 {
				sep = " "
			}
			rung += sep + gateMarkOf(g.Met) + " " + gateName(g.Name)
			if g.Detail != "" {
				rung += " " + mdsafe.Code(g.Detail)
			}
		}
		rungs[i] = rung
	}
	return strings.Join(rungs, " → ")
}

// gateMarkOf is ✓ for a met gate, ✕ for a failed one and ? for one only the
// promoter can judge.
func gateMarkOf(met *bool) string {
	switch {
	case met == nil:
		return "?"
	case *met:
		return "✓"
	}
	return "✕"
}

// gateName is a gate name as plain text when it is one Pacto writes,
// else a code span.
func gateName(name string) string {
	if slices.Contains([]string{GateImpact, GateReadiness, GateApprovals, GateChangeWindow}, name) {
		return name
	}
	return mdsafe.Code(name)
}

// score is a readiness score, "—" for a side that declares none.
func score(n *int) string {
	if n == nil {
		return "—"
	}
	return strconv.Itoa(*n)
}

// refusalsDetails is the collapsed "Refusals" section: code, subject,
// message and next step of each.
func refusalsDetails(r Row) string {
	var b strings.Builder
	b.WriteString("\n<details>\n<summary><b>Refusals</b> · " + strconv.Itoa(max(r.RefusalsTotal, len(r.Refusals))) + "</summary>\n\n")
	for _, f := range r.Refusals {
		b.WriteString("**" + mdsafe.Code(string(f.Code)) + "** · ")
		if f.Subject != "" {
			b.WriteString(mdsafe.Code(f.Subject) + ": ")
		}
		b.WriteString(mdsafe.Code(f.Message) + "\\\nNext: " + mdsafe.Code(f.CLI) + "\n\n")
	}
	if more := r.RefusalsTotal - len(r.Refusals); more > 0 {
		b.WriteString("And " + strconv.Itoa(more) + " more in the plan artifact.\n\n")
	}
	b.WriteString("</details>\n")
	return b.String()
}

// links is the links line: the dashboard, the run holding the plan
// artifact, then the Pacto build and the commit checked.
func links(p *Plan, o CommentOptions, shown []Row) string {
	var out []string
	if d := linkURL(o.DashboardURL); d != "" {
		target := strings.TrimSuffix(d, "/") + "/#/"
		if len(shown) == 1 {
			r := shown[0]
			q := url.Values{"to": {rowTo(r)}}
			if r.Baseline != "" {
				q.Set("from", r.Baseline)
			}
			target += "services/" + url.PathEscape(r.Service) + "/diff?" + q.Encode()
		}
		out = append(out, "[Open in the dashboard]("+linkURL(target)+")")
		if o.AuditLog {
			out = append(out, "[Audit log]("+linkURL(strings.TrimSuffix(d, "/")+"/"+AuditLogRoute)+")")
		}
	}
	if u := linkURL(o.RunURL); u != "" {
		out = append(out, "[Machine-readable result]("+u+")")
	}
	return strings.Join(append(out, subLine(p, o)), " · ")
}

// subLine is the Pacto build, the commit checked and the update note.
func subLine(p *Plan, o CommentOptions) string {
	sub := "Pacto " + ver(p.Pacto.Version)
	if c := shortSHA(o.Commit); c != "" {
		sub += " · checked " + c
	}
	return "<sub>" + sub + " · updated on every push</sub>"
}

// hexSHA matches a commit id.
var hexSHA = regexp.MustCompile(`^[0-9a-f]{7,64}$`)

// shortSHA is the first 7 characters of a commit id, "" for anything else.
func shortSHA(c string) string {
	if !hexSHA.MatchString(c) {
		return ""
	}
	return c[:7]
}

// annotations are the check-run annotations: one per suggestion at its
// lines and one per refusal on the row's pacto.yaml.
func annotations(p *Plan) []Annotation {
	var out []Annotation
	for _, r := range p.Rows {
		level := "warning"
		if r.Impact.Gate == impact.GateBlocked {
			level = "failure"
		}
		for _, f := range r.Refusals {
			out = append(out, Annotation{Path: path.Join(r.Dir, "pacto.yaml"), Line: 1, EndLine: 1, Level: "failure", Title: string(f.Code), Message: f.Error()})
		}
		for _, s := range r.Suggestions {
			out = append(out, Annotation{Path: s.File, Line: s.Line, EndLine: s.EndLine, Level: level, Title: cmp.Or(s.Code, "Pacto"), Message: s.Message})
		}
	}
	return out
}

// inlines are the review comments: one per suggestion, with a suggestion
// block when it carries a replacement.
func inlines(p *Plan) []Inline {
	var out []Inline
	for _, r := range p.Rows {
		for _, s := range r.Suggestions {
			body := "**" + mdsafe.Code(s.File) + " line " + strconv.Itoa(s.Line) + "** · " + gateMark(r)
			if s.Code != "" {
				body += " " + mdsafe.Code(s.Code)
			}
			body += "\n" + mdsafe.Code(s.Message) + "\n"
			if s.Replace != "" {
				f := mdsafe.Fence(s.Replace)
				body += "\n" + f + "suggestion\n" + s.Replace + "\n" + f + "\n"
			}
			out = append(out, Inline{Path: s.File, Line: s.Line, EndLine: s.EndLine, Code: s.Code, Replace: s.Replace, Body: body})
		}
	}
	return out
}

// vulnerabilitiesLine is a changed row's vulnerability verdict: what the
// published revision it replaces carries, "" for an unchanged row or a
// plan read with no snapshot. Unknown says why and is never read as
// clear; no open vulnerability is "none in the scan", never safe.
func vulnerabilitiesLine(r Row) string {
	v := r.Vulnerabilities
	if v == nil || !changedRow(r) {
		return ""
	}
	in, of := "", ""
	if v.Revision != "" {
		in, of = " in "+mdsafe.Code(v.Revision), " of "+mdsafe.Code(v.Revision)
	}
	switch v.Status {
	case VulnAffected:
		return fmt.Sprintf("✕ affected: %d %s%s", v.Open, words.Plural(v.Open, "open vulnerability", "open vulnerabilities"), in)
	case VulnNotAffected:
		return "not affected: no open vulnerability in the scan" + of + " at " + v.LastScan.UTC().Format(time.RFC3339)
	}
	return "? unknown" + in + ": " + mdsafe.Code(v.Reason)
}
