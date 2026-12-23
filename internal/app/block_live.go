package app

import (
	"cmp"
	"context"
	"errors"
	"maps"
	"slices"
	"strings"

	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/apimachinery/pkg/runtime/schema"
	"k8s.io/client-go/dynamic"

	"github.com/trianalab/pacto/v5/pkg/adapterkit"
	"github.com/trianalab/pacto/v5/pkg/block"
	"github.com/trianalab/pacto/v5/pkg/contract"
	"github.com/trianalab/pacto/v5/pkg/producer"
	"github.com/trianalab/pacto/v5/pkg/publish"
	"github.com/trianalab/pacto/v5/pkg/refusal"
)

// blockLive is the kernel's Live: the adapter b's live leg on the cluster
// the caller's own kube credentials reach (BlockCaller.Live), with the
// platform values of t's binding or t.Values. A caller with no cluster of
// its own (the dashboard, the shared HTTP /mcp) is
// LiveTestNeedsLocalCredentials.
func (s *Service) blockLive(ctx context.Context, b block.Block, t block.LiveTest) (*adapterkit.LiveReport, error) {
	caller := BlockCallerOf(ctx)
	if caller.LiveCluster == nil {
		return nil, block.LiveNeedsLocalCredentials()
	}
	c, iface, err := s.adapterAndInterface(ctx, b)
	if err != nil {
		return nil, err
	}
	platform := t.Values
	if t.Binding != "" {
		if platform, err = s.bindingValues(ctx, t.Binding); err != nil {
			return nil, err
		}
	}
	ic, re := block.ContractOf(iface)
	if re != nil {
		return nil, re
	}
	rep := adapterkit.Live(ctx, caller.LiveCluster, adapterkit.LiveInput{Interface: adapterkit.Bundle{Ref: iface.Ref.String(), Contract: ic, Files: iface.Files, Signer: iface.Provenance.Signer},
		Adapter: adapterkit.Bundle{Ref: b.Ref.String(), Contract: c, Files: b.Files}, Platform: platform, Namespace: t.Namespace})
	return &rep, nil
}

// adapterAndInterface is the adapter b's contract and the interface block
// its implements ref pins, read through the block registry.
func (s *Service) adapterAndInterface(ctx context.Context, b block.Block) (*contract.Contract, block.Block, error) {
	c, re := block.ContractOf(b)
	if re != nil {
		return nil, block.Block{}, re
	}
	if c.Service.Implements == nil {
		return nil, block.Block{}, refusal.New(refusal.AdapterInterfaceMismatch, "service.implements", "the adapter declares no service.implements, so it implements no interface")
	}
	iface, err := blockRegistry{s}.Resolve(ctx, block.ParseRef(contract.TrimOCIScheme(c.Service.Implements.Ref)))
	return c, iface, err
}

// bindingValues are the platform values the binding <offering>@<env>
// sets: the newest published offering of that name under the caller's
// registry (or the reference it names), its adapterValues under the
// environment's own values.
func (s *Service) bindingValues(ctx context.Context, binding string) (map[string]any, error) {
	offering, env, ok := strings.Cut(binding, "@")
	if i := strings.LastIndex(binding, "@"); i > 0 {
		offering, env, ok = binding[:i], binding[i+1:], true
	}
	if !ok || offering == "" || env == "" {
		return nil, refusal.New(refusal.ArgumentInvalid, "--binding", "name the binding as <offering>@<environment>")
	}
	r := block.ParseRef(contract.TrimOCIScheme(offering))
	reg := blockRegistry{s}
	if !strings.Contains(offering, "/") {
		registry := contract.TrimOCIScheme(BlockCallerOf(ctx).Declare.Registry)
		if registry == "" {
			return nil, refusal.New(refusal.NoRegistry, "--registry", "the binding "+binding+" names an offering by name: "+refusal.NameRegistry)
		}
		r = block.Ref{Repo: registry + "/" + offering}
	}
	if r.Digest == "" {
		d, err := reg.Head(ctx, r.Repo)
		if err != nil || d == "" {
			return nil, refusal.New(refusal.RegistryUnreadable, "--binding", "no published offering "+r.Repo+" was read: "+cmp.Or(errText(err), "none published"))
		}
		r.Digest = d
	}
	o, err := reg.Resolve(ctx, r)
	if err != nil {
		return nil, err
	}
	doc, err := producer.ParseBinding(o.Files[producer.OfferingFile])
	if err != nil {
		return nil, refusal.New(refusal.ContractInvalid, "--binding", err.Error())
	}
	out := maps.Clone(doc.AdapterValues)
	if out == nil {
		out = map[string]any{}
	}
	maps.Copy(out, doc.Adapters[env].Values)
	return out, nil
}

