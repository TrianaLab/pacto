package recipe

import (
	"bytes"
	"context"
	"errors"
	"slices"
	"strings"
	"testing"

	"github.com/trianalab/pacto/v5/pkg/block"
	"github.com/trianalab/pacto/v5/pkg/refusal"
)

const schema = `{"type":"object","properties":{
 "domain":{"type":"string"},
 "region":{"type":"string","default":"eu-1"},
 "token":{"type":"string","writeOnly":true}}}`

const steps = "# Set up pacto-k3s on generic\n\nIntro text.\n\n" +
	"1. Create the host\n   in ${region}:\n\n   ```bash\n   mkhost --region ${region} \\\n     --name ${domain}\n   ```\n\n" +
	"1. Accept the terms in the console:\n\n   ```bash no-run\n   open https://console.example\n   ```\n\n" +
	"1. Start the tunnel:\n\n   ```bash\n   tunnel run --token \"${token}\"\n   ```\n\n" +
	"## Risks\n\n- The host can run out of capacity.\n- The tunnel token expires.\n\n" +
	"## Check the setup\n\n```bash\nkubectl get nodes\n```\n"

func doc() block.SetupDoc {
	return block.SetupDoc{Provider: "generic", Steps: steps, Readiness: []string{"setup-host"}}
}

func parse(t *testing.T, inputs map[string]string) Plan {
	t.Helper()
	t.Setenv("token", "s3cret-value")
	p, err := Parse(doc(), []byte(schema), inputs)
	if err != nil {
		t.Fatal(err)
	}
	return p
}

func isRefusal(err error, code refusal.Code) bool {
	r, ok := refusal.As(err)
	return ok && r.Code == code
}

func TestParseOrdersStepsByList(t *testing.T) {
	p := parse(t, map[string]string{"domain": "a.example"})
	var titles []string
	for i, s := range p.Steps {
		if s.N != i+1 {
			t.Errorf("step %d has N %d", i, s.N)
		}
		titles = append(titles, s.Title)
	}
	want := []string{"Create the host in ${region}:", "Accept the terms in the console:", "Start the tunnel:"}
	if !slices.Equal(titles, want) || p.Provider != "generic" || !slices.Equal(p.Readiness, []string{"setup-host"}) {
		t.Fatalf("%q %+v", titles, p)
	}
}

func TestParseSubstitutesInputs(t *testing.T) {
	p := parse(t, map[string]string{"domain": "a.example"})
	if got := p.Steps[0].Command; got != "mkhost --region eu-1 \\\n  --name a.example" {
		t.Fatalf("%q", got)
	}
	if p.Inputs["domain"] != "a.example" || p.Inputs["region"] != "eu-1" {
		t.Fatalf("%v", p.Inputs)
	}
	// A secret stays a reference the shell reads from the environment.
	if got := p.Steps[2].Command; got != `tunnel run --token "${token}"` {
		t.Fatalf("%q", got)
	}
	if _, err := Parse(doc(), []byte(schema), map[string]string{"domain": "a; rm -rf /"}); !isRefusal(err, refusal.ArgumentInvalid) {
		t.Fatalf("a value with shell syntax: %v", err)
	}
	if _, err := Parse(doc(), []byte(schema), map[string]string{"domain": "a", "nope": "x"}); !isRefusal(err, refusal.ArgumentInvalid) {
		t.Fatalf("an input the schema does not name: %v", err)
	}
	if _, err := Parse(doc(), []byte(schema), map[string]string{"domain": "a", "token": "x"}); !isRefusal(err, refusal.ArgumentInvalid) {
		t.Fatalf("a secret passed by value: %v", err)
	}
}

func TestParseMissingInputIsArgumentInvalid(t *testing.T) {
	t.Setenv("token", "x")
	_, err := Parse(doc(), []byte(schema), nil)
	if !isRefusal(err, refusal.ArgumentInvalid) || !strings.Contains(err.Error(), "domain") {
		t.Fatalf("missing domain: %v", err)
	}
}

func TestParsePlansWithoutSecretsRunRefusesThem(t *testing.T) {
	t.Setenv("token", "")
	p, err := Parse(doc(), []byte(schema), map[string]string{"domain": "a"})
	if err != nil || p.Inputs["token"] != "<from env token>" {
		t.Fatalf("a planner without the secret must still plan: %v %v", err, p.Inputs)
	}
	ran := 0
	r := Runner{Exec: func(context.Context, string) error { ran++; return nil }}
	if _, err := r.Run(t.Context(), p, 1); !isRefusal(err, refusal.ArgumentInvalid) || !strings.Contains(err.Error(), "token") || ran != 0 {
		t.Fatalf("missing secret at run time: %v, %d steps ran", err, ran)
	}
}

func TestParseRunsOnlyBashFences(t *testing.T) {
	for name, md := range map[string]string{
		"yaml fence":     "1. Write values:\n\n   ```yaml\n   a: b\n   ```\n",
		"untagged fence": "1. Run:\n\n   ```\n   ls\n   ```\n",
		"two fences":     "1. Accept:\n\n   ```bash no-run\n   open x\n   ```\n\n   ```bash\n   rm x\n   ```\n",
	} {
		_, err := Parse(block.SetupDoc{Steps: md}, nil, nil)
		if !isRefusal(err, refusal.ArgumentInvalid) || !strings.Contains(err.Error(), "step 1") {
			t.Errorf("%s: %v", name, err)
		}
	}
	// A fence outside the list, such as the setup check, is never a step.
	p, err := Parse(block.SetupDoc{Steps: "1. Run:\n\n   ```bash\n   ls\n   ```\n\n## Check the setup\n\n```console\n$ ls\n```\n"}, nil, nil)
	if err != nil || len(p.Steps) != 1 || p.Steps[0].Command != "ls" || p.Steps[0].NoRun {
		t.Fatalf("%v %+v", err, p.Steps)
	}
}

