/*
Copyright 2026 TrianaLab.

Licensed under the MIT License.
See LICENSE file in the project root for full license text.
*/

package controller

import (
	"strings"

	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/apimachinery/pkg/runtime/schema"
)

// A Stage starts on any level (creating one is an admin action), and its
// startLevel never changes: only an autonomy operation moves the level.
var _ = Describe("Stage startLevel", func() {
	stage := func(name string, start any) *unstructured.Unstructured {
		spec := map[string]any{"service": map[string]any{"name": "payments"}, "environment": "prod",
			"applyRef": map[string]any{"name": "payments"}}
		if start != nil {
			spec["startLevel"] = start
		}
		u := &unstructured.Unstructured{Object: map[string]any{"metadata": map[string]any{"namespace": "default", "name": name}, "spec": spec}}
		u.SetGroupVersionKind(schema.GroupVersionKind{Group: "delivery.pacto.trianalab.io", Version: "v1", Kind: "Stage"})
		return u
	}

	It("accepts every level and refuses a name that is not one", func() {
		for _, r := range []string{"advise", "auto-nonbreaking", "autonomous"} {
			Expect(k8sClient.Create(ctx, stage("start-"+r, r))).To(Succeed(), r)
		}
		err := k8sClient.Create(ctx, stage("start-yolo", "yolo"))
		Expect(err).To(HaveOccurred())
		Expect(err.Error()).To(ContainSubstring("startLevel"))
	})

	It("defaults to observe and keeps startLevel fixed", func() {
		s := stage("start-default", nil)
		Expect(k8sClient.Create(ctx, s)).To(Succeed())
		got, _, _ := unstructured.NestedString(s.Object, "spec", "startLevel")
		Expect(got).To(Equal("observe"))
		Expect(unstructured.SetNestedField(s.Object, "advise", "spec", "startLevel")).To(Succeed())
		err := k8sClient.Update(ctx, s)
		Expect(err).To(HaveOccurred())
		Expect(err.Error()).To(ContainSubstring("startLevel is fixed at creation"))
	})
})

// A Stage's environment selects the values its applier may apply
// (values-<environment>.yaml, overlays/<environment>), so it is a DNS label
// and fixed at creation (TestStageEnvironmentPattern,
// TestStageEnvironmentImmutable).
var _ = Describe("Stage environment", func() {
	stage := func(name, env string) *unstructured.Unstructured {
		spec := map[string]any{"service": map[string]any{"name": "payments"}, "environment": env,
			"applyRef": map[string]any{"name": "payments"}}
		u := &unstructured.Unstructured{Object: map[string]any{"metadata": map[string]any{"namespace": "default", "name": name}, "spec": spec}}
		u.SetGroupVersionKind(schema.GroupVersionKind{Group: "delivery.pacto.trianalab.io", Version: "v1", Kind: "Stage"})
		return u
	}

	It("refuses an environment that is no DNS label", func() {
		for _, env := range []string{"../prod", "Prod", "prod/x", "-prod", "", strings.Repeat("a", 64)} {
			err := k8sClient.Create(ctx, stage("env-bad", env))
			Expect(err).To(HaveOccurred(), env)
			Expect(err.Error()).To(ContainSubstring("spec.environment"), env)
		}
		Expect(k8sClient.Create(ctx, stage("env-good", "pre-production"))).To(Succeed())
		Expect(k8sClient.Create(ctx, stage("env-longest", strings.Repeat("a", 63)))).To(Succeed())
	})

	It("keeps environment fixed", func() {
		s := stage("env-fixed", "production")
		Expect(k8sClient.Create(ctx, s)).To(Succeed())
		Expect(unstructured.SetNestedField(s.Object, "staging", "spec", "environment")).To(Succeed())
		err := k8sClient.Update(ctx, s)
		Expect(err).To(HaveOccurred())
		Expect(err.Error()).To(ContainSubstring("environment is fixed at creation; create a new Stage"))
		// Any other spec change still goes through.
		Expect(unstructured.SetNestedField(s.Object, "production", "spec", "environment")).To(Succeed())
		Expect(unstructured.SetNestedField(s.Object, true, "spec", "approval", "always")).To(Succeed())
		Expect(k8sClient.Update(ctx, s)).To(Succeed())
	})

	// An Operation copies the Stage's spec into status.policy when it
	// concludes; a Stage created before the rule keeps its environment, so
	// the copy is never checked against it.
	It("records an Operation policy whose environment predates the rule", func() {
		op := &unstructured.Unstructured{Object: map[string]any{
			"metadata": map[string]any{"namespace": "default", "name": "env-legacy-op"},
			"spec": map[string]any{"type": "delivery.pacto.trianalab.io/promote", "stage": "env-legacy-prod", "facet": "pointer",
				"actor": map[string]any{"user": "bot"}},
		}}
		op.SetGroupVersionKind(schema.GroupVersionKind{Group: "delivery.pacto.trianalab.io", Version: "v1", Kind: "Operation"})
		Expect(k8sClient.Create(ctx, op)).To(Succeed())
		for _, env := range []string{"prod_eu", "Prod", ""} {
			Expect(unstructured.SetNestedField(op.Object, map[string]any{"service": map[string]any{"name": "payments"}, "environment": env,
				"applyRef": map[string]any{"name": "payments"}}, "status", "policy")).To(Succeed())
			Expect(k8sClient.Status().Update(ctx, op)).To(Succeed(), env)
		}
	})
})

// TestOperationEnvironmentXValidation, as envtest specs: an Operation names
// exactly one of stage and environment, and one with environment and no
// Stage provisions.
var _ = Describe("Operation environment", func() {
	op := func(name string, spec map[string]any) *unstructured.Unstructured {
		spec["actor"] = map[string]any{"user": "bot"}
		u := &unstructured.Unstructured{Object: map[string]any{"metadata": map[string]any{"namespace": "default", "name": name}, "spec": spec}}
		u.SetGroupVersionKind(schema.GroupVersionKind{Group: "delivery.pacto.trianalab.io", Version: "v1", Kind: "Operation"})
		return u
	}
	const provision = "delivery.pacto.trianalab.io/provision"

	It("takes a Stage-less provision of an environment", func() {
		Expect(k8sClient.Create(ctx, op("env-op-ok", map[string]any{"type": provision, "facet": "provision", "environment": "pr-482"}))).To(Succeed())
	})

	It("refuses both, neither, and an environment on another type", func() {
		for name, spec := range map[string]map[string]any{
			"env-op-both":    {"type": provision, "facet": "provision", "stage": "payments-prod", "environment": "pr-482"},
			"env-op-neither": {"type": provision, "facet": "provision"},
			"env-op-promote": {"type": "delivery.pacto.trianalab.io/promote", "facet": "pointer", "environment": "pr-482"},
		} {
			err := k8sClient.Create(ctx, op(name, spec))
			Expect(err).To(HaveOccurred(), name)
			Expect(err.Error()).To(ContainSubstring("set exactly one of stage and environment"), name)
		}
	})
})