// kubeLive is adapterkit.LiveCluster over the caller's own dynamic
// client: Crossplane's XRDs at v2 (at v1 on a Crossplane before 2) and
// Compositions at v1, the composite by the plural its XRD names, and a
// Secret's key names only.
type kubeLive struct {
	dyn     dynamic.Interface
	plurals map[string]string // group/kind: plural, from the XRD Target read
}

// NewKubeLive is the live leg's cluster over dyn, the caller's own client.
func NewKubeLive(dyn dynamic.Interface) adapterkit.LiveCluster {
	return &kubeLive{dyn: dyn, plurals: map[string]string{}}
}

var (
	gvrXRDs    = schema.GroupVersionResource{Group: "apiextensions.crossplane.io", Version: "v2", Resource: "compositeresourcedefinitions"}
	gvrXRDsV1  = schema.GroupVersionResource{Group: "apiextensions.crossplane.io", Version: "v1", Resource: "compositeresourcedefinitions"}
	gvrSecrets = schema.GroupVersionResource{Version: "v1", Resource: "secrets"}
	gvrNS      = schema.GroupVersionResource{Version: "v1", Resource: "namespaces"}
	// gvrSelfReview answers who the caller's credentials authenticate as.
	gvrSelfReview = schema.GroupVersionResource{Group: "authentication.k8s.io", Version: "v1", Resource: "selfsubjectreviews"}
)

func (k *kubeLive) Identity(ctx context.Context) (string, error) {
	ns, err := k.dyn.Resource(gvrNS).Get(ctx, "kube-system", metav1.GetOptions{})
	if err != nil {
		return "", err
	}
	return string(ns.GetUID()), nil
}

// Target is the XRD that defines kind (as its composite or claim kind) in
// apiVersion's group, and the Compositions that select its composite kind.
func (k *kubeLive) Target(ctx context.Context, apiVersion, kind string) (map[string]any, map[string]map[string]any, error) {
	group, _, _ := strings.Cut(apiVersion, "/")
	// v2 first: a Crossplane before 2 serves XRDs at v1 only.
	xrds, err := k.dyn.Resource(gvrXRDs).List(ctx, metav1.ListOptions{})
	if err != nil {
		xrds, err = k.dyn.Resource(gvrXRDsV1).List(ctx, metav1.ListOptions{})
	}
	if err != nil {
		return nil, nil, err
	}
	for _, x := range xrds.Items {
		g, _, _ := unstructured.NestedString(x.Object, "spec", "group")
		xk, _, _ := unstructured.NestedString(x.Object, "spec", "names", "kind")
		ck, _, _ := unstructured.NestedString(x.Object, "spec", "claimNames", "kind")
		if g != group || (xk != kind && ck != kind) {
			continue
		}
		plural, _, _ := unstructured.NestedString(x.Object, "spec", "names", "plural")
		cplural, _, _ := unstructured.NestedString(x.Object, "spec", "claimNames", "plural")
		k.plurals[group+"/"+xk], k.plurals[group+"/"+ck] = plural, cplural
		comps, err := k.dyn.Resource(gvrCompositions).List(ctx, metav1.ListOptions{})
		if err != nil {
			return nil, nil, err
		}
		out := map[string]map[string]any{}
		for _, c := range comps.Items {
			api, _, _ := unstructured.NestedString(c.Object, "spec", "compositeTypeRef", "apiVersion")
			ref, _, _ := unstructured.NestedString(c.Object, "spec", "compositeTypeRef", "kind")
			if strings.HasPrefix(api, group+"/") && ref == xk {
				out[c.GetName()] = c.Object
			}
		}
		return x.Object, out, nil
	}
	return nil, nil, nil
}

// resource is the dynamic resource of apiVersion and kind in namespace.
func (k *kubeLive) resource(apiVersion, kind, namespace string) dynamic.ResourceInterface {
	group, version, _ := strings.Cut(apiVersion, "/")
	r := k.dyn.Resource(schema.GroupVersionResource{Group: group, Version: version, Resource: k.plurals[group+"/"+kind]})
	if namespace == "" {
		return r
	}
	return r.Namespace(namespace)
}

// Create creates obj; a live test composite carries the caller's own
// username as AnnotationLiveTester, which admission holds it to, so the
// object says whose test it is.
func (k *kubeLive) Create(ctx context.Context, obj map[string]any) error {
	u := &unstructured.Unstructured{Object: obj}
	if u.GetLabels()[adapterkit.LabelLiveTest] == "true" {
		who, err := k.whoami(ctx)
		if err != nil {
			return err
		}
		u.SetAnnotations(map[string]string{adapterkit.AnnotationLiveTester: who})
	}
	_, err := k.resource(u.GetAPIVersion(), u.GetKind(), u.GetNamespace()).Create(ctx, u, metav1.CreateOptions{FieldManager: "pacto-live-test"})
	return err
}

