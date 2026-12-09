package delivery

import (
	"cmp"
	"context"
	"errors"
	"maps"
	"slices"
	"strings"

	"golang.org/x/mod/semver"

	"github.com/trianalab/pacto/v4/pkg/block"
	"github.com/trianalab/pacto/v4/pkg/contract"
	"github.com/trianalab/pacto/v4/pkg/producer"
	"github.com/trianalab/pacto/v4/pkg/refusal"
	"github.com/trianalab/pacto/v4/pkg/schemax"
	pactosemver "github.com/trianalab/pacto/v4/pkg/semver"
	"github.com/trianalab/pacto/v4/pkg/validation"
)

// InterfaceReader is what a provision reads to resolve a configuration
// that references a canonical interface (MQ1): Map is the platform map,
// Newest the digest-pinned reference of the newest published version of
// an offering, by name, and Resolve what a configuration naming that
// reference resolves to (the offering, its interface and adapters read).
// Why says why a reader reads none, and the configuration stays unknown.
type InterfaceReader struct {
	Map     *block.PlatformMap
	Newest  func(ctx context.Context, offering string) (string, error)
	Resolve func(ctx context.Context, ref string) validation.ResolvedConfigRef
	Why     string
}

// OfferingRegistry is the registry an InterfaceReader reads offerings
// through: their version tags and bundles. *oci.Client implements it.
type OfferingRegistry interface {
	Registry
	ListTags(ctx context.Context, repo string) ([]string, error)
	Resolve(ctx context.Context, ref string) (string, error)
}

// RegistryInterfaces is the InterfaceReader of an installation whose
// offerings are published under registry (<registry>/<offering>), the one
// the promoter and every client read: m is the platform map, nil when none
// is used (why says why, "" when none is published); Newest is the newest
// release of an offering and Resolve the offering a pinned reference
// names, both read through reg and bounded like every plan read.
func RegistryInterfaces(m *block.PlatformMap, why, registry string, reg OfferingRegistry) InterfaceReader {
	return InterfaceReader{Map: m, Why: why,
		Newest: func(ctx context.Context, offering string) (string, error) {
			repo := strings.TrimSuffix(contract.TrimOCIScheme(registry), "/") + "/" + offering
			bounded, cancel := WithRegistryTimeout(ctx)
			defer cancel()
			tags, err := reg.ListTags(bounded, repo)
			if err != nil {
				return "", errors.New(registryErr(ctx, err))
			}
			tag := pactosemver.Newest(tags)
			if tag == "" {
				return "", errors.New("no version of offering " + offering + " is published in " + repo)
			}
			dgst, err := reg.Resolve(bounded, repo+":"+tag)
			if err != nil {
				return "", errors.New(registryErr(ctx, err))
			}
			return repo + "@" + dgst, nil
		},
		Resolve: func(ctx context.Context, ref string) validation.ResolvedConfigRef {
			bounded, cancel := WithRegistryTimeout(ctx)
			defer cancel()
			c := &contract.Contract{PactoVersion: contract.Current(), Configurations: []contract.Configuration{{Name: "offering", Ref: contract.OCIScheme + contract.TrimOCIScheme(ref)}}}
			refs, _ := validation.ResolveConfigRefs(bounded, c, nil, validation.ConfigRefOptions{Resolver: registryResolver{reg}})
			return refs["offering"]
		}}
}

// interfaceRefusals are the resolution refusals that confirm a
// configuration cannot provision in the environment: the plan Fails on
// them. RegistryUnreadable is unknown, never a refusal.
var interfaceRefusals = []refusal.Code{refusal.InterfaceNotServed, refusal.OfferingNotAccepted,
	refusal.OfferingWithoutProducer, refusal.AdapterInterfaceMismatch}

// ResolveInterfaces is rev with each configuration that references a
// canonical interface resolved, in env, to the offering the platform map
// says serves it there (block.ResolveInterface, the one resolver), read at
// its newest published version. A configuration that does not resolve
// carries why in Err: a refusal naming the environment and the interface,
// or why Pacto could not tell. rev is never changed in place.
func ResolveInterfaces(ctx context.Context, rev Revision, env string, r InterfaceReader) Revision {
	return resolveInterfaces(rev, env, func(claim contract.Claim, cr validation.ResolvedConfigRef) validation.ResolvedConfigRef {
		return resolveInterface(ctx, claim, cr, env, r)
	})
}

// PlannedInterfaces is to with each configuration that references a
// canonical interface resolved, through resolve, to the offering plan's
// change for it renders: an intent renders what the approval covered,
// whatever the platform map or the registry's newest version say now.
func PlannedInterfaces(ctx context.Context, to Revision, plan *ProvisionPlan, resolve func(ctx context.Context, ref string) validation.ResolvedConfigRef) Revision {
	if resolve == nil || plan == nil {
		return to
	}
	return resolveInterfaces(to, plan.Environment, func(claim contract.Claim, cr validation.ResolvedConfigRef) validation.ResolvedConfigRef {
		for _, c := range plan.Changes {
			if c.Configuration == claim.Configuration && c.OfferingDigest != "" {
				return servedBy(cr, resolve(ctx, c.OfferingRepository+"@"+c.OfferingDigest))
			}
		}
		return cr
	})
}

