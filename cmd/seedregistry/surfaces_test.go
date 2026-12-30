package main

import (
	"bytes"
	"encoding/json"
	"strings"
	"testing"

	mcpsdk "github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/trianalab/pacto/v5/internal/app"
	"github.com/trianalab/pacto/v5/internal/cli"
	"github.com/trianalab/pacto/v5/internal/sandbox"
	"github.com/trianalab/pacto/v5/internal/testutil"
	"github.com/trianalab/pacto/v5/pkg/block"
	"github.com/trianalab/pacto/v5/pkg/oci"
	"github.com/trianalab/pacto/v5/pkg/plugin"
	"github.com/trianalab/pacto/v5/pkg/refusal"
)

// mcpSession is a client of the server the seed's own pacto mcp command
// builds (mcpCommand), over the seeded registry, wired as cmd/pacto wires it.
func mcpSession(t *testing.T, registry string) *mcpsdk.ClientSession {
	t.Helper()
	c := oci.NewClient(oci.NewKeychain(oci.EnvCredentialOptions()), oci.WithInsecureRegistries(oci.EnvInsecureRegistries()...))
	svc := app.NewService(oci.NewCachedStore(c), &plugin.SubprocessRunner{})
	svc.RegistryIndex = true
	args := testutil.ShellWords(strings.TrimPrefix(sandbox.MCPCommand(registry), "pacto mcp "))
	srv, err := cli.MCPServer(oci.WithPingCache(t.Context()), svc, args...)
	if err != nil {
		t.Fatalf("pacto mcp %v: %v", args, err)
	}
	ct, st := mcpsdk.NewInMemoryTransports()
	if _, err := srv.Connect(t.Context(), st, nil); err != nil {
		t.Fatal(err)
	}
	cs, err := mcpsdk.NewClient(&mcpsdk.Implementation{Name: "seed-test"}, nil).Connect(t.Context(), ct, nil)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = cs.Close() })
	return cs
}

// mcpCall calls tool with args and answers its text and whether it was an error.
func mcpCall(t *testing.T, cs *mcpsdk.ClientSession, tool string, args map[string]any) (string, bool) {
	t.Helper()
	res, err := cs.CallTool(t.Context(), &mcpsdk.CallToolParams{Name: tool, Arguments: args})
	if err != nil {
		t.Fatalf("%s %v: %v", tool, args, err)
	}
	var b strings.Builder
	for _, c := range res.Content {
		if tc, ok := c.(*mcpsdk.TextContent); ok {
			b.WriteString(tc.Text)
		}
	}
	return b.String(), res.IsError
}

// checkEveryKindReadsOnBothSurfaces (unified audit W23, RC54): for every
// kind the kernel registers (block.Kinds), the first block pacto block list
// --kind returns is read by kind/name with pacto block get and with
// pacto_block_get alike, with no refusal: a kind the reader cannot decode
// fails here, whichever kind is added next.
func checkEveryKindReadsOnBothSurfaces(t *testing.T, registry string, cs *mcpsdk.ClientSession) {
	t.Helper()
	read := map[block.Kind]bool{}
	for _, spec := range block.Kinds() {
		var out bytes.Buffer
		if err := pacto(t.Context(), &out, "block", "list", "--registry", registry, "--kind", string(spec.Kind), "-o", "json"); err != nil {
			continue // a kind the listing does not serve (settings, adoption) is read by its own name
		}
		var page struct {
			Blocks []struct {
				Kind block.Kind `json:"kind"`
				Name string     `json:"name"`
			} `json:"blocks"`
		}
		if err := json.Unmarshal(out.Bytes(), &page); err != nil {
			t.Errorf("block list --kind %s -o json: %v\n%s", spec.Kind, err, out.String())
			continue
		}
		names := make([]string, 0, len(page.Blocks))
		for _, b := range page.Blocks {
			names = append(names, b.Name)
		}
		checkListingsAgree(t, cs, registry, spec.Kind, names, out.String())
		if spec.Kind == block.KindProducer && len(page.Blocks) == 0 {
			t.Errorf("block list --kind producer: %s", out.String())
		}
		if len(page.Blocks) == 0 {
			continue
		}
		b := page.Blocks[0]
		read[spec.Kind] = true
		ref := string(b.Kind) + "/" + b.Name
		out.Reset()
		if err := pacto(t.Context(), &out, "block", "get", "--registry", registry, ref); err != nil {
			t.Errorf("pacto block get %s: %v\n%s", ref, err, out.String())
		}
		if text, isErr := mcpCall(t, cs, "pacto_block_get", map[string]any{"ref": ref, "registry": registry}); isErr {
			t.Errorf("pacto_block_get %s: %s", ref, text)
		}
	}
	// every block get reads by kind/name, the listing of its kind lists: the
	// seed's producer, which no index holds, is listed from the registry's
	// catalog of platform/producers (unified audit R6-37, RC71)
	if text, isErr := mcpCall(t, cs, "pacto_block_get", map[string]any{"ref": "producer/" + sandbox.SeedProducer, "registry": registry}); isErr {
		t.Errorf("pacto_block_get producer/%s: %s", sandbox.SeedProducer, text)
	}
	for _, k := range []block.Kind{block.KindService, block.KindOffering, block.KindLadder, block.KindStage, block.KindPolicy, block.KindPlacement, block.KindProducer} {
		if !read[k] {
			t.Errorf("the seed lists no %s, so its reader goes untested: %v", k, read)
		}
	}
}

