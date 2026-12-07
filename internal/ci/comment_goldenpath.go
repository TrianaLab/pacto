package ci

import (
	"fmt"
	"strconv"
	"strings"

	"github.com/trianalab/pacto/v4/internal/mdsafe"
	"github.com/trianalab/pacto/v4/pkg/words"
)

// maxUsageNames bounds the service names a usage or conflict cell lists.
const maxUsageNames = 3

// behindLine is the one line a service behind its golden path gets, with
// the golden paths page when the dashboard URL is set.
func behindLine(o CommentOptions, b Behind) string {
	s := "ⓘ Behind its golden path " + mdsafe.Code(b.GoldenPath) + " " + ver(b.Version) + " → " + ver(b.Newest) + " · " + mdsafe.Code(b.Upgrade)
	if d := linkURL(o.DashboardURL); d != "" {
		s += " · [Plan the upgrade](" + linkURL(strings.TrimSuffix(d, "/")+"/#/offerings?tab=golden-paths") + ")"
	}
	return s
}

// goldenSections are the sections of a change that revises golden paths,
// the comment marker first: one section group per path.
func goldenSections(p *Plan, o CommentOptions) []block {
	var bs []block
	for i, g := range p.GoldenPaths {
		head := "\n## "
		if i == 0 {
			head = CommentMarker + "\n## "
		}
		bs = append(bs, block{text: head + goldenHeading(g) + "\n\n" + goldenBadges(g) + "\n\n" + goldenSentence(g) + "\n"})
		bs = append(bs, goldenBlocks(o, g)...)
	}
	return bs
}

// goldenHeading names the path, its revisions and the services created
// from it.
func goldenHeading(g GoldenPathChange) string {
	n := 0
	for _, u := range g.Usage {
		n += u.Services
	}
	created := words.Count(n, "service", "services") + " created from it"
	if g.unchecked(UncheckedUsage) {
		created = "services created from it unknown"
	}
	return "⚠ Golden path " + mdsafe.Code(g.Name) + " " + ver(g.From) + " → " + ver(g.To) + " · " + created
}

// goldenBadges are the variables, upgrade and template files badges.
func goldenBadges(g GoldenPathChange) string {
	vars := badge("variables", "unchanged", colourGrey)
	if c := g.Variables; c != nil {
		switch {
		case total(c.BreakingTotal, c.Breaking) > 0:
			vars = badge("variables", strconv.Itoa(total(c.BreakingTotal, c.Breaking))+" breaking", colourRed)
		case total(c.UnknownTotal, c.Unknown) > 0:
			vars = badge("variables", strconv.Itoa(total(c.UnknownTotal, c.Unknown))+" unknown", colourGrey)
		case total(c.CompatibleTotal, c.Compatible) > 0:
			vars = badge("variables", strconv.Itoa(total(c.CompatibleTotal, c.Compatible))+" compatible", colourGreen)
		}
	}
	upgrade := badge("upgrade", "no service behind", colourGrey)
	if g.unchecked(UncheckedUpgrade) {
		upgrade = badge("upgrade", "unknown", colourGrey)
	}
	if g.Sampled > 0 {
		colour := colourGreen
		if g.Conflicted > 0 {
			colour = colourAmber
		}
		upgrade = badge("upgrade", strconv.Itoa(g.Sampled-g.Conflicted)+" clean · "+words.Count(g.Conflicted, "conflict", "conflicts"), colour)
	}
	files := badge("template files", "none sensitive", colourGreen)
	if len(g.Sensitive) > 0 {
		files = badge("template files", strconv.Itoa(len(g.Sensitive))+" sensitive", colourApproval)
	}
	return vars + " " + upgrade + " " + files
}

// total is a list's …Total, or its length when the total is not set.
func total(n int, cs []Change) int { return max(n, len(cs)) }