// resolveInterfaces replaces, in a copy of rev's refs, each configuration
// of env's claims that references an interface with what resolve gives.
func resolveInterfaces(rev Revision, env string, resolve func(contract.Claim, validation.ResolvedConfigRef) validation.ResolvedConfigRef) Revision {
	if rev.Bundle == nil || rev.Bundle.Contract == nil {
		return rev
	}
	c := *rev.Bundle.Contract
	c.Environments = []contract.Environment{environment(rev, env)}
	claims, err := contract.ClaimsOf(&c, rev.Bundle.FS)
	if err != nil {
		return rev // provisionRequests says why
	}
	refs := maps.Clone(rev.ConfigRefs)
	for _, claim := range claims {
		if cr, ok := refs[claim.Configuration]; ok && referencesInterface(cr) {
			refs[claim.Configuration] = resolve(claim, cr)
		}
	}
	rev.ConfigRefs = refs
	return rev
}

// referencesAnInterface reports whether a configuration of revs
// references a canonical interface.
func referencesAnInterface(revs ...Revision) bool {
	for _, rev := range revs {
		for _, cr := range rev.ConfigRefs {
			if referencesInterface(cr) {
				return true
			}
		}
	}
	return false
}

// referencesInterface reports whether cr names a canonical interface
// rather than an offering.
func referencesInterface(cr validation.ResolvedConfigRef) bool {
	return cr.Err == nil && cr.Offering == nil && cr.Provider != nil && cr.Provider.Interface != nil
}

// resolveInterface resolves cr, which claim names, in env through r.
func resolveInterface(ctx context.Context, claim contract.Claim, cr validation.ResolvedConfigRef, env string, r InterfaceReader) validation.ResolvedConfigRef {
	iface, _ := block.InterfaceOf(cr.Ref)
	if r.Map == nil || r.Newest == nil || r.Resolve == nil {
		cr.Err = errors.New("configuration " + claim.Configuration + " references the interface " + iface + ": Pacto cannot tell which offering serves it in " + env + ": " +
			cmp.Or(r.Why, "no platform map is published"))
		return cr
	}
	class, _ := claimValues(claim, env)[schemax.ClassProperty].(string)
	var got validation.ResolvedConfigRef
	_, re := block.ResolveInterface(*r.Map, env, iface, class, func(offering string) (producer.Binding, error) {
		ref, err := r.Newest(ctx, offering)
		if err != nil {
			return producer.Binding{}, err
		}
		if got = r.Resolve(ctx, ref); got.Err != nil {
			return producer.Binding{}, got.Err
		}
		if got.Adapters == nil {
			return producer.Binding{}, errors.New(ref + " implements no interface")
		}
		return got.Adapters.Binding, nil
	})
	if re != nil {
		cr.Err = re
		return cr
	}
	return servedBy(cr, got)
}

// servedBy is got, the offering that serves the interface cr references,
// as cr's configuration: refused with AdapterInterfaceMismatch when the
// offering implements another interface or another major of it.
func servedBy(cr, got validation.ResolvedConfigRef) validation.ResolvedConfigRef {
	got.Name = cr.Name
	if got.Err != nil || got.Offering == nil {
		return got
	}
	want, _ := block.InterfaceOf(cr.Ref)
	at := "configurations." + cr.Name
	have := ""
	if got.Offering.Service.Implements != nil {
		have, _ = block.InterfaceOf(got.Offering.Service.Implements.Ref)
	}
	if have != want {
		got.Err = refusal.New(refusal.AdapterInterfaceMismatch, at, "offering "+got.Offering.Service.Name+" implements "+cmp.Or(have, "no interface")+", not the interface "+want+" the configuration references")
	} else if got.Interface != nil && got.Interface.Contract != nil && major(got.Interface.Contract.Service.Version) != major(cr.Provider.Service.Version) {
		got.Err = refusal.New(refusal.AdapterInterfaceMismatch, at, "offering "+got.Offering.Service.Name+" implements "+want+" "+got.Interface.Contract.Service.Version+
			", another major than the "+cr.Provider.Service.Version+" the configuration references")
	}
	return got
}

// major is the semver major of version, "" when it is none.
func major(version string) string { return semver.Major("v" + version) }

// interfaceRefusal is the code an unknown line of a provision plan starts
// with when it is an interface resolution refusal (interfaceRefusals).
func interfaceRefusal(u string) (refusal.Code, bool) {
	head, _, cut := strings.Cut(u, ": ")
	code, _ := refusal.Parse(head) // "" for a code outside the catalog, which is no interface refusal
	return code, cut && slices.Contains(interfaceRefusals, code)
}
