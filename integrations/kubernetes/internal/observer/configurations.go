/*
Copyright 2026.

Licensed under the MIT License.
See LICENSE file in the project root for full license text.
*/

package observer

import (
	"context"
	"encoding/json"
	"fmt"
	"slices"
	"strings"
	"time"

	"gopkg.in/yaml.v3"
	corev1 "k8s.io/api/core/v1"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"sigs.k8s.io/controller-runtime/pkg/client"

	unversioned "github.com/trianalab/pacto/integrations/kubernetes/v7/api/v1"
	"github.com/trianalab/pacto/v4/pkg/block"
	"github.com/trianalab/pacto/v4/pkg/contract"
	"github.com/trianalab/pacto/v4/pkg/evidence"
	"github.com/trianalab/pacto/v4/pkg/fleet"
	"github.com/trianalab/pacto/v4/pkg/refusal"
	"github.com/trianalab/pacto/v4/pkg/validation"
)

// observeConfigurationsDim observes all declared configurations (spec section 7.7 / B6 Secret + B7 ConfigMap).
// ponytail: uncached metadata-only Secret GET (INV-5); ConfigMap decode+validate+discard; stabilize() for NotFound negatives.
func (o *Observer) observeConfigurationsDim(ctx context.Context, input CollectInput, prov evidence.Provenance, now time.Time) ([]evidence.Observation, []ObservationWindowUpdate) {
	var observations []evidence.Observation
	var windowUpdates []ObservationWindowUpdate

	var provisioned []string
	for _, cfg := range input.Contract.Configurations {
		subj := evidence.SubjectRef{Kind: kindConfiguration, Name: cfg.Name}

		// Find binding for this configuration.
		binding := findConfigBinding(input.ConfigBindings, cfg.Name)
		if binding == nil {
			// No binding: a required configuration whose ref resolved is observed through its provisioning
			// report, any other required one is Unsupported (Unknown); optional configs emit nothing per spec.
			switch {
			case cfg.Required && input.Provisioned != nil && cfg.Ref != "" && input.ConfigRefs[cfg.Name].Provider != nil:
				provisioned = append(provisioned, cfg.Name)
			case cfg.Required:
				obs, _ := evidence.NewUnobserved(evidence.ConfigurationPresent, subj, evidence.Unsupported, prov)
				observations = append(observations, obs)
			}
			continue
		}

		// Route by binding kind.
		switch binding.Kind {
		case resourceSecret:
			obs, updates := o.observeSecretConfiguration(ctx, input, cfg, binding, subj, prov, now)
			observations = append(observations, obs)
			windowUpdates = append(windowUpdates, updates...)
		case resourceConfigMap:
			obs, updates := o.observeConfigMapConfiguration(ctx, input, cfg, binding, subj, prov, now)
			observations = append(observations, obs)
			windowUpdates = append(windowUpdates, updates...)
		}
	}

	return append(observations, observeProvisioned(ctx, input, provisioned, prov, now)...), windowUpdates
}

