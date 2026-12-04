package ci

import (
	"context"
	"encoding/json"
	"flag"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"testing"

	"github.com/trianalab/pacto/v4/pkg/impact"
	"github.com/trianalab/pacto/v4/pkg/refusal"
	"github.com/trianalab/pacto/v4/pkg/words"
)

var updateComment = flag.Bool("update", false, "rewrite testdata/comment/*.md")

// commentOpts are the options every golden renders with.
var commentOpts = CommentOptions{DashboardURL: "https://pacto.acme.io", RunURL: "https://github.com/acme/shop/actions/runs/1",
	Commit: "a1b2c3d4e5f60718293a4b5c6d7e8f9012345678", Mode: CommentAuto}

// loadPlan reads testdata/comment/<name>.json.
func loadPlan(t *testing.T, name string) *Plan {
	t.Helper()
	data, err := os.ReadFile(filepath.Join("testdata", "comment", name+".json"))
	if err != nil {
		t.Fatal(err)
	}
	var p Plan
	if err := json.Unmarshal(data, &p); err != nil {
		t.Fatal(err)
	}
	return &p
}

func TestCommentGolden(t *testing.T) {
	for _, name := range []string{"breaking", "safe", "unknown", "refusal", "quiet", "green", "multi", "hostile", "readiness-failing"} {
		t.Run(name, func(t *testing.T) { checkGolden(t, name) })
	}
}