// whoami is the username the apiserver authenticates the caller as.
func (k *kubeLive) whoami(ctx context.Context) (string, error) {
	review := &unstructured.Unstructured{Object: map[string]any{"apiVersion": "authentication.k8s.io/v1", "kind": "SelfSubjectReview"}}
	got, err := k.dyn.Resource(gvrSelfReview).Create(ctx, review, metav1.CreateOptions{})
	if err != nil {
		return "", err
	}
	who, _, _ := unstructured.NestedString(got.Object, "status", "userInfo", "username")
	if who == "" {
		return "", errors.New("the cluster did not say who the caller is")
	}
	return who, nil
}

func (k *kubeLive) Get(ctx context.Context, apiVersion, kind, namespace, name string) (map[string]any, error) {
	u, err := k.resource(apiVersion, kind, namespace).Get(ctx, name, metav1.GetOptions{})
	if err != nil {
		return nil, err
	}
	return u.Object, nil
}

func (k *kubeLive) Delete(ctx context.Context, apiVersion, kind, namespace, name string) error {
	return k.resource(apiVersion, kind, namespace).Delete(ctx, name, metav1.DeleteOptions{})
}

// SecretKeys are the key names of the Secret namespace/name, sorted; its
// values are dropped as soon as they are read.
func (k *kubeLive) SecretKeys(ctx context.Context, namespace, name string) ([]string, error) {
	u, err := k.dyn.Resource(gvrSecrets).Namespace(namespace).Get(ctx, name, metav1.GetOptions{})
	if err != nil {
		return nil, err
	}
	data, _, _ := unstructured.NestedMap(u.Object, "data")
	return slices.Sorted(maps.Keys(data)), nil
}

// AttachConformance signs, with the caller's signer, the conformance proof
// of the adapter rep tested live and attaches it to its digest (D14): the
// static leg run again on the adapter and its interface, the live result,
// the hash of the platform values, the guarantees the live leg verified
// and a brownfield target's hashes. A failed or absent live leg, or a
// static leg that refuses the adapter, attaches nothing.
func (s *Service) AttachConformance(ctx context.Context, rep block.Report) error {
	live := rep.Live
	if rep.Ref.Digest == "" || live == nil || live.Result != adapterkit.ResultPassed {
		return refusal.New(refusal.ArgumentInvalid, "--attach", "only a published adapter whose live leg passed carries a conformance proof: test it by its pinned reference with --live")
	}
	reg := blockRegistry{s}
	b, err := reg.Resolve(ctx, rep.Ref)
	if err != nil {
		return err
	}
	c, iface, err := s.adapterAndInterface(ctx, b)
	if err != nil {
		return err
	}
	ic, re := block.ContractOf(iface)
	if re != nil {
		return re
	}
	st := adapterkit.Static(adapterkit.Bundle{Ref: iface.Ref.String(), Contract: ic, Files: iface.Files, Signer: iface.Provenance.Signer},
		adapterkit.Bundle{Ref: b.Ref.String(), Contract: c, Files: b.Files})
	if len(st.Refusals) > 0 {
		return &st.Refusals[0]
	}
	signer, err := s.declareSigner(ctx, BlockCallerOf(ctx).Declare.Signing, false)
	if err != nil {
		return err
	}
	return publish.AttachConformance(ctx, s.store(BlockCallerOf(ctx).Declare), signer.Signer, rep.Ref.Repo, rep.Ref.Digest, adapterkit.Proof{
		Interface: st.Interface, Core: st.Core, Adapter: st.Adapter, Kit: adapterkit.KitVersion, Serves: st.Serves, Narrows: st.Narrows,
		Guarantees: verifiedGuarantees(st.Guarantees, live.Verified), Live: live.Result, Platform: live.Platform, Brownfield: live.Brownfield})
}

// verifiedGuarantees is gs with each one the live leg verified (a
// restore.<source> guarantee when it verified the restore echo) verified.
func verifiedGuarantees(gs []adapterkit.Guarantee, verified []string) []adapterkit.Guarantee {
	out := slices.Clone(gs)
	for i, g := range out {
		head, _, _ := strings.Cut(g.Name, ".")
		if slices.Contains(verified, head) {
			out[i].Status = adapterkit.GuaranteeVerified
		}
	}
	return out
}