func TestParseNoRunFenceIsShownNotRun(t *testing.T) {
	p := parse(t, map[string]string{"domain": "a"})
	if !p.Steps[1].NoRun || p.Steps[0].NoRun || p.Steps[1].Command != "open https://console.example" {
		t.Fatalf("%+v", p.Steps)
	}
	var ran []string
	r := Runner{Exec: func(_ context.Context, sh string) error { ran = append(ran, sh); return nil }}
	if done, err := r.Run(t.Context(), p, 1); err != nil || done != 3 || len(ran) != 2 || slices.Contains(ran, p.Steps[1].Command) {
		t.Fatalf("%d %v %q", done, err, ran)
	}
	var out bytes.Buffer
	p.Render(&out)
	if !strings.Contains(out.String(), "open https://console.example") {
		t.Fatal(out.String())
	}
}

func TestParseCollectsRisks(t *testing.T) {
	p := parse(t, map[string]string{"domain": "a"})
	want := []string{"- The host can run out of capacity.", "- The tunnel token expires."}
	if !slices.Equal(p.Risks, want) {
		t.Fatalf("%q", p.Risks)
	}
}

// TestRisksNeedNoInputs: a target's risks read with no input given, so the
// targets list before a person picks one; a malformed file is refused.
func TestRisksNeedNoInputs(t *testing.T) {
	got, err := Risks(doc())
	if want := []string{"- The host can run out of capacity.", "- The tunnel token expires."}; err != nil || !slices.Equal(got, want) {
		t.Fatalf("%q %v", got, err)
	}
	if _, err := Risks(block.SetupDoc{Steps: "1. Two fences\n\n```bash\na\n```\n```bash\nb\n```\n"}); !isRefusal(err, refusal.ArgumentInvalid) {
		t.Fatalf("malformed: %v", err)
	}
}

func TestRenderNeverPrintsSecretValues(t *testing.T) {
	p := parse(t, map[string]string{"domain": "a"})
	if p.Inputs["token"] != "<from env token>" {
		t.Fatalf("%v", p.Inputs)
	}
	var out bytes.Buffer
	p.Render(&out)
	s := out.String()
	if strings.Contains(s, "s3cret-value") || !strings.Contains(s, "<from env token>") || !strings.Contains(s, "The tunnel token expires.") {
		t.Fatal(s)
	}
}

func TestRunStopsAtFirstFailureAndNamesResume(t *testing.T) {
	p := parse(t, map[string]string{"domain": "a"})
	p.Steps[1].NoRun = false
	var ran []int
	r := Runner{Exec: func(_ context.Context, sh string) error {
		ran = append(ran, len(ran)+1)
		if len(ran) == 2 {
			return errors.New("out of host capacity")
		}
		return nil
	}}
	var out bytes.Buffer
	r.Out = &out
	done, err := r.Run(t.Context(), p, 1)
	if done != 1 || err == nil || !strings.Contains(err.Error(), "--from 2") || !strings.Contains(err.Error(), "out of host capacity") || len(ran) != 2 {
		t.Fatalf("%d %v %v", done, err, ran)
	}
	if !strings.Contains(out.String(), "Create the host") {
		t.Fatal(out.String())
	}
}

func TestRunFromSkipsDoneSteps(t *testing.T) {
	p := parse(t, map[string]string{"domain": "a"})
	var ran []string
	r := Runner{Exec: func(_ context.Context, sh string) error { ran = append(ran, sh); return nil }}
	done, err := r.Run(t.Context(), p, 3)
	if err != nil || done != 3 || !slices.Equal(ran, []string{p.Steps[2].Command}) {
		t.Fatalf("%d %v %q", done, err, ran)
	}
	for _, from := range []int{0, 5} {
		if _, err := r.Run(t.Context(), p, from); !isRefusal(err, refusal.ArgumentInvalid) {
			t.Errorf("from %d: %v", from, err)
		}
	}
}

func TestParseSchemaNotJSONIsContractInvalid(t *testing.T) {
	if _, err := Parse(doc(), []byte("{"), nil); !isRefusal(err, refusal.ContractInvalid) {
		t.Fatalf("%v", err)
	}
}

func TestRenderShowsTheDigest(t *testing.T) {
	p := parse(t, map[string]string{"domain": "a"})
	p.Digest = "sha256:abc"
	var out bytes.Buffer
	p.Render(&out)
	if !strings.Contains(out.String(), "Digest: sha256:abc\n") {
		t.Fatal(out.String())
	}
}

// TestRenderShowsTheEstimate: the known monthly total, each allowance's
// share and every unknown cost are in the text a person reviews.
func TestRenderShowsTheEstimate(t *testing.T) {
	p := parse(t, map[string]string{"domain": "a"})
	p.Estimate = &block.Estimate{Currency: "USD", Unknown: []string{"k3s/hetzner: priced in EUR, the budget is in USD"},
		Allowances: []block.AllowanceUse{{Provider: "oracle", Metric: "a1-gb-hours", Limit: 9000, Used: 8760, Source: "https://o.test/free", Checked: "2026-12-20"}}}
	var out bytes.Buffer
	p.Render(&out)
	for _, want := range []string{"Estimate: 0 USD a month\n", "  oracle a1-gb-hours: 8760 of 9000 a month (https://o.test/free, checked 2026-12-20)\n",
		"  unknown cost: k3s/hetzner: priced in EUR, the budget is in USD\n"} {
		if !strings.Contains(out.String(), want) {
			t.Errorf("no %q in\n%s", want, out.String())
		}
	}
}
