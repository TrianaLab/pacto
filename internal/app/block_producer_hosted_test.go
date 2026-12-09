package app

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/trianalab/pacto/v4/pkg/block"
	"github.com/trianalab/pacto/v4/pkg/delivery"
	"github.com/trianalab/pacto/v4/pkg/producer"
	"github.com/trianalab/pacto/v4/pkg/refusal"
)

const instanceKind = "rds.aws.upbound.io/v1beta1/Instance"

// hostedKernel is a kernel planning producers over reg whose package
// schemas read region and size for Instance, or fail with schemaErr.
func hostedKernel(reg producerReg, schemaErr error) *block.Kernel {
	pl := producerPlanner{reg: reg, members: func(context.Context) ([]delivery.ClusterJoinState, bool) { return joined(), true },
		schema: func(context.Context, producer.Doc, block.Target) (producer.Schema, error) {
			return producer.Schema{Fields: []producer.Field{{Kind: instanceKind, Path: "spec.forProvider.region", Type: "string", Enum: []any{"eu-west-1"}},
				{Kind: instanceKind, Path: "spec.forProvider.allocatedStorage", Type: "number", Default: 20.0}}}, schemaErr
		}}
	return block.NewKernel(block.Options{Planners: map[block.Kind]block.Planner{block.KindProducer: pl}, Registry: reg})
}

// hostedChange is a new hosted producer rds at 0.1.0 on eu-dev with values.
func hostedChange(values map[string]any, start *block.Start) block.Change {
	values["install"] = []any{map[string]any{"member": "eu-dev"}}
	return block.Change{Kind: block.KindProducer, Name: "rds", Registry: "reg.io/acme", Version: "0.1.0", Start: start, Edit: &block.Edit{Values: values}}
}