// checkGolden renders testdata/comment/<name>.json and compares the body
// with <name>.md (rewritten with -update): balanced details, no trailing
// whitespace, the marker first and within the size bound.
func checkGolden(t *testing.T, name string) string {
	t.Helper()
	got := RenderComment(loadPlan(t, name), commentOpts).Body
	file := filepath.Join("testdata", "comment", name+".md")
	if *updateComment {
		if err := os.WriteFile(file, []byte(got), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	want, err := os.ReadFile(file)
	if err != nil {
		t.Fatal(err)
	}
	if got != string(want) {
		t.Errorf("body differs from %s:\n%s", file, got)
	}
	assertDetailsBalanced(t, got)
	for i, l := range strings.Split(got, "\n") {
		if strings.TrimRight(l, " \t") != l {
			t.Errorf("line %d ends in whitespace: %q", i+1, l)
		}
	}
	if !strings.HasPrefix(got, CommentMarker+"\n") || len(got) > MaxCommentBody {
		t.Errorf("no marker or too long (%d)", len(got))
	}
	return got
}

// assertDetailsBalanced fails when a <details> block is left open or closed
// twice: only whole lines open and close one.
func assertDetailsBalanced(t *testing.T, body string) {
	t.Helper()
	open := 0
	for l := range strings.SplitSeq(body, "\n") {
		switch l {
		case "<details>":
			open++
		case "</details>":
			open--
		}
		if open < 0 || open > 1 {
			t.Fatalf("details unbalanced at %q", l)
		}
	}
	if open != 0 {
		t.Fatalf("details left open")
	}
}

// outsideCode is body without fenced blocks and code spans: what GitHub
// renders as markup.
func outsideCode(body string) string {
	var b strings.Builder
	inFence := ""
	for l := range strings.SplitSeq(body, "\n") {
		if m := regexp.MustCompile("^(`{3,})").FindString(l); m != "" {
			switch {
			case inFence == "":
				inFence = m
				continue
			case strings.TrimSpace(l) == inFence:
				inFence = ""
				continue
			}
		}
		if inFence != "" {
			continue
		}
		for i := 0; i < len(l); {
			if l[i] != '`' {
				b.WriteByte(l[i])
				i++
				continue
			}
			j := i
			for j < len(l) && l[j] == '`' {
				j++
			}
			n := j - i
			closeAt := strings.Index(l[i+n:], strings.Repeat("`", n))
			if closeAt < 0 {
				b.WriteString(l[i:])
				break
			}
			i += n + closeAt + n
		}
		b.WriteByte('\n')
	}
	return b.String()
}

// mermaidBlock is the body of the first mermaid block.
func mermaidBlock(body string) string {
	_, after, _ := strings.Cut(body, "```mermaid\n")
	block, _, _ := strings.Cut(after, "\n```")
	return block
}

func TestCommentGoldenHostile(t *testing.T) {
	c := RenderComment(loadPlan(t, "hostile"), commentOpts)
	for _, body := range []string{c.Body, c.Inline[0].Body} {
		md := outsideCode(body)
		for _, bad := range []string{"@octocat", "$(", "<img", "%%", "](https://evil)"} {
			if strings.Contains(md, bad) {
				t.Errorf("%q outside code in:\n%s", bad, md)
			}
		}
	}
	m := mermaidBlock(c.Body)
	if m == "" || strings.Contains(m, "%%") || strings.Contains(strings.ToLower(m), "click") || strings.Count(m, "]:::changed\n") != 1 {
		t.Errorf("mermaid block:\n%s", m)
	}
	if strings.Contains(c.Inline[0].Body, "\n```suggestion") || !strings.Contains(c.Inline[0].Body, "\n`````suggestion\na: ```\nb: ````\n`````\n") {
		t.Errorf("suggestion fence:\n%s", c.Inline[0].Body)
	}
}

func TestCommentGoldenUnknown(t *testing.T) {
	body := RenderComment(loadPlan(t, "unknown"), commentOpts).Body
	for _, want := range []string{"## ? Pacto cannot verify 1 service", "impact-unknown-" + colourGrey, "compliance-unknown-" + colourGrey, "? unknown", "? inferred"} {
		if !strings.Contains(body, want) {
			t.Errorf("missing %q in:\n%s", want, body)
		}
	}
	if strings.Contains(body, "Safe to merge") || strings.Contains(body, colourGreen) {
		t.Errorf("unknown reads positive:\n%s", body)
	}
}

func TestVerdictNeverSafeWhenPartial(t *testing.T) {
	for name, p := range map[string]*Plan{
		"partial snapshot": {Snapshot: SnapshotInfo{Completeness: "partial"}, Rows: []Row{{Service: "a", Changed: "yes", Impact: Impact{Gate: impact.GateClear}}}},
		"unreadable":       {Unreadable: 1, Rows: []Row{{Service: "a", Changed: "yes", Impact: Impact{Gate: impact.GateClear}}}},
		"no rows":          {Gate: impact.GateUnverified},
	} {
		body := RenderComment(p, commentOpts).Body
		if strings.Contains(body, "Safe to merge") || !strings.Contains(body, "? Pacto cannot verify") {
			t.Errorf("%s:\n%s", name, body)
		}
	}
	if body := RenderComment(&Plan{Gate: impact.GateUnverified}, commentOpts).Body; !strings.Contains(body, "cannot verify this change") {
		t.Errorf("no rows:\n%s", body)
	}
}

func TestQuietWhenNothingChanged(t *testing.T) {
	c := RenderComment(loadPlan(t, "quiet"), commentOpts)
	if !c.Quiet || c.Body != CommentMarker+"\n✓ No contract changed · 2 services checked · a1b2c3d\n" || !strings.Contains(c.Summary, "## ✓ No contract changed") {
		t.Fatalf("%+v", c)
	}
	if c := RenderComment(loadPlan(t, "quiet"), CommentOptions{Mode: CommentAlways}); c.Quiet || !strings.Contains(c.Body, "## ✓ No contract changed") {
		t.Fatalf("always: %+v", c)
	}
	if c := RenderComment(loadPlan(t, "breaking"), CommentOptions{Mode: CommentOff}); !c.Quiet || c.Summary == "" {
		t.Fatalf("off: %+v", c)
	}
}

func TestGreenIsOneLine(t *testing.T) {
	c := RenderComment(loadPlan(t, "green"), commentOpts)
	if c.Quiet || c.Body != CommentMarker+"\n✓ Safe to merge · 2 services checked, no consumer affected · a1b2c3d\n" {
		t.Fatalf("%+v", c)
	}
	if c := RenderComment(loadPlan(t, "green"), CommentOptions{Commit: "not-a-sha"}); c.Body != CommentMarker+"\n✓ Safe to merge · 2 services checked, no consumer affected\n" {
		t.Fatalf("no commit: %q", c.Body)
	}
}

func TestBadgeValuesAreFromFixedSets(t *testing.T) {
	re := regexp.MustCompile(`!\[(\w+)\]\(https://img\.shields\.io/badge/(\w+)-([^-)]+)-([0-9a-f]{6})\)`)
	allowed := map[string]*regexp.Regexp{
		"impact":     regexp.MustCompile(`^(refused|breaking|unknown|safe|unchanged)$`),
		"compliance": regexp.MustCompile(`^(compliant|noncompliant|invalid|warning|unknown|not%20running)$`),
		"readiness":  regexp.MustCompile(`^[0-9]+$`),
	}
	for _, name := range []string{"breaking", "safe", "unknown", "refusal", "multi", "hostile"} {
		body := RenderComment(loadPlan(t, name), commentOpts).Body
		ms := re.FindAllStringSubmatch(body, -1)
		if len(ms) == 0 || strings.Count(body, "img.shields.io") != len(ms) {
			t.Fatalf("%s: badges %v", name, ms)
		}
		for _, m := range ms {
			if m[1] != m[2] || allowed[m[1]] == nil || !allowed[m[1]].MatchString(m[3]) {
				t.Errorf("%s: badge %q", name, m[0])
			}
		}
	}
}

func TestReadinessBadgeColour(t *testing.T) {
	n := func(i int) *int { return &i }
	for want, d := range map[string]*ReadinessDelta{
		colourRed:   {After: n(60), Min: n(70)},
		colourAmber: {Before: n(84), After: n(81), Min: n(70)},
		colourGreen: {After: n(90)},
	} {
		if got := readinessColour(d); got != want {
			t.Errorf("%+v: %s, want %s", d, got, want)
		}
	}
}

func TestMermaidBounded(t *testing.T) {
	r := Row{Service: "payments", Next: "4.0.0", ConsumersTotal: 80}
	for i := range 50 {
		r.Consumers = append(r.Consumers, Consumer{Service: "c" + strconv.Itoa(i), Verdict: VerdictUnknown})
	}
	m := mermaid(r)
	if strings.Count(m, "--> P") != maxMermaidConsumers || !strings.Contains(m, `M["and 68 more"]`) {
		t.Fatalf("%s", m)
	}
	if got := mermaidLabel(strings.Repeat("x", 60)); len(got) != 40 {
		t.Fatalf("label %q", got)
	}
}

// TestMermaidUnknownNeverPositive: a compatible consumer whose confidence
// the table marks with ? is a ? edge in the warn class, never ✓.
func TestMermaidUnknownNeverPositive(t *testing.T) {
	r := Row{Service: "payments", Next: "4.0.0", ConsumersTotal: 3, Consumers: []Consumer{
		{Service: "a", Verdict: VerdictCompatible, Confidence: "unknown"},
		{Service: "b", Verdict: VerdictCompatible, Confidence: "declared"},
		{Service: "c", Verdict: VerdictCompatible, Confidence: "contractual"},
	}}
	m := mermaid(r)
	for _, want := range []string{"C0[\"a\"]:::unknown\n  C0 -- \"?\" --> P", "C1[\"b\"]:::unknown\n  C1 -- \"?\" --> P", "C2[\"c\"]:::ok\n  C2 -- \"✓\" --> P"} {
		if !strings.Contains(m, want) {
			t.Errorf("missing %q in:\n%s", want, m)
		}
	}
}

// TestComplianceWarningIsAmber: a warning is its own amber badge and ranks
// worse than unknown; not running is grey and ranks above compliant only.
func TestComplianceWarningIsAmber(t *testing.T) {
	if !strings.Contains(badges(&Plan{}, verdictSafe, []Row{{Compliance: ComplianceWarning}}), "compliance-warning-"+colourAmber) ||
		!strings.Contains(badges(&Plan{}, verdictSafe, []Row{{Compliance: ComplianceNotRunning}}), "compliance-not%20running-"+colourGrey) {
		t.Fatal("badge colours")
	}
	if worstCompliance([]Row{{Compliance: ComplianceUnknown}, {Compliance: ComplianceWarning}}) != ComplianceWarning ||
		worstCompliance([]Row{{Compliance: ComplianceCompliant}, {Compliance: ComplianceNotRunning}}) != ComplianceNotRunning {
		t.Fatal("order")
	}
}

// TestAuditLogLinkOnlyWhenServed: the Audit log link appears only when the
// dashboard says it serves it, so no comment links a dead route.
func TestAuditLogLinkOnlyWhenServed(t *testing.T) {
	p := loadPlan(t, "breaking")
	if strings.Contains(RenderComment(p, commentOpts).Body, "Audit log") {
		t.Fatal("audit log linked without the capability")
	}
	o := commentOpts
	o.AuditLog = true
	if body := RenderComment(p, o).Body; !strings.Contains(body, " · [Audit log](https://pacto.acme.io/#/audit) · ") {
		t.Fatalf("no audit log link:\n%s", body)
	}
	o.DashboardURL = ""
	if strings.Contains(RenderComment(p, o).Body, "Audit log") {
		t.Fatal("audit log linked without a dashboard")
	}
}

func TestAuditLogServed(t *testing.T) {
	answers := map[string]string{"/yes/api/capabilities": `{"auditLog": true}`, "/no/api/capabilities": `{"fleet": true}`, "/bad/api/capabilities": `{`}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		a, ok := answers[r.URL.Path]
		if !ok {
			http.Error(w, "sign in", http.StatusUnauthorized)
			return
		}
		_, _ = io.WriteString(w, a)
	}))
	defer srv.Close()
	ctx := context.Background()
	if !AuditLogServed(ctx, srv.Client(), srv.URL+"/yes/") {
		t.Fatal("a dashboard serving the Audit log reads false")
	}
	for _, u := range []string{srv.URL + "/no", srv.URL + "/bad", srv.URL + "/signin", "", "javascript:x", "http://127.0.0.1:1"} {
		if AuditLogServed(ctx, srv.Client(), u) {
			t.Errorf("%q reads true", u)
		}
	}
	if AuditLogServed(nilContext(), srv.Client(), srv.URL+"/yes") {
		t.Error("a request that cannot be built reads true")
	}
}

