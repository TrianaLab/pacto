/*
Copyright 2026 TrianaLab.

Licensed under the MIT License.
See LICENSE file in the project root for full license text.
*/

package observer

import (
	"context"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"testing/fstest"
	"time"

	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/runtime"
	"sigs.k8s.io/controller-runtime/pkg/client/fake"
	"sigs.k8s.io/yaml"

	unversioned "github.com/trianalab/pacto/integrations/kubernetes/v7/api/v1"
	"github.com/trianalab/pacto/v4/pkg/contract"
	"github.com/trianalab/pacto/v4/pkg/evidence"
	"github.com/trianalab/pacto/v4/pkg/refusal"
	"github.com/trianalab/pacto/v4/pkg/validation"
)

// offeringConfigInput is one configuration db that consumes the offering
// whose closed schema sits at schema.json in offeringFS, bound to the
// ConfigMap db-config holding content.
func offeringConfigInput(t *testing.T, offeringFS fstest.MapFS, content string) []evidence.Observation {
	t.Helper()
	compiled, err := validation.CompileBundleSchema(offeringFS, "", "schema.json")
	if err != nil {
		t.Fatal(err)
	}
	scheme := runtime.NewScheme()
	_ = corev1.AddToScheme(scheme)
	cm := &corev1.ConfigMap{ObjectMeta: metav1.ObjectMeta{Namespace: "default", Name: "db-config"}, Data: map[string]string{"db.yaml": content}}
	cfg := contract.Configuration{Name: "db", Required: true, Ref: "../pg"}
	input := CollectInput{
		Namespace: "default",
		Contract:  &contract.Contract{Configurations: []contract.Configuration{cfg}},
		BundleFS:  fstest.MapFS{},
		ConfigRefs: validation.ConfigRefs{"db": {Name: "db", Ref: "../pg", Schema: compiled, SchemaPath: "schema.json",
			Offering: &contract.Contract{Service: contract.Service{Name: "postgresql"}}, OfferingFS: offeringFS, ProviderFS: offeringFS}},
		ConfigBindings: []unversioned.ConfigBinding{{Configuration: "db", Kind: "ConfigMap", Name: "db-config", Key: "db.yaml", Format: "yaml"}},
		Now:            time.Now(),
	}
	o := New(fake.NewClientBuilder().WithScheme(scheme).WithObjects(cm).Build())
	observations, _ := o.observeConfigurationsDim(context.Background(), input, evidence.Provenance{Collector: "test"}, input.Now)
	if len(observations) != 1 {
		t.Fatalf("observations = %d, want 1", len(observations))
	}
	return observations
}

// TestConformanceAfterApply drives the after_apply column of the core's
// conformance table: the running values of each row's fixture, judged
// against its offering, give the row's code at a values path.
func TestConformanceAfterApply(t *testing.T) {
	root := filepath.Join("..", "..", "..", "..", "pkg", "block", "testdata")
	raw, err := os.ReadFile(filepath.Join(root, "conformance.yaml"))
	if err != nil {
		t.Fatal(err)
	}
	var doc struct {
		Rows []struct {
			Name       string `json:"name"`
			Fixture    string `json:"fixture"`
			AfterApply string `json:"after_apply"`
		} `json:"rows"`
	}
	if err := yaml.Unmarshal(raw, &doc); err != nil {
		t.Fatal(err)
	}
	schema, err := os.ReadFile(filepath.Join(root, "conformance", "pg", "schema.json"))
	if err != nil {
		t.Fatal(err)
	}
	ran := 0
	for _, row := range doc.Rows {
		if row.AfterApply == "n/a" || strings.HasPrefix(row.AfterApply, "pending: ") { // a pending row names the story that adds its emitter
			continue
		}
		if row.AfterApply == string(refusal.ProducerResourceNotAllowed) {
			continue // what was composed, not the running values: crossplaneadapter.TestConformanceAfterApplyComposed drives it
		}
		t.Run(row.Name, func(t *testing.T) { checkAfterApplyRow(t, root, row.Fixture, row.AfterApply, schema) })
		ran++
	}
	if ran == 0 {
		t.Fatal("no conformance row reaches after apply")
	}
}

