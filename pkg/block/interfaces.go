package block

import (
	"path"
	"strings"

	"github.com/trianalab/pacto/v4/pkg/contract"
	"github.com/trianalab/pacto/v4/pkg/producer"
	"github.com/trianalab/pacto/v4/pkg/refusal"
)

// InterfaceOf is the interface name a configuration ref names when it
// references a canonical interface (a repository under interfaces/, the
// catalog path of D19), false for any other ref.
func InterfaceOf(ref string) (string, bool) {
	repo := ParseRef(contract.TrimOCIScheme(ref)).Repo
	dir, name := path.Split(repo)
	return name, path.Base(strings.TrimSuffix(dir, "/")) == "interfaces" && name != ""
}

// Resolution is what an interface reference resolves to in one
// environment: the offering the platform map says serves the interface
// there, and the adapter that offering binds for the class (its ref and
// the binding path that names it).
type Resolution struct {
	Environment string `json:"environment"`
	Interface   string `json:"interface"`
	Offering    string `json:"offering"`
	Adapter     string `json:"adapter"`
	AdapterAt   string `json:"adapterAt"`
}

// ResolveInterface is the one resolver of an interface reference (MQ1):
// interface and environment to the offering the platform map m names under
// environments[].interfaces, then to the adapter that offering's producers
// file (read by binding) binds there for class ("" for none). An interface
// the map serves with no offering in env is InterfaceNotServed, one served
// by an offering env does not make available OfferingNotAccepted, a
// producers file that does not read RegistryUnreadable and an offering
// that binds no adapter for the class OfferingWithoutProducer. Plan, gate,
// provision, fleet and impact resolve through it on every surface.
func ResolveInterface(m PlatformMap, env, iface, class string, binding func(offering string) (producer.Binding, error)) (Resolution, *refusal.Refusal) {
	res := Resolution{Environment: env, Interface: iface}
	at := "environments." + env + ".interfaces." + iface
	e := m.environment(env)
	if e == nil || e.Interfaces[iface] == "" {
		return res, refusal.New(refusal.InterfaceNotServed, at, "the platform map names no offering that serves the interface "+iface+" in environment "+env)
	}
	res.Offering = e.Interfaces[iface]
	if r := m.unavailable(env, res.Offering); r != nil {
		r.Path = at
		return res, r
	}
	b, err := binding(res.Offering)
	if err != nil {
		return res, refusal.New(refusal.RegistryUnreadable, at, "reading the producers file of offering "+res.Offering+": "+err.Error())
	}
	res.Adapter, res.AdapterAt = b.AdapterFor(env, class)
	if res.Adapter == "" {
		return res, refusal.New(refusal.OfferingWithoutProducer, at, "offering "+res.Offering+" serves "+iface+" in "+env+" and binds no adapter for class "+class+" there")
	}
	return res, nil
}
