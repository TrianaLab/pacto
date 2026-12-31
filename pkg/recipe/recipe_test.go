package recipe

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"math/rand/v2"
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
	"## Creates\n\n- One host.\n\n" +
	"## Risks\n\n- The host can run out of capacity.\n- The tunnel token expires.\n\n" +
	"## Check the setup\n\n```bash\nkubectl get nodes --context ${region}\n```\n\nWhen it answers, mark the readiness claim `setup-host` done.\n"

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
		if !isRefusal(err, refusal.ArgumentInvalid) || !strings.Contains(err.Error(), "Step 1") {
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

// whenSchema and whenSteps are a setup file whose steps depend on inputs:
// step 2 runs only with domain, step 3 only without it, step 4 always.
const whenSchema = `{"type":"object","properties":{
 "domain":{"type":"string"},
 "region":{"type":"string","default":"eu-1"},
 "auth":{"type":"string","default":"security_token","enum":["security_token"]},
 "tunnel":{"type":"string","writeOnly":true},
 "always":{"type":"string","writeOnly":true}}}`

const whenSteps = "1. Create the host in ${region}\n\n   ```bash\n   mkhost ${region} \"${always}\"\n   ```\n\n" +
	"1. Make the tunnel in the console\n\n   ```bash no-run when=domain\n   open ${domain}\n   ```\n\n" +
	"1. Open 443\n\n   ```bash when=!domain\n   open443\n   ```\n\n" +
	"1. Run the tunnel\n\n   ```bash when=domain\n   tunnel ${domain} \"${tunnel}\"\n   ```\n\n" +
	"1. Install\n\n   ```bash\n   install\n   ```\n"

func whenParse(t *testing.T, inputs map[string]string) Plan {
	t.Helper()
	p, err := Parse(block.SetupDoc{Provider: "oracle", Steps: whenSteps}, []byte(whenSchema), inputs)
	if err != nil {
		t.Fatal(err)
	}
	return p
}

func stepNs(steps []Step) []int {
	var ns []int
	for _, s := range steps {
		ns = append(ns, s.N)
	}
	return ns
}

func TestParseDropsStepsWhoseConditionIsFalse(t *testing.T) {
	if got := stepNs(whenParse(t, nil).Steps); !slices.Equal(got, []int{1, 3, 5}) {
		t.Fatalf("without domain: %v", got)
	}
	p := whenParse(t, map[string]string{"domain": "a.example"})
	if got := stepNs(p.Steps); !slices.Equal(got, []int{1, 2, 4, 5}) || p.Steps[1].When != "domain" || !p.Steps[1].NoRun {
		t.Fatalf("with domain: %+v", p.Steps)
	}
	if got := stepNs(p.Dropped); !slices.Equal(got, []int{3}) || p.Dropped[0].When != "!domain" || p.Dropped[0].Command != "" {
		t.Fatalf("dropped: %+v", p.Dropped)
	}
}

func TestParseWhenNotTakesEmptyAsFalse(t *testing.T) {
	if got := stepNs(whenParse(t, map[string]string{"domain": ""}).Steps); !slices.Equal(got, []int{1, 3, 5}) {
		t.Fatalf("an empty domain must count as unset: %v", got)
	}
}

func TestParseDroppedStepNeedsNoInput(t *testing.T) {
	// ${domain} sits only in steps that need domain, so the default path
	// plans with no domain at all.
	p := whenParse(t, nil)
	for _, s := range p.Steps {
		if strings.Contains(s.Command, "${domain}") || strings.Contains(s.Command, "tunnel") {
			t.Fatalf("a dropped step leaked: %+v", s)
		}
	}
}

func TestParseWhenNamesAKnownInput(t *testing.T) {
	for name, md := range map[string]string{
		"unknown input":  "1. Run\n\n   ```bash when=nope\n   ls\n   ```\n",
		"secret input":   "1. Run\n\n   ```bash when=tunnel\n   ls\n   ```\n",
		"two conditions": "1. Run\n\n   ```bash when=domain when=region\n   ls\n   ```\n",
		"unknown tag":    "1. Run\n\n   ```bash once\n   ls\n   ```\n",
	} {
		if _, err := Parse(block.SetupDoc{Steps: md}, []byte(whenSchema), nil); !isRefusal(err, refusal.ArgumentInvalid) {
			t.Errorf("%s: %v", name, err)
		}
	}
}

// TestParseRefusesAValueTheSchemaRefuses: an input is held to its schema
// node, so an enum's reason reaches the person (auth=api_key).
func TestParseRefusesAValueTheSchemaRefuses(t *testing.T) {
	_, err := Parse(block.SetupDoc{Steps: whenSteps}, []byte(whenSchema), map[string]string{"auth": "api_key"})
	if !isRefusal(err, refusal.ArgumentInvalid) || !strings.Contains(err.Error(), "auth") {
		t.Fatalf("%v", err)
	}
}

func TestRunChecksOnlySecretsKeptStepsRead(t *testing.T) {
	t.Setenv("always", "x")
	t.Setenv("tunnel", "")
	p := whenParse(t, nil)
	if _, ok := p.Inputs["tunnel"]; ok {
		t.Fatalf("the default path asks for the tunnel secret: %v", p.Inputs)
	}
	r := Runner{Exec: func(context.Context, string) error { return nil }}
	if _, err := r.Run(t.Context(), p, 1); err != nil {
		t.Fatalf("a secret only a dropped step reads blocked the run: %v", err)
	}
	if p := whenParse(t, map[string]string{"domain": "a"}); p.Inputs["tunnel"] != "<from env tunnel>" {
		t.Fatalf("the tunnel path forgot its secret: %v", p.Inputs)
	}
}

func TestRunFromIsTheFileNumber(t *testing.T) {
	t.Setenv("always", "x")
	t.Setenv("tunnel", "x")
	p := whenParse(t, map[string]string{"domain": "a"}) // steps 1 2 4 5, step 3 dropped
	var ran []string
	r := Runner{Exec: func(_ context.Context, sh string) error { ran = append(ran, sh); return nil }}
	done, err := r.Run(t.Context(), p, 4)
	if err != nil || done != 5 || !slices.Equal(ran, []string{`tunnel a "${tunnel}"`, "install"}) {
		t.Fatalf("%d %v %q", done, err, ran)
	}
	ran = nil
	if _, err := r.Run(t.Context(), p, 3); err != nil || len(ran) != 2 {
		t.Fatalf("--from a dropped step resumes at the next kept one: %v %q", err, ran)
	}
	r.Exec = func(_ context.Context, sh string) error {
		if sh == "install" {
			return errors.New("boom")
		}
		return nil
	}
	if done, err := r.Run(t.Context(), p, 1); done != 4 || err == nil || !strings.Contains(err.Error(), "--from 5") {
		t.Fatalf("%d %v", done, err)
	}
	r.Exec = func(_ context.Context, sh string) error {
		if strings.HasPrefix(sh, "tunnel") {
			return errors.New("boom")
		}
		return nil
	}
	if done, err := r.Run(t.Context(), p, 1); done != 2 || err == nil || !strings.Contains(err.Error(), "--from 4") {
		t.Fatalf("a failure after a dropped step names it done: %d %v", done, err)
	}
	if _, err := r.Run(t.Context(), p, 6); !isRefusal(err, refusal.ArgumentInvalid) {
		t.Fatalf("from past the last step: %v", err)
	}
}

func TestRenderNamesDroppedSteps(t *testing.T) {
	var out bytes.Buffer
	whenParse(t, nil).Render(&out)
	for _, want := range []string{"  (step 2 is run only with domain)\n", "  (step 4 is run only with domain)\n", "  3. Open 443\n"} {
		if !strings.Contains(out.String(), want) {
			t.Errorf("no %q in\n%s", want, out.String())
		}
	}
	out.Reset()
	whenParse(t, map[string]string{"domain": "a"}).Render(&out)
	if !strings.Contains(out.String(), "  (step 3 is run only without domain)\n") {
		t.Error(out.String())
	}
}

// TestWhenProperty is the class test of input-dependent steps: for
// generated setup files and inputs, every kept step's condition holds, no
// dropped step runs, the plan asks for no secret outside the kept steps and
// each step keeps its number in the file.
func TestWhenProperty(t *testing.T) {
	const sch = `{"type":"object","properties":{"a":{"type":"string"},"b":{"type":"string"},"s":{"type":"string","writeOnly":true},"t":{"type":"string","writeOnly":true}}}`
	rng := rand.New(rand.NewPCG(7, 706))
	for range 500 {
		md, gens, in := genWhenSetup(rng)
		p, err := Parse(block.SetupDoc{Steps: md}, []byte(sch), in)
		if err != nil {
			t.Fatalf("%v\n%s", err, md)
		}
		asked := checkWhenSteps(t, p, gens, in, md)
		for _, sec := range []string{"s", "t"} {
			if _, ok := p.Inputs[sec]; ok != asked[sec] {
				t.Fatalf("secret %s asked %v, read by a kept step %v\n%s", sec, ok, asked[sec], md)
			}
			t.Setenv(sec, "x")
		}
		checkWhenRun(t, p)
	}
}

// whenGen is one generated step: its condition and the secret it reads.
type whenGen struct{ cond, secret string }

// genWhenSetup is a random setup file of 1 to 8 steps, each with a random
// condition and secret, and random inputs a and b.
func genWhenSetup(rng *rand.Rand) (string, []whenGen, map[string]string) {
	conds := []string{"", "when=a", "when=!a", "when=b", "when=!b"}
	secrets := []string{"", "s", "t"}
	var md strings.Builder
	var gens []whenGen
	for i := range 1 + rng.IntN(8) {
		g := whenGen{conds[rng.IntN(len(conds))], secrets[rng.IntN(len(secrets))]}
		gens = append(gens, g)
		body := fmt.Sprintf("cmd%d", i+1)
		if g.secret != "" {
			body += ` "${` + g.secret + `}"`
		}
		fmt.Fprintf(&md, "1. Step %d\n\n   ```bash %s\n   %s\n   ```\n\n", i+1, g.cond, body)
	}
	in := map[string]string{}
	for _, k := range []string{"a", "b"} {
		if rng.IntN(2) == 0 {
			in[k] = "v"
		}
	}
	return md.String(), gens, in
}

// checkWhenSteps holds every step to its number and its condition, and
// returns the secrets the kept steps read.
func checkWhenSteps(t *testing.T, p Plan, gens []whenGen, in map[string]string, md string) map[string]bool {
	t.Helper()
	holds := func(c string) bool {
		name, neg := strings.CutPrefix(strings.TrimPrefix(c, "when="), "!")
		return c == "" || (in[name] != "") != neg
	}
	all := append(slices.Clone(p.Steps), p.Dropped...)
	slices.SortFunc(all, func(x, y Step) int { return x.N - y.N })
	if len(all) != len(gens) {
		t.Fatalf("%d steps of %d", len(all), len(gens))
	}
	kept := map[int]bool{}
	for _, s := range p.Steps {
		kept[s.N] = true
	}
	asked := map[string]bool{}
	for i, s := range all {
		g := gens[i]
		if s.N != i+1 || kept[s.N] != holds(g.cond) {
			t.Fatalf("step %d (%q): N %d, kept %v\n%s", i+1, g.cond, s.N, kept[s.N], md)
		}
		if kept[s.N] && g.secret != "" {
			asked[g.secret] = true
		}
	}
	return asked
}

// checkWhenRun runs p and holds what ran to its kept steps, in order.
func checkWhenRun(t *testing.T, p Plan) {
	t.Helper()
	if len(p.Steps) == 0 {
		return
	}
	var ran []string
	r := Runner{Exec: func(_ context.Context, sh string) error { ran = append(ran, sh); return nil }}
	if _, err := r.Run(t.Context(), p, 1); err != nil {
		t.Fatal(err)
	}
	for i, sh := range ran {
		if sh != p.Steps[i].Command {
			t.Fatalf("ran %q, a step the plan did not keep", sh)
		}
	}
	if len(ran) != len(p.Steps) {
		t.Fatalf("ran %d of %d kept steps", len(ran), len(p.Steps))
	}
}

// An input is a string on the command line; the schema judges the value its
// type asks for, so --input instances=3 meets an integer property.
func TestParseReadsInputsByTheirSchemaType(t *testing.T) {
	const typedSchema = `{"type":"object","properties":{
 "domain":{"type":"string"},
 "instances":{"type":"integer","minimum":1},
 "multiAz":{"type":"boolean"},
 "region":{"type":"string","default":"eu-1"},
 "token":{"type":"string","writeOnly":true}}}`
	ok := map[string]string{"domain": "a", "instances": "3", "multiAz": "true"}
	if _, err := Parse(doc(), []byte(typedSchema), ok); err != nil {
		t.Fatal(err)
	}
	for name, v := range map[string]string{"instances": "0", "multiAz": "yes", "domain": "3x"} {
		in := map[string]string{"domain": "a", name: v}
		_, err := Parse(doc(), []byte(typedSchema), in)
		if name == "domain" {
			if err != nil {
				t.Fatalf("a string property takes %q: %v", v, err)
			}
			continue
		}
		if !isRefusal(err, refusal.ArgumentInvalid) {
			t.Fatalf("%s=%s: %v", name, v, err)
		}
	}
}

// TestNeedsIsWhatAPlanWithNoInputAsks: Needs names the inputs the kept steps
// read with no default (domain), each secret they read as <from env NAME>
// and nothing a dropped step or only a condition reads.
func TestNeedsIsWhatAPlanWithNoInputAsks(t *testing.T) {
	md := "1. A\n\n   ```bash\n   a ${region} ${domain} \"${token}\"\n   ```\n\n" +
		"1. B\n\n   ```bash when=domain\n   b ${other}\n   ```\n\n" +
		"1. C\n\n   ```bash when=!other\n   c ${domain}\n   ```\n"
	sc := `{"type":"object","properties":{"domain":{"type":"string"},"other":{"type":"string"},
	 "region":{"type":"string","default":"eu-1"},"token":{"type":"string","writeOnly":true}}}`
	got, err := Needs(block.SetupDoc{Provider: "generic", Steps: md}, []byte(sc))
	if err != nil {
		t.Fatal(err)
	}
	if want := []string{"domain", "<from env token>"}; !slices.Equal(got, want) {
		t.Fatalf("needs %q, want %q", got, want)
	}
	if _, err := Needs(block.SetupDoc{Steps: "1. A\n\n   ```sh\n   a\n   ```\n"}, []byte(sc)); !isRefusal(err, refusal.ArgumentInvalid) {
		t.Fatalf("a fence the recipe cannot run: %v", err)
	}
}

// TestPlanCarriesTheSetupCheck: the first fence under "## Check the setup"
// is the plan's Check with its inputs filled, never a step, and Render and
// RenderCheck end with it and say the setup is done, never with a
// readiness claim id a person cannot place.
func TestPlanCarriesTheSetupCheck(t *testing.T) {
	p := parse(t, map[string]string{"domain": "a.example", "region": "eu-9"})
	if p.Check != "kubectl get nodes --context eu-9" || len(p.Steps) != 3 {
		t.Fatalf("%q %+v", p.Check, p.Steps)
	}
	var out bytes.Buffer
	p.RenderCheck(&out)
	if want := "\nOnce every step is done, check the setup and sign in:\n  kubectl get nodes --context eu-9\nWhen the check answers, the setup is done.\n"; out.String() != want {
		t.Fatalf("%q", out.String())
	}
	if p, err := Parse(block.SetupDoc{Steps: "1. Run:\n\n   ```bash\n   ls\n   ```\n"}, nil, nil); err != nil || p.Check != "" {
		t.Fatalf("%v %q", err, p.Check)
	}
}

// TestRenderSaysWhatItCreatesFirst (cold test W14): the "## Creates"
// lines show before the steps, so a person learns what a plan creates
// before reading its shell, and they are never steps.
func TestRenderSaysWhatItCreatesFirst(t *testing.T) {
	p := parse(t, map[string]string{"domain": "a.example"})
	if !slices.Equal(p.Creates, []string{"- One host."}) || len(p.Steps) != 3 {
		t.Fatalf("%q %d steps", p.Creates, len(p.Steps))
	}
	var out bytes.Buffer
	p.Render(&out)
	c, st := strings.Index(out.String(), "\nCreates:\n  - One host.\n"), strings.Index(out.String(), "\nSteps:\n")
	if c < 0 || st < c {
		t.Fatalf("Creates is not before Steps:\n%s", out.String())
	}
}