// checkAfterApplyRow judges the running values of one conformance fixture against the pg offering schema
// and fails unless they mismatch with afterApply at a values path.
func checkAfterApplyRow(t *testing.T, root, fixture, afterApply string, schema []byte) {
	t.Helper()
	var consumer struct {
		Configurations []struct {
			Values map[string]any `json:"values"`
		} `json:"configurations"`
	}
	raw, err := os.ReadFile(filepath.Join(root, "conformance", fixture, "pacto.yaml"))
	if err == nil {
		err = yaml.Unmarshal(raw, &consumer)
	}
	if err != nil || len(consumer.Configurations) == 0 {
		t.Fatalf("fixture %q: %v", fixture, err)
	}
	running, _ := yaml.Marshal(consumer.Configurations[0].Values)
	observations := offeringConfigInput(t, fstest.MapFS{"schema.json": {Data: schema}}, string(running))
	p, err := observations[0].GetConfigurationObservation()
	if err != nil || p.Conformant {
		t.Fatalf("got %+v, %v, want a mismatch", p, err)
	}
	if !slices.ContainsFunc(p.Mismatches, func(m evidence.ParameterMismatch) bool {
		return m.Code == afterApply && strings.HasPrefix(m.Path, "values.")
	}) {
		t.Fatalf("mismatches %+v, want %s at a values path", p.Mismatches, afterApply)
	}
}

// TestObserverOpenOfferingSchemaIsNoMismatch: an offering whose schema is
// open says nothing about the running value, so a value its schema accepts
// stays conformant and one it refuses is non-conformant with no parameter
// code, never OfferingSchemaOpen as a confirmed contradiction.
func TestObserverOpenOfferingSchemaIsNoMismatch(t *testing.T) {
	open := fstest.MapFS{"schema.json": {Data: []byte(`{"type":"object","properties":{"storageGi":{"type":"integer","maximum":500}}}`)}}
	for _, tc := range []struct {
		content    string
		conformant bool
	}{{"storageGi: 20\n", true}, {"storageGi: 900\n", false}} {
		p, err := offeringConfigInput(t, open, tc.content)[0].GetConfigurationObservation()
		if err != nil || p.Conformant != tc.conformant || len(p.Mismatches) != 0 {
			t.Errorf("%q: %+v, %v", tc.content, p, err)
		}
	}
}

// TestObserverReportsParameterCode: a running value outside an offering's
// parameter space is a mismatch named by the code block.Check gives it;
// values that are no object stay unnamed and non-conformant.
func TestObserverReportsParameterCode(t *testing.T) {
	offering := fstest.MapFS{"schema.json": {Data: []byte(`{"type":"object","additionalProperties":false,
		"properties":{"storageGi":{"type":"integer","maximum":500,"x-pacto-tier":"tunable"}}}`)}}
	for _, tc := range []struct {
		name, content string
		conformant    bool
		want          []evidence.ParameterMismatch
	}{
		{"inside", "storageGi: 20\n", true, nil},
		{"out of range", "storageGi: 900\n", false, []evidence.ParameterMismatch{{Code: "ParameterOutOfRange", Path: "values.storageGi"}}},
		{"no object", "- 900\n", false, nil},
	} {
		t.Run(tc.name, func(t *testing.T) {
			observations := offeringConfigInput(t, offering, tc.content)
			p, err := observations[0].GetConfigurationObservation()
			if err != nil || p.Conformant != tc.conformant || !slices.Equal(p.Mismatches, tc.want) {
				t.Fatalf("got %+v, %v, want conformant=%v mismatches %+v", p, err, tc.conformant, tc.want)
			}
		})
	}
}