// goldenSentence says what the revision changes for new and existing
// services.
func goldenSentence(g GoldenPathChange) string {
	s := "This revision changes " + words.Count(len(g.Files), "template file", "template files")
	if len(g.OfferingsAdded) > 0 {
		s += ", adds " + codeList(g.OfferingsAdded, len(g.OfferingsAdded))
	}
	if len(g.OfferingsRemoved) > 0 {
		s += ", removes " + codeList(g.OfferingsRemoved, len(g.OfferingsRemoved))
	}
	s += "."
	if g.Variables != nil {
		if n := total(g.Variables.BreakingTotal, g.Variables.Breaking); n > 0 {
			s += " " + words.Plural(n, "One variable becomes", strconv.Itoa(n)+" variables become") +
				" stricter, so `pacto init --from` calls that no longer fit are refused with `ParameterOutOfRange`."
		}
	}
	return s
}

// goldenBlocks are a path's sections: services per revision, the upgrade,
// template variables, template file safety, the files a new service gets
// and the upgrade plan for one service.
func goldenBlocks(o CommentOptions, g GoldenPathChange) []block {
	var bs []block
	if len(g.Usage) > 0 {
		bs = append(bs, block{text: usageTable(g), drop: dropConsumers})
	}
	if g.Sampled > 0 {
		bs = append(bs, block{text: upgradeSection(g), drop: dropMermaid})
	}
	if g.Variables != nil {
		bs = append(bs, block{text: "\n### Template variables\n\n" + changeBullets(g.Variables), drop: dropChanges})
	}
	bs = append(bs, block{text: safetySection(g), drop: dropRefusals})
	if len(g.NewServiceFiles) > 0 {
		bs = append(bs, block{text: newFilesDetails(g), drop: dropReadiness})
	}
	return append(bs, block{text: upgradeDetails(o, g), drop: dropAgent})
}

// usageTable is "Services created from this path": one row per revision.
func usageTable(g GoldenPathChange) string {
	var b strings.Builder
	b.WriteString("\n### Services created from this path\n\n| Revision | Services | After merge |\n|---|---|---|\n")
	for _, u := range g.Usage {
		cell := strconv.Itoa(u.Services)
		if len(u.Names) > 0 {
			cell += " · " + codeList(u.Names, u.Services)
		}
		after := "behind its golden path"
		if u.Revision == g.To {
			after = "current"
		}
		b.WriteString("| " + mdsafe.Cell(u.Revision) + " | " + cell + " | " + after + " |\n")
	}
	return b.String()
}

// codeList is the first names as code spans and "and N more" up to n.
func codeList(names []string, n int) string {
	shown := names[:min(len(names), maxUsageNames)]
	out := make([]string, len(shown))
	for i, s := range shown {
		out[i] = mdsafe.Cell(s)
	}
	s := strings.Join(out, ", ")
	if more := n - len(shown); more > 0 {
		s += " and " + strconv.Itoa(more) + " more"
	}
	return s
}

// upgradeSection is "What the upgrade would do for them": the diagram, how
// it was sampled and the per-file table.
func upgradeSection(g GoldenPathChange) string {
	var b strings.Builder
	b.WriteString("\n### What the upgrade would do for them\n\n```mermaid\nflowchart LR\n")
	fmt.Fprintf(&b, "  G[\"%s\"]:::path\n", mermaidLabel(g.Name+" "+g.To))
	if clean := g.Sampled - g.Conflicted; clean > 0 {
		fmt.Fprintf(&b, "  A[\"%s · merge cleanly\"]:::ok\n  G --> A\n", words.Count(clean, "service", "services"))
	}
	if g.Conflicted > 0 {
		fmt.Fprintf(&b, "  B[\"%s · conflict\"]:::warn\n  G --> B\n", words.Count(g.Conflicted, "service", "services"))
	}
	b.WriteString("  classDef path fill:#ede9fe,stroke:#6d28d9,color:#1e1b4b\n" +
		"  classDef ok fill:#dcfce7,stroke:#15803d,color:#052e16\n" +
		"  classDef warn fill:#fef9c3,stroke:#a16207,color:#422006\n```\n\n")
	b.WriteString("Sampled with a three-way merge (recorded revision → " + ver(g.To) + " → each repository)")
	if g.Total > g.Sampled {
		b.WriteString(" over " + strconv.Itoa(g.Sampled) + " of " + words.Count(g.Total, "service", "services"))
	}
	b.WriteString(". Pacto never pushes: each team runs the upgrade and reviews it.\n")
	if len(g.Files) > 0 {
		b.WriteString("\n| File | Clean | Conflict |\n|---|---|---|\n")
		for _, f := range g.Files {
			conflict := strconv.Itoa(f.Conflict)
			if len(f.ConflictNames) > 0 {
				conflict += " · " + codeList(f.ConflictNames, f.Conflict)
			}
			b.WriteString("| " + mdsafe.Cell(f.Path) + " | " + strconv.Itoa(f.Clean) + " | " + conflict + " |\n")
		}
	}
	return b.String()
}