// observeProvisioned observes the required configurations names, which no binding gives the workload (an
// offering that gives it no keys, such as a route or a certificate), through the signed provisioning reports
// the Evidence Server serves, read and matched to this revision, configuration and environment as every
// fleet client reads them (fleet.ConfigurationsProvisioned): a report about an earlier revision, read
// through EarlierRevision, covers this one only when its published request (PublishedContract, before
// spec.overrides) asked for exactly the same resource of an offering ConfigRefs resolved. Reports read in
// part leave a configuration none speaks for Failed (Unknown), with why.
func observeProvisioned(ctx context.Context, input CollectInput, names []string, prov evidence.Provenance,
	now time.Time) []evidence.Observation {
	if len(names) == 0 {
		return nil
	}
	raws, why := input.Provisioned(ctx)
	read := fleet.ConfigurationsRead{Ref: input.ContractRef, Digest: input.BundleDigest,
		Environment: input.Environment, Namespace: input.Namespace, Bundle: &contract.Bundle{Contract: input.Contract, FS: input.BundleFS},
		Names: names, Raws: raws, Now: now, AdapterSilence: input.AdapterSilence}
	if input.EarlierRevision != nil && input.PublishedContract != nil {
		// The provision plan compares the published requests: spec.overrides never reach a provision.
		read.Bundle.Contract = input.PublishedContract
		read.Earlier = func(digest string) *contract.Bundle { return input.EarlierRevision(ctx, digest) }
		read.Providers = map[string]*contract.Contract{}
		for _, cfg := range input.PublishedContract.Configurations {
			if slices.Contains(names, cfg.Name) {
				read.Providers[cfg.Ref] = input.ConfigRefs[cfg.Name].Provider
			}
		}
	}
	out := fleet.ConfigurationsProvisioned(read)
	if why == "" {
		return out
	}
	if len(why) > evidence.MaxObservationDetail {
		why = strings.ToValidUTF8(why[:evidence.MaxObservationDetail], "")
	}
	for i, obs := range out {
		if obs.Outcome != evidence.Observed {
			out[i], _ = evidence.NewUnobservedDetail(evidence.ResourceProvisioned, obs.Subject, evidence.Failed, prov, why)
		}
	}
	return out
}

// findConfigBinding locates the binding for a given configuration name.
func findConfigBinding(bindings []unversioned.ConfigBinding, cfgName string) *unversioned.ConfigBinding {
	for i := range bindings {
		if bindings[i].Configuration == cfgName {
			return &bindings[i]
		}
	}
	return nil
}

// observeSecretConfiguration observes a Secret-backed configuration (B6 metadata-only). Spec section 7.7.
// ponytail: PartialObjectMetadata GET, no .Data read; presence -> Insufficient; NotFound -> windowed.
func (o *Observer) observeSecretConfiguration(
	ctx context.Context,
	input CollectInput,
	cfg contract.Configuration,
	binding *unversioned.ConfigBinding,
	subj evidence.SubjectRef,
	prov evidence.Provenance,
	now time.Time,
) (evidence.Observation, []ObservationWindowUpdate) {
	// Metadata-only GET (INV-5: Secret data is never requested; the metadata, kubectl's last-applied
	// annotation included, is dropped unread), uncached: no Secret
	// informer starts, so a namespaced or name-scoped get grant is enough.
	partial := &metav1.PartialObjectMetadata{}
	partial.SetGroupVersionKind(corev1.SchemeGroupVersion.WithKind("Secret"))
	reader := o.reader
	if reader == nil {
		reader = o.client
	}
	err := reader.Get(ctx, client.ObjectKey{Namespace: input.Namespace, Name: binding.Name}, partial)

	if apierrors.IsForbidden(err) {
		return forbiddenSecret(input, cfg, binding.Name, subj, prov)
	}
	if err != nil {
		return o.missingOrFailed(err, input, cfg, subj, prov, now)
	}

	// Secret present (metadata-only) -> Insufficient (existence established, conformance unverified).
	obs, _ := evidence.NewUnobserved(evidence.ConfigurationPresent, subj, evidence.Insufficient, prov)
	return obs, resetWindow(kindConfiguration, cfg.Name)
}

// forbiddenSecret is a Secret the operator has no grant to read. That is how the operator is installed,
// not a failed collection: Unsupported (Unknown, never satisfied) with a Detail that names the missing
// grant, and the window restarts, so a period the operator could not observe never counts toward ABSENT.
func forbiddenSecret(input CollectInput, cfg contract.Configuration, name string, subj evidence.SubjectRef, prov evidence.Provenance) (evidence.Observation, []ObservationWindowUpdate) {
	ref := input.Namespace + "/" + name
	detail := fmt.Sprintf("the operator may not read Secret %s; list %s in controller.secretGrants", ref, ref)
	if input.Scoped {
		// A scoped operator only reconciles watched namespaces, where the chart grants secrets get,
		// so the grant that is missing is that Role or its binding, never the namespace.
		detail = fmt.Sprintf("the operator may not read Secret %s although it watches %s; check the chart's watch Role and RoleBinding in %s or list %s in controller.secretGrants", ref, input.Namespace, input.Namespace, ref)
	}
	obs, err := evidence.NewUnobservedDetail(evidence.ConfigurationPresent, subj, evidence.Unsupported, prov, detail)
	if err != nil {
		// ponytail: a name too long for the bounded Detail drops the hint; the outcome still reads Unknown.
		obs, _ = evidence.NewUnobserved(evidence.ConfigurationPresent, subj, evidence.Unsupported, prov)
	}
	return obs, resetWindow(kindConfiguration, cfg.Name)
}

