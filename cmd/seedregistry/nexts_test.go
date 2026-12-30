package main

import (
	"bytes"
	"encoding/json"
	"regexp"
	"strings"
	"testing"

	mcpsdk "github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/trianalab/pacto/v5/internal/sandbox"
	"github.com/trianalab/pacto/v5/internal/testutil"
	"github.com/trianalab/pacto/v5/pkg/block"
	"github.com/trianalab/pacto/v5/pkg/refusal"
)

// runLine runs one pacto command line against the seed and answers its
// output and its refusal (an error that is no refusal reads as one of code
// "error", so a caller never mistakes it for success).
func runLine(t *testing.T, line string) (string, *refusal.Refusal) {
	t.Helper()
	var out bytes.Buffer
	err := pacto(t.Context(), &out, testutil.ShellWords(strings.TrimPrefix(line, "pacto "))...)
	if err == nil {
		return out.String(), nil
	}
	if r, ok := refusal.As(err); ok {
		return out.String(), r
	}
	return out.String(), &refusal.Refusal{Code: "error", Message: err.Error()}
}

// checkRefusalNextsRun (unified audit R14-30, RC18): each refusal the
// round found with a next step that sent the reader nowhere is refused with
// a next step that runs as written against the seed and reaches either
// success or another refusal, never the same one again; the closest value
// is one close by edit distance or none, and the command that reads an
// offering's parameters runs.
func checkRefusalNextsRun(t *testing.T, registry string) {
	t.Helper()
	sd := seedCLI{t: t, registry: registry}
	pg := "oci://" + sd.refOf("offering", "postgresql")
	for _, c := range []struct {
		name, line string
		code       refusal.Code
		fill       map[string]string
	}{
		{"a class far from every class", "pacto block plan service/" + sandbox.ExampleService + ` --set 'add_configuration_refs=[{"name":"db","ref":"` + pg +
			`","values":{"class":"tiny","version":"17"}}]' --registry ` + registry, refusal.ClassNotOffered, map[string]string{"<value>": "small"}},
		{"a document plan with no values", "pacto block plan policy --registry " + registry, refusal.ArgumentInvalid, nil},
		{"an output the detail does not print", "pacto block get offering/postgresql --registry " + registry + " -o yaml --detail block", refusal.ArgumentInvalid, nil},
		{"inline values to --values", "pacto block plan policy/default --registry " + registry + ` --values '{"type":"no-such-type"}'`, refusal.ParameterOutOfRange, map[string]string{"<value>": "impact"}},
	} {
		_, r := runLine(t, c.line)
		if r == nil || r.Code != c.code {
			t.Errorf("%s: refused %+v, want %s", c.name, r, c.code)
			continue
		}
		if c.code == refusal.ClassNotOffered {
			checkClassRefusal(t, c.name, pg, r)
		}
		next := r.CLI
		for k, v := range c.fill {
			next = strings.ReplaceAll(next, k, v)
		}
		if !strings.HasPrefix(next, "pacto ") || regexp.MustCompile(`<[a-z ]+>`).MatchString(next) {
			t.Errorf("%s: the next step %q is no command that runs as written", c.name, next)
			continue
		}
		if out, again := runLine(t, next); again != nil && (again.Code == r.Code && again.Path == r.Path || again.Code == "error") {
			t.Errorf("%s: the next step %q refuses again: %+v\n%s", c.name, next, again, out)
		}
	}
}

// checkClassRefusal: a class far from every class reads close to none, and
// its refusal names the command that reads the offering's parameters, which
// runs.
func checkClassRefusal(t *testing.T, name, pg string, r *refusal.Refusal) {
	t.Helper()
	if r.Closest != "" {
		t.Errorf("%s: tiny reads as %q, close to no class", name, r.Closest)
	}
	if !strings.Contains(r.Message, refusal.InputSchemaCommand(pg)) {
		t.Errorf("%s: the refusal names no command that reads the parameters: %s", name, r.Message)
	} else if out, rr := runLine(t, refusal.InputSchemaCommand(pg)); rr != nil || !strings.HasPrefix(out, "{") {
		t.Errorf("%s: %s does not run: %+v\n%s", name, refusal.InputSchemaCommand(pg), rr, out)
	}
}