// scratchDir is a folder holding files.
func scratchDir(t *testing.T, files map[string]string) string {
	t.Helper()
	dir := t.TempDir()
	for name, body := range files {
		p := filepath.Join(dir, name)
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(body), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	return dir
}

func TestProducerPlanHostedComposition(t *testing.T) {
	c := hostedChange(map[string]any{"hosted": map[string]any{"base": "composition"}, "provider": awsPackage, "kinds": []any{instanceKind}}, nil)
	p, err := hostedKernel(producerReg{}, nil).PlanChange(t.Context(), c)
	if err != nil {
		t.Fatal(err)
	}
	d, _ := producer.Parse(p.Declarations)
	if d.Spec.Type != producer.TypeHosted || d.Spec.Hosted.Base != producer.BaseComposition || len(d.Spec.Hosted.Files) != 2 || d.Spec.Package != "" {
		t.Fatal(d.Spec)
	}
	def, comp := string(p.Files[producer.StarterDefinition]), string(p.Files[producer.StarterComposition])
	if strings.Contains(def, "additionalProperties") || !strings.Contains(def, "- eu-west-1") || !strings.Contains(comp, "pacto.trianalab.io/block: rds") {
		t.Fatal(def, comp)
	}
	// The plan names every file it publishes.
	if p.IntentDigest == filesDigest(map[string][]byte{producer.File: p.Declarations}) {
		t.Fatal("the intent does not bind the hosted files")
	}
	for name, values := range map[string]map[string]any{
		"no provider":      {"hosted": map[string]any{"base": "composition"}, "kinds": []any{instanceKind}},
		"unpinned":         {"hosted": map[string]any{"base": "composition"}, "provider": "xpkg.upbound.io/upbound/provider-aws:v1", "kinds": []any{instanceKind}},
		"unknown kind":     {"hosted": map[string]any{"base": "composition"}, "provider": awsPackage, "kinds": []any{"a/v1/B"}},
		"schema unread":    {"hosted": map[string]any{"base": "composition"}, "provider": awsPackage, "kinds": []any{instanceKind}},
		"kinds on a value": {"kinds": []any{instanceKind}, "package": awsPackage},
	} {
		schemaErr := error(nil)
		if name == "schema unread" {
			schemaErr = errors.New("unreachable")
		}
		if _, err := hostedKernel(producerReg{}, schemaErr).PlanChange(t.Context(), hostedChange(values, nil)); err == nil {
			t.Error(name)
		}
	}
}

func TestProducerPlanHostedChart(t *testing.T) {
	p, err := hostedKernel(producerReg{}, nil).PlanChange(t.Context(), hostedChange(map[string]any{"hosted": map[string]any{"base": "chart"}}, nil))
	if err != nil || p.Files["Chart.yaml"] == nil || !strings.Contains(string(p.Files["values.schema.json"]), `"additionalProperties": false`) {
		t.Fatal(err, p.Files)
	}
	// An edit of the published chart keeps its files.
	reg := producerReg{heads: map[string]string{"reg.io/acme/platform/producers/rds": "sha256:head"}, blocks: map[string]block.Block{"sha256:head": {Files: producerFiles(p)}}}
	c := block.Change{Kind: block.KindProducer, Name: "rds", Registry: "reg.io/acme", Version: "0.2.0", Edit: &block.Edit{Values: map[string]any{"install": []any{map[string]any{"member": "eu-prod"}}}}}
	next, err := hostedKernel(reg, nil).PlanChange(t.Context(), c)
	if err != nil || string(next.Files["Chart.yaml"]) != string(p.Files["Chart.yaml"]) || next.Files[producer.File] != nil {
		t.Fatal(err, next.Files)
	}
}

// ownComposition composes an Object holding manifest and a bucket base
// carrying labels.
func ownComposition(manifest, labels string) string {
	return `apiVersion: apiextensions.crossplane.io/v1
kind: Composition
spec:
  pipeline:
    - step: compose
      functionRef: {name: function-patch-and-transform}
      input:
        apiVersion: pt.fn.crossplane.io/v1beta1
        kind: Resources
        resources:
          - name: object
            base:
              apiVersion: kubernetes.crossplane.io/v1alpha2
              kind: Object
              metadata: {labels: {app.kubernetes.io/managed-by: pacto, pacto.trianalab.io/block: rds}}
              spec: {forProvider: {manifest: ` + manifest + `}}
          - name: bucket
            base: {apiVersion: s3.aws.upbound.io/v1beta1, kind: Bucket, metadata: {labels: ` + labels + `}}
`
}

func TestProducerPlanOwnYAMLValidatedLive(t *testing.T) {
	k := hostedKernel(producerReg{}, nil)
	dir := scratchDir(t, map[string]string{"composition.yaml": ownComposition("{apiVersion: rbac.authorization.k8s.io/v1, kind: ClusterRole}", "{}")})
	p, err := k.PlanChange(t.Context(), hostedChange(map[string]any{}, &block.Start{Scratch: &block.Scratch{Dir: dir}}))
	var got []string
	for _, r := range p.Refusals {
		got = append(got, string(r.Code)+"@"+r.Path)
	}
	if err == nil || !slices.Equal(got, []string{
		"ProducerResourceNotAllowed@composition.yaml:spec.pipeline[0].input.resources[0].base.spec.forProvider.manifest",
		"ObjectNotLabeled@composition.yaml:spec.pipeline[0].input.resources[1].base",
		"ObjectNotLabeled@composition.yaml:spec.pipeline[0].input.resources[1].base",
	}) {
		t.Fatal(err, got)
	}
	ok := scratchDir(t, map[string]string{"composition.yaml": ownComposition("{apiVersion: s3.aws.upbound.io/v1beta1, kind: Bucket}",
		"{app.kubernetes.io/managed-by: pacto, pacto.trianalab.io/block: rds}")})
	if p, err = k.PlanChange(t.Context(), hostedChange(map[string]any{}, &block.Start{Scratch: &block.Scratch{Dir: ok}})); err != nil {
		t.Fatal(err)
	}
	d, _ := producer.Parse(p.Declarations)
	if d.Spec.Hosted.Base != producer.BaseOwn || !slices.Equal(d.Spec.Hosted.Files, []string{"composition.yaml"}) {
		t.Fatal(d.Spec.Hosted)
	}
	// A chart folder is a chart, its templates read statically.
	chart := scratchDir(t, map[string]string{"Chart.yaml": "name: rds\n", "templates/role.yaml": "apiVersion: rbac.authorization.k8s.io/v1\nkind: Role\n"})
	if _, err := k.PlanChange(t.Context(), hostedChange(map[string]any{}, &block.Start{Scratch: &block.Scratch{Dir: chart}})); !isCodeErr(err, refusal.ProducerResourceNotAllowed) {
		t.Fatal(err)
	}
}

// TestProducerPlanConnectionSecretNeedsOfferingOutputs: a scratch producer
// composing its offering's connection Secret plans only when the values
// pass the offering's outputs, keys and the Secret ({name}), which never
// reach the declaration.
func TestProducerPlanConnectionSecretNeedsOfferingOutputs(t *testing.T) {
	k := hostedKernel(producerReg{}, nil)
	dir := scratchDir(t, map[string]string{"composition.yaml": `apiVersion: apiextensions.crossplane.io/v1
kind: Composition
spec:
  pipeline:
    - step: compose
      functionRef: {name: function-patch-and-transform}
      input:
        apiVersion: pt.fn.crossplane.io/v1beta1
        kind: Resources
        resources:
          - name: secret
            base:
              apiVersion: kubernetes.m.crossplane.io/v1alpha1
              kind: Object
              metadata: {labels: {app.kubernetes.io/managed-by: pacto, pacto.trianalab.io/block: rds}}
              spec: {forProvider: {manifest: {apiVersion: v1, kind: Secret, metadata: {name: unset}, stringData: {endpoint: unset}}}}
            patches:
              - {type: FromCompositeFieldPath, fromFieldPath: metadata.name, toFieldPath: spec.forProvider.manifest.metadata.name}
`})
	start := &block.Start{Scratch: &block.Scratch{Dir: dir}}
	if _, err := k.PlanChange(t.Context(), hostedChange(map[string]any{}, start)); !isCodeErr(err, refusal.ProducerResourceNotAllowed) {
		t.Fatal(err)
	}
	if _, err := k.PlanChange(t.Context(), hostedChange(map[string]any{hostedOutputs: map[string]any{"keys": []any{"password"}}}, start)); !isCodeErr(err, refusal.ProducerResourceNotAllowed) {
		t.Fatal(err)
	}
	if _, err := k.PlanChange(t.Context(), hostedChange(map[string]any{hostedOutputs: "endpoint"}, start)); !isCodeErr(err, refusal.ArgumentInvalid) {
		t.Fatal(err)
	}
	// Keys with no outputs.secret declare no Secret: the composed one is refused.
	keysOnly := map[string]any{hostedOutputs: map[string]any{"keys": []any{"endpoint"}}}
	_, err := k.PlanChange(t.Context(), hostedChange(keysOnly, start))
	if !isCodeErr(err, refusal.ProducerResourceNotAllowed) {
		t.Fatal(err)
	}
	declared := map[string]any{hostedOutputs: map[string]any{"keys": []any{"endpoint"}, "secret": "{name}"}}
	p, err := k.PlanChange(t.Context(), hostedChange(declared, start))
	if err != nil || strings.Contains(string(p.Declarations), hostedOutputs) {
		t.Fatal(err, string(p.Declarations))
	}
}

func TestProducerPlanScratchPinsDigest(t *testing.T) {
	k := hostedKernel(producerReg{}, nil)
	plan := func(body string) block.Plan {
		t.Helper()
		dir := scratchDir(t, map[string]string{"composition.yaml": ownComposition("{apiVersion: s3.aws.upbound.io/v1beta1, kind: Bucket}",
			"{app.kubernetes.io/managed-by: pacto, pacto.trianalab.io/block: rds}"), "README.md": body})
		p, err := k.PlanChange(t.Context(), hostedChange(map[string]any{}, &block.Start{Scratch: &block.Scratch{Dir: dir}}))
		if err != nil {
			t.Fatal(err)
		}
		return p
	}
	if a, b := plan("one"), plan("two"); a.IntentDigest == b.IntentDigest || string(a.Files["README.md"]) != "one" {
		t.Fatal("the intent does not pin the hosted files")
	}
}

func TestProducerScratchRefusals(t *testing.T) {
	k := hostedKernel(producerReg{}, nil)
	many := map[string]string{}
	for i := range producer.MaxHostedFiles + 1 {
		many[fmt.Sprintf("f%02d.md", i)] = "x"
	}
	linked := scratchDir(t, map[string]string{"a.md": "x"})
	if err := os.Symlink(filepath.Join(linked, "a.md"), filepath.Join(linked, "b.md")); err != nil {
		t.Fatal(err)
	}
	unreadable := scratchDir(t, map[string]string{"a.md": "x"})
	if err := os.Chmod(filepath.Join(unreadable, "a.md"), 0); err != nil {
		t.Fatal(err)
	}
	for name, dir := range map[string]string{
		"unreadable":  unreadable,
		"missing":     filepath.Join(t.TempDir(), "missing"),
		"empty":       t.TempDir(),
		"too many":    scratchDir(t, many),
		"too big":     scratchDir(t, map[string]string{"big.md": strings.Repeat("x", producer.MaxHostedBytes+1)}),
		"a link":      linked,
		"declaration": scratchDir(t, map[string]string{producer.File: "kind: Producer\n"}),
	} {
		if _, err := k.PlanChange(t.Context(), hostedChange(map[string]any{}, &block.Start{Scratch: &block.Scratch{Dir: dir}})); !isCodeErr(err, refusal.ArgumentInvalid) {
			t.Error(name, err)
		}
	}
	// A scratch start with no values still drafts the hosted producer, which names no member yet.
	c := block.Change{Kind: block.KindProducer, Name: "rds", Registry: "reg.io/acme", Version: "0.1.0", Start: &block.Start{Scratch: &block.Scratch{Dir: linked}}}
	_ = os.Remove(filepath.Join(linked, "b.md"))
	if _, err := k.PlanChange(t.Context(), c); !isCodeErr(err, refusal.ParameterRequired) {
		t.Fatal(err)
	}
}

func TestProducerOwnReleaseChartReadByDigest(t *testing.T) {
	release := func(url string) string {
		return `apiVersion: apiextensions.crossplane.io/v1
kind: Composition
spec:
  pipeline:
    - step: compose
      functionRef: {name: function-patch-and-transform}
      input:
        apiVersion: pt.fn.crossplane.io/v1beta1
        kind: Resources
        resources:
          - name: release
            base:
              apiVersion: helm.crossplane.io/v1beta1
              kind: Release
              metadata: {labels: {app.kubernetes.io/managed-by: pacto, pacto.trianalab.io/block: rds}}
              spec: {forProvider: {chart: {url: "` + url + `"}}}
`
	}
	reg := producerReg{blocks: map[string]block.Block{"sha256:chart": {Files: map[string][]byte{"templates/role.yaml": []byte("apiVersion: rbac.authorization.k8s.io/v1\nkind: Role\n")}}}}
	k := hostedKernel(reg, nil)
	for url, want := range map[string]string{"oci://reg.io/acme/charts/x@sha256:chart": "rbac.authorization.k8s.io/Role", "oci://reg.io/acme/charts/x:1.0.0": "names no digest"} {
		dir := scratchDir(t, map[string]string{"composition.yaml": release(url)})
		_, err := k.PlanChange(t.Context(), hostedChange(map[string]any{}, &block.Start{Scratch: &block.Scratch{Dir: dir}}))
		if !isCodeErr(err, refusal.ProducerResourceNotAllowed) || !strings.Contains(err.Error(), want) {
			t.Error(url, err)
		}
	}
}

func TestProducerPlanUnregisteredStart(t *testing.T) {
	w := "api"
	_, err := hostedKernel(producerReg{}, nil).PlanChange(t.Context(), hostedChange(map[string]any{}, &block.Start{Workload: &w}))
	if !isCodeErr(err, refusal.ArgumentInvalid) || !strings.Contains(err.Error(), "no workload start is registered for kind producer") {
		t.Fatal(err)
	}
}
