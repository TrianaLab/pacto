package mcp

import (
	"context"
	"fmt"
	"strings"
	"testing"

	"github.com/trianalab/pacto/v5/pkg/refusal"
)

func exportModes(t *testing.T, p ExportProvider) Modes {
	t.Helper()
	return Modes{Fleet: &FleetMode{Src: staticFleet(buildFleetQuery(t)), Opts: FleetOptions{Export: p}}}
}

func TestExportToolAnswersAndRefuses(t *testing.T) {
	var got ExportArgs
	server := mustNew("test", Authoring{}, exportModes(t, func(_ context.Context, a ExportArgs) (any, error) {
		got = a
		if a.Cluster == "denied" {
			return nil, refusal.New(refusal.ExportNeedsPerson, "context", "your credentials may not list secrets")
		}
		return map[string]any{"version": "1.0.0-rabc", "files": map[string]string{"Chart.yaml": "name: x"}}, nil
	}))
	tool := listTools(t, server)["pacto_export"]
	if tool == nil || !tool.Annotations.ReadOnlyHint {
		t.Fatalf("pacto_export = %+v", tool)
	}
	var answer map[string]any
	decode(t, callToolOn(t, server, "pacto_export", map[string]any{"format": "helm", "context": []string{"edge"}, "allow_partial": true}), &answer)
	if answer["version"] != "1.0.0-rabc" || got.Format != "helm" || len(got.Context) != 1 || !got.AllowPartial {
		t.Fatalf("answer %v args %+v", answer, got)
	}
	r := structuredRefusal(t, callToolOn(t, server, "pacto_export", map[string]any{"format": "helm", "cluster": "denied"}))
	if r.Code != refusal.ExportNeedsPerson {
		t.Fatalf("refusal = %+v", r)
	}
	r = structuredRefusal(t, callToolOn(t, server, "pacto_export", map[string]any{"format": "kustomize"}))
	if r.Code != refusal.ArgumentInvalid || r.Path != "format" {
		t.Fatalf("an unknown format: %+v", r)
	}
	if listTools(t, mustNew("test", Authoring{}, exportModes(t, nil)))["pacto_export"] != nil {
		t.Error("pacto_export registered without a provider")
	}
}

// TestExportToolBoundsItsAnswer: a chart over the cap answers with its file
// list and the command that writes it.
func TestExportToolBoundsItsAnswer(t *testing.T) {
	big := strings.Repeat("x", maxExportAnswer)
	server := mustNew("test", Authoring{}, exportModes(t, func(context.Context, ExportArgs) (any, error) {
		return map[string]any{"version": "1.0.0", "files": map[string]string{"Chart.yaml": "name: x", "values.yaml": big}}, nil
	}))
	var answer map[string]any
	decode(t, callToolOn(t, server, "pacto_export", map[string]any{"format": "helm", "context": []string{"eu"}, "pacto_namespace": []string{"pacto"},
		"cluster": "eu", "name": "mine", "version": "1.0.0", "allow_partial": true}), &answer)
	if answer["files"] != nil || answer["truncated"] != true || answer["version"] != "1.0.0" || !strings.Contains(answer["note"].(string), "over the") ||
		answer["command"] != "pacto export helm -o mine --context eu --pacto-namespace pacto --cluster eu --name mine --version 1.0.0 --allow-partial" ||
		fmt.Sprint(answer["fileList"]) != "[Chart.yaml values.yaml]" {
		t.Fatalf("answer %v", answer)
	}
}

// TestExportClusterUnreachableNextRuns (R17-29, RC18): a cluster no context reaches answers a runnable next step: the same
// call with allow_partial, and the command with --allow-partial, every argument kept, never prose.
func TestExportClusterUnreachableNextRuns(t *testing.T) {
	server := mustNew("test", Authoring{}, exportModes(t, func(_ context.Context, a ExportArgs) (any, error) {
		if a.AllowPartial {
			return map[string]any{"missing": []string{"eu-prod"}}, nil
		}
		return nil, refusal.New(refusal.ExportClusterUnreachable, "--context", "could not read eu-prod")
	}))
	r := structuredRefusal(t, callToolOn(t, server, "pacto_export", map[string]any{"format": "helm", "context": []string{"edge"}}))
	if r.Code != refusal.ExportClusterUnreachable || r.MCP != `pacto_export {"format":"helm","context":["edge"],"allow_partial":true}` ||
		r.CLI != "pacto export helm -o pacto-installation --context edge --allow-partial" {
		t.Fatalf("%+v", r)
	}
}