// nilContext is a nil context, which http.NewRequestWithContext refuses.
func nilContext() context.Context { return nil }

func TestBodyUnderLimit(t *testing.T) {
	long := strings.Repeat("r", 300)
	row := func(i int) Row {
		r := Row{Service: "svc" + strconv.Itoa(i), Changed: "yes", Next: "2.0.0", Baseline: "1.0.0", Impact: Impact{Gate: impact.GateBlocked, Text: "blocked"},
			Readiness: &ReadinessDelta{}, Refusals: []refusal.Refusal{{Code: refusal.DependencyRangeBroken, Message: long}}, ConsumersTotal: 50, Changes: &Changes{}}
		for j := range 50 {
			r.Consumers = append(r.Consumers, Consumer{Service: "c" + strconv.Itoa(j), Verdict: VerdictBreaks})
			r.Changes.Breaking = append(r.Changes.Breaking, Change{Path: "p" + strconv.Itoa(j), Type: "removed", Reason: long})
		}
		return r
	}
	for _, rows := range []int{10, 3000} {
		p := &Plan{}
		for i := range rows {
			p.Rows = append(p.Rows, row(i))
		}
		body := RenderComment(p, commentOpts).Body
		if len(body) > MaxCommentBody || !strings.Contains(body, truncatedNote) || !strings.HasSuffix(body, "updated on every push</sub>\n") {
			t.Fatalf("%d rows: len %d, tail %q", rows, len(body), body[max(0, len(body)-200):])
		}
		assertDetailsBalanced(t, body)
		if rows == 10 && !strings.Contains(body, "Fix it with an agent") {
			t.Fatalf("the agent prompt went before the other sections:\n%s", body)
		}
	}
}