// missingOrFailed classifies a failed GET of a configuration's backing object:
// NotFound is a windowed negative (beyond the window, confirmed absent:
// Present=false, Conformant=false -> CONFIGURATION_ABSENT); any other API error
// (RBAC-denied / other) is Failed.
func (o *Observer) missingOrFailed(
	err error,
	input CollectInput,
	cfg contract.Configuration,
	subj evidence.SubjectRef,
	prov evidence.Provenance,
	now time.Time,
) (evidence.Observation, []ObservationWindowUpdate) {
	if client.IgnoreNotFound(err) != nil {
		o.fail("configurations", err)
		obs, _ := evidence.NewUnobserved(evidence.ConfigurationPresent, subj, evidence.Failed, prov)
		return obs, nil
	}
	return windowed(input, kindConfiguration, cfg.Name, evidence.NewConfigurationPresent(subj, false, false, prov), now)
}

// observeConfigMapConfiguration observes a ConfigMap-backed configuration (B7 decode+validate). Spec section 7.7.
// ponytail: decode key+format, validate against local schema, discard content, emit boolean result only.
func (o *Observer) observeConfigMapConfiguration(
	ctx context.Context,
	input CollectInput,
	cfg contract.Configuration,
	binding *unversioned.ConfigBinding,
	subj evidence.SubjectRef,
	prov evidence.Provenance,
	now time.Time,
) (evidence.Observation, []ObservationWindowUpdate) {
	// GET the ConfigMap.
	cm := &corev1.ConfigMap{}
	err := o.client.Get(ctx, client.ObjectKey{Namespace: input.Namespace, Name: binding.Name}, cm)

	if err != nil {
		return o.missingOrFailed(err, input, cfg, subj, prov, now)
	}

	// ConfigMap exists. Without Key+Format -> Insufficient (existence-only, never full-conformance).
	if binding.Key == "" || binding.Format == "" {
		obs, _ := evidence.NewUnobserved(evidence.ConfigurationPresent, subj, evidence.Insufficient, prov)
		return obs, resetWindow(kindConfiguration, cfg.Name)
	}

	// With Key+Format: decode+validate the named key.
	content, ok := cm.Data[binding.Key]
	if !ok {
		// Key missing in ConfigMap -> Insufficient (parse failure).
		obs, _ := evidence.NewUnobserved(evidence.ConfigurationPresent, subj, evidence.Insufficient, prov)
		return obs, resetWindow(kindConfiguration, cfg.Name)
	}

	// Parse the content by Format (yaml/json).
	parsed, parseErr := parseConfigContent(content, binding.Format)
	if parseErr != nil {
		// Parse failure -> Insufficient.
		obs, _ := evidence.NewUnobserved(evidence.ConfigurationPresent, subj, evidence.Insufficient, prov)
		return obs, resetWindow(kindConfiguration, cfg.Name)
	}

	// Validate parsed doc against the configuration's local schema, or the resolved schema of its ref.
	conforms, mismatches, err := validateConfigAgainstSchema(ctx, parsed, cfg, input)
	if err != nil {
		// Schema remote/unresolvable -> Insufficient (collector cannot validate).
		obs, _ := evidence.NewUnobserved(evidence.ConfigurationPresent, subj, evidence.Insufficient, prov)
		return obs, resetWindow(kindConfiguration, cfg.Name)
	}

	// Discard source content (INV-5). Emit only the result: conformance and, for an offering's
	// values, the parameter code and path of each mismatch, never a value.
	// Conformant=true (satisfied) or Conformant=false -> CONFIGURATION_MISMATCH.
	obs := evidence.NewConfigurationPresent(subj, true, conforms, prov, mismatches...)
	return obs, resetWindow(kindConfiguration, cfg.Name)
}