// checkEveryKindSchemaReads (unified audit R14-31, RC80): every registered
// block kind's schema reads by its bare name with --detail input_schema
// and --detail schema on the CLI, and with pacto_block_get over MCP, a JSON
// object and never null; a producer's, named, reads its document, never a
// package file.
func checkEveryKindSchemaReads(t *testing.T, cs *mcpsdk.ClientSession, registry string) {
	t.Helper()
	for _, spec := range block.Kinds() {
		k := string(spec.Kind)
		if out, r := runLine(t, "pacto block get "+k+" --detail input_schema"); r != nil || !strings.HasPrefix(out, "{") {
			t.Errorf("pacto block get %s --detail input_schema: %+v\n%.200s", k, r, out)
		}
		if out, r := runLine(t, "pacto block get "+k+" --detail schema"); r != nil || out == "" {
			t.Errorf("pacto block get %s --detail schema: %+v\n%.200s", k, r, out)
		}
		text, isErr := mcpCall(t, cs, "pacto_block_get", map[string]any{"ref": k, "detail": "input_schema"})
		var ans struct {
			InputSchema map[string]any `json:"inputSchema"`
		}
		if isErr || json.Unmarshal([]byte(text), &ans) != nil || len(ans.InputSchema) == 0 {
			t.Errorf("pacto_block_get {ref: %s, detail: input_schema}:\n%.300s", k, text)
		}
	}
	if out, r := runLine(t, "pacto block get producer/"+sandbox.SeedProducer+" --registry "+registry+" --detail input_schema"); r != nil || !strings.Contains(out, `"install"`) {
		t.Errorf("a named producer's input schema: %+v\n%.200s", r, out)
	}
}

// checkPlanAndTestShareTheResolver (unified audit R14-34, RC95): the
// interface plan's ADAPTERS_MUST_FOLLOW note says to publish the plan
// first, and its command, before the interface is published, is refused
// NotPublished by pacto block plan and pacto block test alike, naming the
// interface plan to publish.
func checkPlanAndTestShareTheResolver(t *testing.T, registry string) {
	t.Helper()
	var out bytes.Buffer
	_ = pacto(t.Context(), &out, "block", "plan", "interface/postgresql", "--registry", registry, "-o", "json",
		"--set", `core.properties.maxConnections={"type":"integer","default":100,"x-pacto-tier":"tunable"}`)
	var plan struct {
		Notes []block.Note `json:"notes"`
	}
	_ = json.Unmarshal(out.Bytes(), &plan)
	var note *block.Note
	for i := range plan.Notes {
		if plan.Notes[i].Code == refusal.AdaptersMustFollow {
			note = &plan.Notes[i]
		}
	}
	if note == nil || !strings.Contains(note.Message, "Publish this interface plan first") || !strings.HasPrefix(note.Command, "pacto block plan adapter/") {
		t.Fatalf("the interface plan's note: %+v\n%s", note, out.String())
	}
	_, planned := runLine(t, note.Command)
	_, tested := runLine(t, strings.Replace(note.Command, "pacto block plan ", "pacto block test ", 1))
	if planned == nil || tested == nil || planned.Code != refusal.NotPublished || tested.Code != planned.Code || tested.Message != planned.Message ||
		!strings.Contains(planned.Message, "interface postgresql") {
		t.Errorf("plan and test of %q:\n%+v\n%+v", note.Command, planned, tested)
	}
}

// checkOneDraftPerIntent (unified audit R14-32, RC89): a key-signed
// publish names the person it is for or is refused before anything is
// written; with the person it keeps one pending draft, which a repeat of
// the same publish answers again, and pacto block drafts and
// pacto_block_drafts name the person beside the agent.
func checkOneDraftPerIntent(t *testing.T, registry, key string, cs *mcpsdk.ClientSession) {
	t.Helper()
	sd := seedCLI{t: t, registry: registry}
	pg := "oci://" + sd.refOf("offering", "postgresql")
	f, err := sd.planFile("service/"+sandbox.ExampleService, "--set", `add_configuration_refs=[{"name":"orders-db","ref":"`+pg+`","values":{"class":"medium","version":"17"}}]`)
	if err != nil {
		t.Fatal(err)
	}
	publish := "pacto block publish --plan " + f + " --sign-key " + key + " --rekor-url= --registry " + registry
	if _, r := runLine(t, publish); r == nil || r.Code != refusal.ArgumentInvalid || r.Path != "on_behalf_of" {
		t.Fatalf("a key-signed publish for nobody: %+v", r)
	}
	kept := regexp.MustCompile(`kept pending as (\S+)`)
	var ids []string
	for range 2 {
		out, r := runLine(t, publish+" --on-behalf-of dana")
		m := kept.FindStringSubmatch(out)
		if r != nil || m == nil {
			t.Fatalf("a key-signed publish for dana: %+v\n%s", r, out)
		}
		ids = append(ids, m[1])
	}
	if ids[0] != ids[1] {
		t.Errorf("one intent kept two drafts: %v", ids)
	}
	if out, _ := runLine(t, "pacto block drafts --registry "+registry); !strings.Contains(out, ids[0]) || !strings.Contains(out, "(agent) for dana") {
		t.Errorf("pacto block drafts does not name the person:\n%s", out)
	}
	if text, _ := mcpCall(t, cs, "pacto_block_drafts", map[string]any{}); !strings.Contains(text, `"onBehalfOf":"dana"`) {
		t.Errorf("pacto_block_drafts does not name the person:\n%.600s", text)
	}
}
