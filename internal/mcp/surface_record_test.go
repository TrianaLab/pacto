package mcp

import (
	"context"
	"encoding/json"
	"regexp"
	"slices"
	"strings"
	"testing"

	mcpsdk "github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/trianalab/pacto/v5/pkg/tasks"
)

// doubled is the first word text repeats back to back ("then then"),
// "" when none.
func doubled(text string) string {
	words := strings.Fields(text)
	for i := 1; i < len(words); i++ {
		if w := strings.ToLower(words[i]); w == strings.ToLower(words[i-1]) && regexp.MustCompile(`^[a-z]+$`).MatchString(w) {
			return words[i-1] + " " + words[i]
		}
	}
	return ""
}

// TestEverySurfaceReadsTheOneTaskRecord (unified audit R5-38, RC19): on
// every server shape, the agent context and pacto_capabilities read the
// one task record the same way: the builder tasks the agent context marks
// not served here are exactly
// those capabilities answers servedHere false, which are exactly those
// whose tool tools/list lacks; every tool a surface names is listed or
// marked with where it runs; no surface repeats a word back to back, and
// no task caveat gives one surface the other's fields.
func TestEverySurfaceReadsTheOneTaskRecord(t *testing.T) {
	fleetOnly := composedModes(t, false)
	fleetOnly.Delivery, fleetOnly.Bundle, fleetOnly.Fleet.Opts.Clusters, fleetOnly.Transport = nil, nil, nil, "stdio"
	full := composedModes(t, true)
	full.Bundle, full.Transport = nil, "stdio"
	for name, m := range map[string]Modes{"default": defaultModes(), "fleet": fleetOnly, "full": full} {
		checkSurfacesReadOneRecord(t, name, m)
	}
	if d := doubled(tasks.TaskIndexCLI() + "\n" + tasks.FamilyModes()); d != "" {
		t.Errorf("pacto --help repeats a word: %q", d)
	}
	checkCaveatsKeepTheirSurface(t)
}

// checkSurfacesReadOneRecord checks one composition's capabilities,
// instructions, agent context and tools/list against each other.
func checkSurfacesReadOneRecord(t *testing.T, name string, m Modes) {
	t.Helper()
	ctx := context.Background()
	srv := mustNew("test", Authoring{}, m)
	s := catalogSession(t, srv)
	listed, present := map[string]bool{}, map[string]bool{}
	var descs []string
	for tool, err := range s.Tools(ctx, nil) {
		if err != nil {
			t.Fatal(err)
		}
		listed[tool.Name], present[tool.Name] = !IsStub(tool), true
		descs = append(descs, tool.Description)
	}
	var caps struct {
		Tasks []struct {
			Task   string `json:"task"`
			Tool   string `json:"tool"`
			Served bool   `json:"servedHere"`
		} `json:"tasks"`
	}
	capText := resultText(t, callToolOn(t, srv, "pacto_capabilities", map[string]any{}))
	if err := json.Unmarshal([]byte(capText), &caps); err != nil {
		t.Fatal(err)
	}
	instr := s.InitializeResult().Instructions
	rr, err := s.ReadResource(ctx, &mcpsdk.ReadResourceParams{URI: tasks.AgentContextURI})
	if err != nil {
		t.Fatal(err)
	}
	ac := rr.Contents[0].Text
	for _, c := range caps.Tasks {
		if c.Served != listed[c.Tool] {
			t.Errorf("%s: capabilities says %q servedHere=%v, tools/list lists %s: %v", name, c.Task, c.Served, c.Tool, listed[c.Tool])
		}
		// the agent context lists the builder tasks with a tool (tasks.Build); the instructions only served Start tasks
		if c.Tool == "" || !slices.ContainsFunc(tasks.Build(), func(b tasks.Task) bool { return b.Name == c.Task }) {
			continue
		}
		if marked := strings.Contains(ac, "- "+c.Task+otherServer+" ("); marked == c.Served {
			t.Errorf("%s: the agent context marks %q not served = %v, capabilities servedHere = %v", name, c.Task, marked, c.Served)
		}
	}
	for surface, text := range map[string]string{"instructions": instr, "agent context": ac, "tools/list": strings.Join(descs, "\n")} {
		for _, n := range pactoName.FindAllString(text, -1) {
			if isTool(n) && !present[n] {
				t.Errorf("%s: the %s name %s, which tools/list lacks", name, surface, n)
			}
		}
		if d := doubled(text); d != "" {
			t.Errorf("%s: the %s repeat a word: %q", name, surface, d)
		}
	}
}

// checkCaveatsKeepTheirSurface checks no task caveat gives one surface the
// other's fields.
func checkCaveatsKeepTheirSurface(t *testing.T) {
	t.Helper()
	flag, arg := regexp.MustCompile(`--[a-z]`), regexp.MustCompile(`\b[a-z]+_[a-z_]+\b`)
	for _, task := range tasks.Tasks() {
		if c := task.CaveatFor(true); flag.MatchString(c) {
			t.Errorf("%q: its MCP caveat names a CLI flag: %s", task.Name, c)
		}
		if c := task.CaveatFor(false); arg.MatchString(c) {
			t.Errorf("%q: its CLI caveat names an MCP argument: %s", task.Name, c)
		}
	}
}