// safetySection is "Template file safety": one line per sensitive file.
func safetySection(g GoldenPathChange) string {
	var b strings.Builder
	b.WriteString("\n### Template file safety\n\n")
	if len(g.Sensitive) == 0 {
		b.WriteString("- ✓ No sensitive template file changes.\n")
	}
	for _, f := range g.Sensitive {
		b.WriteString("- ⚠ **" + mdsafe.Code(string(f.Code)) + "** · ")
		if f.Subject != "" {
			b.WriteString(mdsafe.Code(f.Subject) + ": ")
		}
		b.WriteString(mdsafe.Code(f.Message) + "\n")
	}
	return b.String()
}

// newFilesDetails is the collapsed "Files a new service gets" list.
func newFilesDetails(g GoldenPathChange) string {
	width := 0
	for _, f := range g.NewServiceFiles {
		width = max(width, len(f.Path))
	}
	var t strings.Builder
	for _, f := range g.NewServiceFiles {
		line := f.Path
		if f.Note != "" {
			line += strings.Repeat(" ", width-len(f.Path)+2) + f.Note
		}
		t.WriteString(strings.NewReplacer("\r", " ", "\n", " ").Replace(line) + "\n")
	}
	text := t.String()
	fc := mdsafe.Fence(text)
	return "\n<details>\n<summary><b>Files a new service gets</b> · " + words.Count(len(g.NewServiceFiles), "file", "files") + "</summary>\n\n" +
		fc + "text\n" + text + fc + "\n\n</details>\n"
}

// upgradeDetails is the collapsed "Plan the upgrade for one service": the
// command for the first service behind, and an MCP prompt when the
// dashboard URL is set.
func upgradeDetails(o CommentOptions, g GoldenPathChange) string {
	service := "<service>"
	for _, u := range g.Usage {
		if u.Revision != g.To && len(u.Names) > 0 {
			service = u.Names[0]
			break
		}
	}
	cmdText := "pacto block plan golden-path/" + service + " --upgrade-origin --dir <checkout of " + service + ">\n"
	f := mdsafe.Fence(cmdText)
	s := "\n<details>\n<summary><b>Plan the upgrade for one service</b></summary>\n\n" + f + "text\n" + cmdText + f + "\n"
	if d := linkURL(o.DashboardURL); d != "" {
		prompt := "Connect to Pacto over MCP (" + strings.TrimSuffix(d, "/") + "/mcp). For service " + service + ", call\n" +
			"pacto_block_plan with upgrade_origin to " + g.To + ", apply the clean files, show me the\n" +
			"conflicts side by side, run pacto_check, and open a pull request for the owners.\n"
		pf := mdsafe.Fence(prompt)
		s += "\nAgent prompt:\n\n" + pf + "text\n" + prompt + pf + "\n"
	}
	return s + "\n</details>\n"
}

// goldenLink is the golden paths page link and its separator, "" without
// a dashboard URL.
func goldenLink(o CommentOptions) string {
	if d := linkURL(o.DashboardURL); d != "" {
		return "[Open the golden paths](" + linkURL(strings.TrimSuffix(d, "/")+"/#/offerings?tab=golden-paths") + ") · "
	}
	return ""
}

// goldenLinks is the links line of a golden path comment.
func goldenLinks(p *Plan, o CommentOptions) string {
	var out []string
	if l := goldenLink(o); l != "" {
		out = append(out, strings.TrimSuffix(l, " · "))
	}
	if u := linkURL(o.RunURL); u != "" {
		out = append(out, "[Machine-readable result]("+u+")")
	}
	return strings.Join(append(out, subLine(p, o)), " · ")
}