// checkTasksAgreeOnMCP (unified audit W24, RC18): every task pacto --help
// prints that the seed runs, run as the CLI command and as the
// pacto_block_plan call the same change is (block.CallOf), plans the same
// intent: the two surfaces judge one change alike.
func checkTasksAgreeOnMCP(t *testing.T, registry string, cs *mcpsdk.ClientSession, lines map[string]string) {
	t.Helper()
	for task, line := range lines {
		if !strings.HasPrefix(line, "pacto block plan ") {
			continue // a read, which checkEveryKindReadsOnBothSurfaces runs on both
		}
		var out bytes.Buffer
		args := append(testutil.ShellWords(strings.TrimPrefix(line, "pacto ")), "-o", "json")
		if err := pacto(t.Context(), &out, args...); err != nil {
			t.Errorf("%s: %v", task, err)
			continue
		}
		var plan struct {
			Change       block.Change
			IntentDigest string
		}
		if err := json.Unmarshal(out.Bytes(), &plan); err != nil || plan.IntentDigest == "" {
			t.Errorf("%s: the CLI plan -o json: %v\n%s", task, err, out.String())
			continue
		}
		call := block.CallOf(plan.Change, nil).MCP
		var mcpArgs map[string]any
		if err := json.Unmarshal([]byte(strings.TrimPrefix(call, "pacto_block_plan ")), &mcpArgs); err != nil {
			t.Errorf("%s: the MCP call %q: %v", task, call, err)
			continue
		}
		text, isErr := mcpCall(t, cs, "pacto_block_plan", mcpArgs)
		var ans struct {
			IntentDigest string `json:"intentDigest"`
		}
		_ = json.Unmarshal([]byte(text), &ans)
		if isErr || ans.IntentDigest != plan.IntentDigest {
			t.Errorf("%s: the CLI plans %s, MCP %s answers:\n%s\n%s", task, plan.IntentDigest, call, text, line)
		}
	}
}

// checkNextStepsRun (unified audit W24, RC18): a refused call's next step
// is built from the caller's own call: the CLI and pacto_block_plan refuse
// the same call with the same code and name the same corrected command, and
// that command runs as written against the seed.
func checkNextStepsRun(t *testing.T, registry string, cs *mcpsdk.ClientSession) {
	t.Helper()
	for name, line := range map[string]string{
		"an unpublished offering": "pacto block plan ladder/" + sandbox.SeedLadder + ` --set 'environments.staging.offerings=["postgresql","no-such-offering"]' --registry ` + registry,
		"an unpublished gate":     "pacto block plan ladder/" + sandbox.SeedLadder + ` --set 'ladders.default.gates.staging>production=["no-such-gate"]' --registry ` + registry,
	} {
		var out bytes.Buffer
		args := append(testutil.ShellWords(strings.TrimPrefix(line, "pacto ")), "-o", "json")
		err := pacto(t.Context(), &out, args...)
		var plan struct {
			Change   block.Change
			Refusals []refusal.Refusal
		}
		_ = json.Unmarshal(out.Bytes(), &plan)
		r, ok := refusal.As(err)
		if !ok && len(plan.Refusals) > 0 {
			r, ok = &plan.Refusals[0], true
		}
		if !ok || r.CLI == "" {
			t.Errorf("%s: the CLI does not refuse it with a next step: %v\n%s", name, err, out.String())
			continue
		}
		call := block.CallOf(plan.Change, nil).MCP
		var mcpArgs map[string]any
		_ = json.Unmarshal([]byte(strings.TrimPrefix(call, "pacto_block_plan ")), &mcpArgs)
		if text, _ := mcpCall(t, cs, "pacto_block_plan", mcpArgs); !strings.Contains(text, string(r.Code)) || !strings.Contains(text, r.CLI) {
			t.Errorf("%s: the CLI refuses %s with %q, MCP answers:\n%s", name, r.Code, r.CLI, text)
		}
		// the next step is the missing block's own plan (unified audit
		// R16-13): it runs as written and plans or refuses with its own next
		// step, never the ladder's refusal again (checkEveryNextConverges
		// walks the rest)
		if out, again := runLine(t, r.CLI); again != nil && (again.Code == "error" || again.Code == r.Code && again.Path == r.Path || again.CLI == "") {
			t.Errorf("%s: the next step %q does not move on: %+v\n%s", name, r.CLI, again, out)
		}
	}
}

// checkListingsAgree checks the same listing over MCP names the same blocks
// as block list --kind did (names; its output out) (unified audit R6-37, RC71).
func checkListingsAgree(t *testing.T, cs *mcpsdk.ClientSession, registry string, kind block.Kind, listed []string, out string) {
	t.Helper()
	text, isErr := mcpCall(t, cs, "pacto_block_list", map[string]any{"kind": string(kind), "registry": registry})
	var answered struct {
		Blocks []struct {
			Name string `json:"name"`
		} `json:"blocks"`
		NextCursor string `json:"nextCursor"`
	}
	_ = json.Unmarshal([]byte(text), &answered)
	names := map[string]bool{}
	for _, n := range listed {
		names[n] = true
	}
	for _, b := range answered.Blocks {
		if !names[b.Name] {
			t.Errorf("pacto_block_list --kind %s lists %s, block list does not", kind, b.Name)
		}
	}
	if isErr || answered.NextCursor == "" && len(answered.Blocks) != len(listed) {
		t.Errorf("block list --kind %s lists %d blocks, pacto_block_list %d: %s\n%s", kind, len(listed), len(answered.Blocks), text, out)
	}
}
