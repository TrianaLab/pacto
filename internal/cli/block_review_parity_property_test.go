package cli

import (
	"bytes"
	"encoding/json"
	"maps"
	"math/rand/v2"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/trianalab/pacto/v5/pkg/refusal"
)

// reviewEdits are the service changes the Review parity property draws
// from: each a pacto_edit field with the values it takes, the good ones
// first and then the bad ones (from bad).
var reviewEdits = map[string]struct {
	values []any
	bad    int
}{
	"summary":          {[]any{"Invoices for every order", strings.Repeat("long summary ", 20)}, 1},
	"owner":            {[]any{"billing", "payments", "", "Not A Team"}, 2},
	"workload":         {[]any{"service", "job", "nonsense"}, 2},
	"stores_data":      {[]any{true, false}, 2},
	"data_loss_impact": {[]any{"high", "low", "nonsense"}, 2},
	"add_environments": {[]any{[]any{map[string]any{"name": "pr-482", "lifetime": "temporary", "expires": "2030-01-01T00:00:00Z"}},
		[]any{map[string]any{"name": "staging"}}, []any{map[string]any{"name": "Bad Name"}}}, 2},
	"add_dependencies": {[]any{[]any{map[string]any{"name": "payments", "ref": "oci://reg.io/acme/payments", "compatibility": "^1.0.0"}},
		[]any{map[string]any{"name": "x", "compatibility": "not-a-range"}}}, 1},
	"add_interfaces":      {[]any{[]any{map[string]any{"name": "api", "type": "nonsense"}}}, 0},
	"remove_environments": {[]any{[]any{"nowhere"}}, 0},
}

// drawEdit is one generated change: one to three fields, each a bad value
// one time in five (always, for a field with no good value).
func drawEdit(r *rand.Rand, fields []string) map[string]any {
	edit := map[string]any{}
	for range 1 + r.IntN(3) {
		name := fields[r.IntN(len(fields))]
		f := reviewEdits[name]
		lo, hi := 0, f.bad
		if f.bad == 0 || (f.bad < len(f.values) && r.IntN(5) == 0) {
			lo, hi = f.bad, len(f.values)
		}
		edit[name] = f.values[lo+r.IntN(hi-lo)]
	}
	return edit
}

// reviewFinding is one entry of Before you publish: a refusal, a warning
// note or a prerequisite, by code and field.
type reviewFinding struct{ code, path string }

// TestReviewEqualsPlan (#706 B2): for generated changes to a published
// service, the dashboard's Review is `pacto block plan`'s answer. Planned
// through the CLI (its text output: the refusal it exits with, each
// "warning" line and the intent) and through POST /api/block/plan on a
// dashboard over the same kernel, the findings Review lists (the served
// refusals, the notes with warning set and the prerequisites, which are
// notes too) are exactly the CLI's, and the intent digest is the same; a
// note with a code that is no info code always warns. Publishing the
// dashboard's plan and pulling it back gives its declarations byte for
// byte: the preview is the published contract.
func TestReviewEqualsPlan(t *testing.T) {
	w, run := newRevisionWorld(t)
	svc := w.svc()
	s := newBlockSurfacesAt(t, svc, svc.BlockKernel(), w.reg)
	fields := slices.Sorted(maps.Keys(reviewEdits))
	r := rand.New(rand.NewPCG(706, 2))
	published, warned := 0, 0
	for i := range 60 {
		edit := drawEdit(r, fields)
		args := []string{"block", "plan", "service/invoices", "--registry", w.reg}
		for _, f := range slices.Sorted(maps.Keys(edit)) {
			raw, _ := json.Marshal(edit[f])
			args = append(args, "--set", f+"="+string(raw))
		}
		out, _, err := runRoot(t, s.d, nil, args...)
		cli, cliIntent := cliFindings(out)
		route := reviewRoute(t, s, map[string]any{"kind": "service", "name": "invoices", "registry": w.reg, "edit": edit})
		served := route.findings(t)
		warned += len(served)
		if !slices.Equal(cli, served) {
			t.Fatalf("change %d %v: pacto block plan warns %v, Review warns %v\n%s", i, edit, cli, served, out)
		}
		// Review refuses exactly when the CLI does, and lists the refusal the CLI exits with
		rf, refused := refusal.As(err)
		if refused != (len(route.Refusals) > 0) || refused && !slices.Contains(route.refusals(), reviewFinding{string(rf.Code), rf.Path}) {
			t.Fatalf("change %d %v: pacto block plan %v, Review refusals %v", i, edit, err, route.Refusals)
		}
		if !refused && cliIntent != route.IntentDigest {
			t.Fatalf("change %d %v: CLI intent %q, dashboard %q", i, edit, cliIntent, route.IntentDigest)
		}
		if refused || r.IntN(4) > 0 {
			continue
		}
		// the preview is what publishes: the change Review planned, signed by a person and pulled back, is its declarations
		file := filepath.Join(t.TempDir(), "plan.json")
		if out, err := run(append(args, "--out", file)...); err != nil {
			t.Fatalf("change %d: --out: %v\n%s", i, err, out)
		}
		pub, err := run(append([]string{"block", "publish", "--plan", file, "--registry", w.reg, "-o", "json"}, w.person...)...)
		var ref struct {
			Ref string `json:"ref"`
		}
		if err != nil || json.Unmarshal([]byte(pub), &ref) != nil {
			t.Fatalf("change %d: publish: %v\n%s", i, err, pub)
		}
		b, err := svc.BundleStore.Pull(t.Context(), strings.TrimPrefix(ref.Ref, "oci://"))
		if err != nil || !bytes.Equal(b.RawYAML, []byte(route.Declarations)) {
			t.Fatalf("change %d: the published %s is not the preview: %v\npublished:\n%s\npreview:\n%s", i, ref.Ref, err, b.RawYAML, route.Declarations)
		}
		published++
	}
	if published == 0 || warned == 0 {
		t.Fatalf("the generator drew %d clean changes it published and %d warnings: it no longer covers the property", published, warned)
	}
}

