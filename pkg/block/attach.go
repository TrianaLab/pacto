package block

import (
	"cmp"
	"maps"
	"slices"
	"strings"

	"github.com/trianalab/pacto/v5/pkg/adapterkit"
	"github.com/trianalab/pacto/v5/pkg/contract"
	"github.com/trianalab/pacto/v5/pkg/refusal"
	"github.com/trianalab/pacto/v5/pkg/schemax"
	"github.com/trianalab/pacto/v5/pkg/validation"
)

// AttachSide is one side of an attachment as the attach rule reads it:
// the offering a configuration claims, the canonical interface it
// implements (nil when it implements none or it was not read), the
// adapters its producers file binds and the claim's class, which picks the
// adapter. The reserved targets are AttachSide{Offering: contract.AttachService}
// and AttachSide{Offering: contract.AttachEnvironment}.
type AttachSide struct {
	Offering  string
	Interface *adapterkit.Bundle
	Adapters  validation.OfferingAdapters
	Class     string
}

// Attachment is the input an attachable lands on in a target: a dotted path
// of the target configuration's values, AttachClaim for the service itself
// and AttachEnvironmentInput for an environment. Environments are the
// environments whose adapter takes the input; nil when the interface core
// takes it, so every environment does.
type Attachment struct {
	Input        string   `json:"input"`
	Environments []string `json:"environments,omitempty"`
}

// The inputs of the reserved targets: the service's own claim of the
// attachable (its workload reads the claim's connection Secret) and the
// offerings an environment makes available in the platform map.
const (
	AttachClaim            = "configurations"
	AttachEnvironmentInput = "environments.<env>.offerings"
)

// Attach is the one attach rule the plan, the canvas read and every surface
// share: attachable a may attach to target t when a's interface lists t in
// attaches.to (by t's interface name, its family, its offering name or the
// reserved service or environment), and t takes it through an input marked
// x-pacto-dependency with a's interface or offering name: in t's interface
// core (every environment), else in the extensions schema of the adapter t
// binds in each of envs ("" reads the default adapter; none reads "").
// A pair a's interface does not list, or one no input takes, is
// AttachmentNotAccepted; so is one only some environments' adapters take,
// naming the others, while the attachments still say where it lands.
func Attach(a, t AttachSide, envs []string) ([]Attachment, *refusal.Refusal) {
	what := a.Offering
	if a.Interface == nil || a.Interface.Contract.Interface == nil || a.Interface.Contract.Interface.Attaches == nil {
		return nil, notAccepted("The offering " + what + " implements no interface that declares interface.attaches, so it attaches to nothing").
			WithCLI("attach an offering whose interface declares interface.attaches")
	}
	attaches, name := a.Interface.Contract.Interface.Attaches, a.Interface.Contract.Service.Name
	if !slices.ContainsFunc(targetWords(t), func(w string) bool { return slices.Contains(attaches.To, w) }) {
		return nil, notAccepted("the " + name + " interface attaches to " + strings.Join(attaches.To, ", ") + ", and " + describe(t) + " is none of them").
			WithCLI("attach it to one of: " + strings.Join(attaches.To, ", "))
	}
	switch t.Offering {
	case contract.AttachService:
		return []Attachment{{Input: AttachClaim}}, nil
	case contract.AttachEnvironment:
		return []Attachment{{Input: AttachEnvironmentInput}}, nil
	}
	names, tname, core := []string{name, a.Offering}, t.Offering, map[string]any(nil)
	if t.Interface != nil {
		tname, core = t.Interface.Contract.Service.Name, adapterkit.SchemaFile(*t.Interface, contract.CoreConfiguration)
	}
	if p := dependencyPath(core, names); p != "" {
		return []Attachment{{Input: p}}, nil
	}
	if len(envs) == 0 {
		envs = []string{""}
	}
	byInput := map[string][]string{}
	var refused []string
	for _, env := range envs {
		ref, _ := t.Adapters.Binding.AdapterFor(env, t.Class)
		ad, read := t.Adapters.ByRef[ref]
		if p := dependencyPath(ad.Ext, names); read && p != "" {
			in := schemax.ExtensionsProperty + "." + ad.Key + "." + p
			byInput[in] = append(byInput[in], env)
			continue
		}
		refused = append(refused, cmp.Or(env, "the default environment"))
	}
	var out []Attachment
	for _, in := range slices.Sorted(maps.Keys(byInput)) {
		out = append(out, Attachment{Input: in, Environments: byInput[in]})
	}
	if len(refused) == 0 {
		return out, nil
	}
	return out, notAccepted("neither the " + tname + " interface of " + t.Offering + " nor its adapter in " + strings.Join(refused, ", ") +
		" has an input marked x-pacto-dependency: " + name + ", so " + describe(t) + " does not take " + what + " there").
		WithCLI("choose an adapter that consumes " + name + " in " + strings.Join(refused, ", ") + ", or attach it to another target")
}

// AttachHint reports whether t is the target a's interface hints at
// (attaches.hint): a recommendation a canvas offers first, never the only
// target.
func AttachHint(a, t AttachSide) bool {
	if a.Interface == nil || a.Interface.Contract.Interface == nil || a.Interface.Contract.Interface.Attaches == nil {
		return false
	}
	return slices.Contains(targetWords(t), a.Interface.Contract.Interface.Attaches.Hint)
}

// notAccepted is the AttachmentNotAccepted refusal at edit.attach.
func notAccepted(msg string) *refusal.Refusal {
	return refusal.New(refusal.AttachmentNotAccepted, "edit.attach", msg)
}

// targetWords are the words of attaches.to that name t: a reserved target
// itself, else its offering, its interface's name and family.
func targetWords(t AttachSide) []string {
	if t.Interface == nil || t.Interface.Contract.Interface == nil {
		return []string{t.Offering}
	}
	return []string{t.Offering, t.Interface.Contract.Service.Name, t.Interface.Contract.Interface.Family}
}

// describe names t in a message.
func describe(t AttachSide) string {
	switch t.Offering {
	case contract.AttachService:
		return "the service itself"
	case contract.AttachEnvironment:
		return "an environment"
	}
	return "the offering " + t.Offering
}

// dependencyPath is the dotted path of the first property of schema, in
// key order and depth first, marked x-pacto-dependency with one of names;
// "" for none.
func dependencyPath(schema map[string]any, names []string) string {
	props, _ := schema["properties"].(map[string]any)
	for _, k := range slices.Sorted(maps.Keys(props)) {
		node, _ := props[k].(map[string]any)
		if dep, ok := schemax.Dependency(node); ok && slices.Contains(names, dep) {
			return k
		}
		if p := dependencyPath(node, names); p != "" {
			return k + "." + p
		}
	}
	return ""
}
