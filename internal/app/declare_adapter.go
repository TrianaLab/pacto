package app

import (
	"bytes"
	"context"
	"maps"
	"slices"

	"gopkg.in/yaml.v3"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/runtime/schema"

	"github.com/trianalab/pacto/v4/pkg/adapterkit"
	"github.com/trianalab/pacto/v4/pkg/contract"
	"github.com/trianalab/pacto/v4/pkg/refusal"
)

// The files of an inferred offering the adapter draft reads: the source
// XRD and the Compositions that select it.
const (
	inferredObjectFile  = sourceDir + "/object.yaml"
	inferredClassesFile = sourceDir + "/classes.yaml"
)

// gvrCompositions are the Crossplane Compositions the draft reads the
// platform's connection Secret keys from.
var gvrCompositions = schema.GroupVersionResource{Group: "apiextensions.crossplane.io", Version: "v1", Resource: "compositions"}

// adapterSource writes the folder of an acceptance as an adapter (D17):
// the adapter adapterkit drafts from the contribution b's source XRD and
// Compositions over the interface the request pins. The connection Secret
// keys come from the Compositions the caller's cluster holds (none read
// without one: only the XRD's connectionSecretKeys count). A draft the kit
// refuses is refused here, before anything is written.
func (pl *declarePlanner) adapterSource(ctx context.Context, b *contract.Bundle) error {
	ref := contract.TrimOCIScheme(pl.req.Adapter.Implements)
	if _, _, digest := contract.SplitOCIRef(ref); digest == "" {
		return refusal.New(refusal.OfferingRefNotPinned, "--implements", "the interface "+ref+" pins no digest: pass it as <repository>@sha256:<hex>")
	}
	ib, err := pl.reg.Pull(ctx, ref)
	if err != nil {
		return refusal.New(refusal.RegistryUnreadable, "--implements", "reading "+ref+": "+err.Error())
	}
	files := adapterkit.FilesOf(b.FS)
	var classes struct {
		Compositions []struct{ Name string } `yaml:"compositions"`
	}
	_ = yaml.Unmarshal(files[inferredClassesFile], &classes) // none read: no class served, which the draft refuses
	var names []string
	for _, c := range classes.Compositions {
		names = append(names, c.Name)
	}
	iface := adapterkit.Bundle{Ref: ref, Contract: ib.Contract, Files: adapterkit.FilesOf(ib.FS)}
	keys, secret := pl.connectionSecret(ctx, names)
	d := adapterkit.DraftAdapter(adapterkit.DraftInput{Interface: iface,
		ImplementsRef: contract.OCIScheme + ref, Name: pl.offer, Version: pl.req.Version, Owner: pl.req.Owner, Key: adapterkit.KeyOf(pl.offer),
		XRD: files[inferredObjectFile], Compositions: names, SecretKeys: keys, SecretName: secret})
	if len(d.Refusals) > 0 {
		r := d.Refusals[0]
		return &r
	}
	for _, p := range slices.Sorted(maps.Keys(d.Files)) {
		if err := pl.writeFile(p, d.Files[p]); err != nil {
			return err
		}
	}
	pl.plan.Notes = append(pl.plan.Notes, "accepted as the adapter "+adapterkit.KeyOf(pl.offer)+" of "+ref+": no declared offering is created for its XRD; "+
		"test it with pacto block test adapter/"+pl.offer+" --live --binding <offering>@<environment>")
	// The kit's notes on the draft, such as ADAPTER_PARTIAL_COVERAGE for
	// the classes the platform's Compositions leave out.
	if c, err := contract.Parse(bytes.NewReader(d.Files[DefaultContractPath])); err == nil {
		for _, n := range adapterkit.Static(iface, adapterkit.Bundle{Ref: pl.req.Registry + "/" + pl.offer, Contract: c, Files: d.Files}).Notes {
			pl.plan.Notes = append(pl.plan.Notes, string(n.Code)+": "+n.Message)
		}
	}
	pl.rec = &contract.InferredRecord{Format: contract.InferredRecordFormat, Inputs: contract.InferredInputs{Pacto: pl.s.buildVersion()}, Fields: []contract.Inferred{}}
	return nil
}

// connectionSecret is the keys the connection Secret the Compositions
// named write, as the caller's cluster holds them, and its name as
// outputs.secret spells it (adapterkit.SecretNameOf); nil and "" without a
// cluster or when they cannot be read.
func (pl *declarePlanner) connectionSecret(ctx context.Context, names []string) (keys []string, name string) {
	if pl.req.Dynamic == nil {
		return nil, ""
	}
	var comps []map[string]any
	for _, n := range names {
		u, err := pl.req.Dynamic.Resource(gvrCompositions).Get(ctx, n, metav1.GetOptions{})
		if err != nil {
			return nil, ""
		}
		comps = append(comps, u.Object)
	}
	return adapterkit.SecretKeysOf(comps), adapterkit.SecretNameOf(comps)
}