func TestCommentCountsMatchPlan(t *testing.T) {
	for _, name := range []string{"breaking", "multi", "hostile"} {
		p := loadPlan(t, name)
		body := RenderComment(p, commentOpts).Body
		broken, changes, refusals := map[string]bool{}, 0, 0
		for _, r := range p.Rows {
			for _, c := range r.Consumers {
				if c.Verdict == VerdictBreaks {
					broken[c.Service] = true
				}
			}
			if r.Changes != nil {
				changes += len(r.Changes.Breaking)
			}
			refusals += r.RefusalsTotal
		}
		if !strings.Contains(body, "## ✕ Breaks "+words.Count(len(broken), "consumer", "consumers")) || strings.Count(body, "- ✕ **Breaking:** ") != changes ||
			!strings.Contains(body, "<summary><b>Refusals</b> · "+strconv.Itoa(refusals)+"</summary>") {
			t.Errorf("%s: counts differ from the plan:\n%s", name, body)
		}
	}
}

func TestCommentAnnotationsAndInlineFromRows(t *testing.T) {
	c := RenderComment(loadPlan(t, "breaking"), commentOpts)
	if len(c.Annotations) != 2 || c.Annotations[0].Title != "DependencyRangeBroken" || c.Annotations[0].Path != "services/payments/pacto.yaml" ||
		c.Annotations[1].Line != 42 || c.Annotations[1].Level != "failure" {
		t.Fatalf("annotations %+v", c.Annotations)
	}
	in := c.Inline
	if len(in) != 1 || in[0].Path != "services/payments/pacto.yaml" || in[0].Line != 42 || in[0].Code != "BreakNotAnnounced" ||
		!strings.Contains(in[0].Body, "```suggestion\n    breaks:\n") {
		t.Fatalf("inline %+v", in)
	}
	p := &Plan{Rows: []Row{{Dir: ".", Impact: Impact{Gate: impact.GateUnverified}, Suggestions: []Suggestion{{File: "pacto.yaml", Line: 1, EndLine: 1, Message: "m"}}}}}
	c = RenderComment(p, commentOpts)
	if c.Annotations[0].Level != "warning" || c.Annotations[0].Title != "Pacto" || strings.Contains(c.Inline[0].Body, "suggestion") {
		t.Fatalf("no replacement: %+v %+v", c.Annotations, c.Inline)
	}
}