// parseConfigContent parses a config value by format (yaml|json). Returns the parsed document as any.
// ponytail: yaml/json unmarshal into any, return parsed doc for schema validation.
func parseConfigContent(content, format string) (any, error) {
	var parsed any
	var err error
	switch format {
	case formatYAML:
		err = yaml.Unmarshal([]byte(content), &parsed)
	case "json":
		err = json.Unmarshal([]byte(content), &parsed)
	default:
		return nil, fmt.Errorf("unsupported format: %s", format)
	}
	return parsed, err
}

// validateConfigAgainstSchema validates a parsed config document against the configuration's local schema,
// or against the provider schema its ref resolved to (input.ConfigRefs), and returns the parameter
// mismatches of an offering's values. error != nil means schema unresolvable (unresolved ref / not in bundle).
// cfg.Schema is a BUNDLE-RELATIVE PATH, not inline JSON — same reading as pkg/validation/crossfield.go.
func validateConfigAgainstSchema(ctx context.Context, parsed any, cfg contract.Configuration, input CollectInput) (bool, []evidence.ParameterMismatch, error) {
	// Ref schema: the resolved provider schema, or unresolved -> error (Insufficient).
	if cfg.Ref != "" {
		resolved := input.ConfigRefs[cfg.Name]
		if resolved.Schema == nil {
			return false, nil, fmt.Errorf("remote ref schema could not be resolved")
		}
		mismatches := parameterMismatches(ctx, resolved, parsed)
		return resolved.Schema.Validate(parsed) == nil && len(mismatches) == 0, mismatches, nil
	}
	if cfg.Schema == "" {
		// No schema -> cannot validate -> error.
		return false, nil, fmt.Errorf("no schema defined")
	}
	// Inline contracts carry no bundle files, so the declared schema path cannot be read.
	if input.BundleFS == nil {
		return false, nil, fmt.Errorf("no bundle filesystem to read schema %q from", cfg.Schema)
	}
	compiledSchema, err := validation.CompileBundleSchema(input.BundleFS, input.BundleDigest, cfg.Schema)
	if err != nil {
		return false, nil, err
	}
	// Validate the parsed doc: a failure is non-conformance, not an error.
	return compiledSchema.Validate(parsed) == nil, nil, nil
}

// parameterMismatches judges the values a configuration hands an offering with block.Check, the
// validator pacto check and the delivery gate use, so a running value gets the code and path it
// gets before it ships. nil when the ref names no offering whose schema reads, or the values are
// not an object. OfferingSchemaOpen describes the offering's schema, not the running value, so it
// is no mismatch: conformance then rests on the schema's own validation. A rule block.Check
// cannot judge here (an installation list, a sibling configuration) is no mismatch either:
// conformance is the value against the contract, and those rules are installation policy the
// pacto.parameters gate (Unknown when unread) and the composition (composes nothing) judge
// before the value runs.
func parameterMismatches(ctx context.Context, r validation.ResolvedConfigRef, parsed any) []evidence.ParameterMismatch {
	params, why := validation.OfferingSchema(r)
	values, ok := parsed.(map[string]any)
	if why != "" || !ok {
		return nil
	}
	var out []evidence.ParameterMismatch
	for _, f := range block.Check(ctx, block.Input{Block: block.Block{Params: params}, Values: values}) {
		if f.Code != refusal.OfferingSchemaOpen {
			out = append(out, evidence.ParameterMismatch{Code: string(f.Code), Path: f.Path})
		}
	}
	return out
}
