package block

import (
	"encoding/json"
	"reflect"
	"strings"
	"testing"

	"github.com/trianalab/pacto/v5/pkg/refusal"
)

// TestEveryCorrectedNextIsOneTypedCall (unified audit R12-34, RC18): for
// every refusal code a corrected call fixes, at a field of every schema
// type, on a kind whose edit sets paths and on one that takes values, the
// CLI next parses as shell words into pacto block plan, its --set and
// --values-json carry exactly the arguments the MCP next carries, each
// placeholder has the field's type (a list for an array), and no next
// reads <redacted>.
func TestEveryCorrectedNextIsOneTypedCall(t *testing.T) {
	changes := []Change{
		{Kind: KindOffering, Name: "pg", Registry: "reg.io/acme", Edit: &Edit{Set: map[string]any{"adapter": "reg.io/acme/rds@sha256:1"}}},
		{Kind: KindService, Name: "pay", Registry: "reg.io/acme", Edit: &Edit{Values: map[string]any{"class": "small"}}},
	}
	checked := 0
	for _, c := range changes {
		for _, code := range refusal.CodesOf(refusal.FamilyParameters) {
			for typ, want := range map[string]any{"string": ValuePlaceholder, "array": []any{ValuePlaceholder}, "object": map[string]any{}} {
				path := "adapterValues.securityGroups"
				if c.Edit.Values != nil {
					path = "values.securityGroups"
				}
				p := Plan{Refusals: []refusal.Refusal{*refusal.New(code, path, "securityGroups").WithType(typ)}}
				corrected(c, &p, nil)
				got := p.Refusals[0]
				if want, _ := SchemaRead(c.Kind, c.Registry); !got.Corrected || got.CLI == want {
					continue // a correction that sets nothing new reads the kind's fields (R16-13)
				}
				checked++
				cli, mcp := cliArgs(t, got.CLI), mcpArgs(t, got.MCP)
				if !reflect.DeepEqual(cli, mcp) {
					t.Errorf("%s %s %s: the CLI next sets %v, the MCP next %v\n%s\n%s", c.Kind, code, typ, cli, mcp, got.CLI, got.MCP)
				}
				if strings.Contains(got.CLI+got.MCP, refusal.Redacted) {
					t.Errorf("%s %s: a next reads %s", c.Kind, code, refusal.Redacted)
				}
				if code == refusal.ParameterRequired && !reflect.DeepEqual(cli["securityGroups"], want) {
					t.Errorf("%s %s: the placeholder of a %s field is %#v", c.Kind, code, typ, cli["securityGroups"])
				}
			}
		}
	}
	if checked < 2*len(refusal.CodesOf(refusal.FamilyParameters)) {
		t.Fatalf("only %d corrected nexts checked", checked)
	}
}

// cliArgs is what a pacto block plan next sets: each --set path (its
// value read as JSON, else as a string) and each --values-json field, by
// their last path step.
func cliArgs(t *testing.T, cli string) map[string]any {
	t.Helper()
	words := shellWords(cli)
	if len(words) < 3 || words[0] != "pacto" || words[1] != "block" || words[2] != "plan" {
		t.Fatalf("no pacto block plan: %q", cli)
	}
	out := map[string]any{}
	for i := 3; i < len(words)-1; i++ {
		switch words[i] {
		case "--set":
			k, v, _ := strings.Cut(words[i+1], "=")
			var val any = v
			_ = json.Unmarshal([]byte(v), &val)
			out[last(k)] = val
		case "--values-json":
			var m map[string]any
			if err := json.Unmarshal([]byte(words[i+1]), &m); err != nil {
				t.Fatalf("%q: %v", cli, err)
			}
			for k, v := range m {
				out[k] = v
			}
		}
	}
	return out
}

// mcpArgs is what a pacto_block_plan next sets: its edit paths and its
// values, by their last path step.
func mcpArgs(t *testing.T, mcp string) map[string]any {
	t.Helper()
	var call struct {
		Edit   map[string]any `json:"edit"`
		Values map[string]any `json:"values"`
	}
	if err := json.Unmarshal([]byte(strings.TrimPrefix(mcp, "pacto_block_plan ")), &call); err != nil {
		t.Fatalf("%q: %v", mcp, err)
	}
	out := map[string]any{}
	for k, v := range call.Edit {
		out[last(k)] = v
	}
	for k, v := range call.Values {
		out[k] = v
	}
	return out
}

func last(path string) string { return path[strings.LastIndex(path, ".")+1:] }

// shellWords splits s as a POSIX shell splits the words refusal.ShellQuote
// writes: single quotes, a backslash outside them, blanks between words.
func shellWords(s string) []string {
	var out []string
	var w strings.Builder
	in, quoted := false, false
	for i := 0; i < len(s); i++ {
		switch ch := s[i]; {
		case in && ch == '\'':
			in = false
		case in:
			w.WriteByte(ch)
		case ch == '\'':
			in, quoted = true, true
		case ch == '\\' && i+1 < len(s):
			i++
			w.WriteByte(s[i])
		case ch == ' ':
			if w.Len() > 0 || quoted {
				out = append(out, w.String())
			}
			w.Reset()
			quoted = false
		default:
			w.WriteByte(ch)
		}
	}
	if w.Len() > 0 || quoted {
		out = append(out, w.String())
	}
	return out
}

// TestAValueTheCheckRefusedIsCorrected (unified audit R16-13): a value of
// a document the check refused ArgumentInvalid with the catalog's words is
// the caller's call with it set, and a correction that sets nothing the
// call does not hold is never the refused call again: it reads the kind's
// fields.
func TestAValueTheCheckRefusedIsCorrected(t *testing.T) {
	e, _ := refusal.Lookup(refusal.ArgumentInvalid)
	c := Change{Kind: KindSource, Name: "s", Registry: "reg.io/acme", Edit: &Edit{Values: map[string]any{}}}
	p := Plan{Refusals: []refusal.Refusal{*refusal.New(refusal.ArgumentInvalid, "values.type", "no source type")}}
	p.Refusals[0].CLI = e.Next
	corrected(c, &p, nil)
	if got := p.Refusals[0].CLI; got != `pacto block plan source/s --values-json '{"type":"<value>"}' --registry reg.io/acme` {
		t.Errorf("corrected: %s", got)
	}
	c.Edit.Values = map[string]any{"type": ValuePlaceholder}
	p = Plan{Refusals: []refusal.Refusal{*refusal.New(refusal.ArgumentInvalid, "values.type", "no source type")}}
	p.Refusals[0].CLI = e.Next
	corrected(c, &p, nil)
	if want, _ := SchemaRead(KindSource, "reg.io/acme"); p.Refusals[0].CLI != want {
		t.Errorf("the refused call again: %s", p.Refusals[0].CLI)
	}
}