func TestCommentRowRefusedAndNoDashboard(t *testing.T) {
	p := &Plan{Rows: []Row{{Service: "a", Dir: "a", State: StateRefused, Reason: "no token", Impact: Impact{Gate: impact.GateUnverified, Text: "unverified"}}}}
	body := RenderComment(p, CommentOptions{RunURL: "javascript:alert(1)"}).Body
	for _, want := range []string{"## ✕ Refused: `no token`", "# Call pacto_impact from the published revision to this change", "\npacto check a\n```", "<sub>Pacto new · updated on every push</sub>"} {
		if !strings.Contains(body, want) {
			t.Errorf("missing %q in:\n%s", want, body)
		}
	}
	if strings.Contains(body, "javascript") || strings.Contains(body, "dashboard") {
		t.Errorf("unsafe link:\n%s", body)
	}
}

func TestCommentTextHelpers(t *testing.T) {
	for in, want := range map[string]string{"": "—", "a": "`a`", "a`b": "``a`b``", "`x": "`` `x ``", "a\nb": "`a b`"} {
		if got := mdCode(in); got != want {
			t.Errorf("mdCode(%q) = %q, want %q", in, got, want)
		}
	}
	if got := truncate("ab\ncd\nef", 6); got != "ab\ncd\n" {
		t.Errorf("truncate %q", got)
	}
	if linkURL("https://x/a(b)") != "https://x/a%28b%29" || linkURL("%zz") != "" || linkURL("https:///nohost") != "" {
		t.Errorf("linkURL")
	}
	if ver("1.0.0") != "1.0.0" || ver("a b") != "`a b`" {
		t.Errorf("ver")
	}
	if worstCompliance([]Row{{Compliance: ComplianceCompliant}}) != ComplianceCompliant || worstCompliance([]Row{{Compliance: ComplianceCompliant}, {}}) != ComplianceUnknown {
		t.Errorf("worstCompliance")
	}
}

func TestCommentNamesWhatTheBoundsLeftOut(t *testing.T) {
	r := Row{Service: "a", Changed: "yes", Impact: Impact{Gate: impact.GateBlocked}, Consumers: []Consumer{{Service: "c", Verdict: VerdictBreaks}}, ConsumersTotal: 60,
		Changes: &Changes{Breaking: []Change{{Path: "p", Type: "removed"}}, BreakingTotal: 51}, Refusals: []refusal.Refusal{{Code: refusal.DependencyRangeBroken}}, RefusalsTotal: 55}
	body := RenderComment(&Plan{Rows: []Row{r}}, commentOpts).Body
	for _, want := range []string{"| and 59 more in the plan artifact |", "- ✕ **Breaking:** and 50 more in the plan artifact", "And 54 more in the plan artifact.", "- ✕ **Breaking:** `p` removed\n"} {
		if !strings.Contains(body, want) {
			t.Errorf("missing %q in:\n%s", want, body)
		}
	}
	if truncate("ab", 5) != "ab" {
		t.Error("truncate cut a string that fits")
	}
}

// TestSameNameConsumersNameTheirDomain: two services sharing a name under
// two domains read as two distinct consumers in the table and the diagram.
func TestSameNameConsumersNameTheirDomain(t *testing.T) {
	r := Row{Service: "pay", Consumers: []Consumer{{Service: "web", Domain: "acme"}, {Service: "web", Domain: "other"}, {Service: "api", Domain: "acme"}}, ConsumersTotal: 3}
	table, diagram := consumersTable(r, "###"), mermaid(r)
	for _, want := range []string{"`acme/web`", "`other/web`", "| `api` |"} {
		if !strings.Contains(table, want) {
			t.Errorf("table misses %q:\n%s", want, table)
		}
	}
	if !strings.Contains(diagram, `"acme/web"`) || !strings.Contains(diagram, `"other/web"`) {
		t.Errorf("diagram:\n%s", diagram)
	}
}