// cliFindings are the warnings pacto block plan's text output lists, and its
// intent.
func cliFindings(out string) ([]reviewFinding, string) {
	var got []reviewFinding
	intent := ""
	for l := range strings.Lines(out) {
		if rest, ok := strings.CutPrefix(l, "warning "); ok {
			head, _, _ := strings.Cut(rest, ":")
			code, path, _ := strings.Cut(head, " at ")
			got = append(got, reviewFinding{code, path})
		}
		if v, ok := strings.CutPrefix(strings.TrimSpace(l), "intent: "); ok {
			intent = v
		}
	}
	return sortedFindings(got), intent
}

// reviewAnswer is POST /api/block/plan's answer as Review reads it.
type reviewAnswer struct {
	Declarations string            `json:"declarations"`
	IntentDigest string            `json:"intentDigest"`
	Refusals     []refusal.Refusal `json:"refusals"`
	Notes        []struct {
		Code    string `json:"code"`
		Path    string `json:"path"`
		Warning bool   `json:"warning"`
	} `json:"notes"`
}

// findings are the entries Review lists under Before you publish, and it
// fails the test on a note whose code is no info code that does not warn.
func (a reviewAnswer) findings(t *testing.T) []reviewFinding {
	t.Helper()
	var got []reviewFinding
	for _, n := range a.Notes {
		if e, ok := refusal.Lookup(refusal.Code(n.Code)); (!ok || e.Family != refusal.FamilyInfo) && !n.Warning {
			t.Fatalf("note %s at %s is no info note and does not warn", n.Code, n.Path)
		}
		if n.Warning {
			got = append(got, reviewFinding{n.Code, cmpPath(n.Path)})
		}
	}
	return sortedFindings(got)
}

func (a reviewAnswer) refusals() []reviewFinding {
	var got []reviewFinding
	for _, r := range a.Refusals {
		got = append(got, reviewFinding{string(r.Code), r.Path})
	}
	return got
}

func cmpPath(p string) string {
	if p == "" {
		return "(root)"
	}
	return p
}

func sortedFindings(f []reviewFinding) []reviewFinding {
	slices.SortFunc(f, func(a, b reviewFinding) int { return strings.Compare(a.code+" "+a.path, b.code+" "+b.path) })
	return f
}

func reviewRoute(t *testing.T, s *blockSurfaces, body map[string]any) reviewAnswer {
	t.Helper()
	data, _ := json.Marshal(body)
	r := httptest.NewRequest(http.MethodPost, "/api/block/plan", bytes.NewReader(data))
	r.Header.Set("Content-Type", "application/json")
	rec := httptest.NewRecorder()
	s.http.ServeHTTP(rec, r)
	var a reviewAnswer
	if (rec.Code != http.StatusOK && rec.Code != http.StatusUnprocessableEntity) || json.Unmarshal(rec.Body.Bytes(), &a) != nil {
		t.Fatalf("POST /api/block/plan %s: %d %s", data, rec.Code, rec.Body)
	}
	return a
}
