package fleet

import (
	"cmp"

	"github.com/trianalab/pacto/v5/pkg/prereq"
	"github.com/trianalab/pacto/v5/pkg/producer"
)

// OfferingConnection is what a claim of an offering gives the consuming
// workload in one environment, as the promoter's connection patch injects
// it into the workload's containers: the Secret the offering's outputs
// declare and each key the workload reads from it, under the name it reads
// it as when the configuration maps none (configurations[].env).
type OfferingConnection struct {
	Secret string                  `json:"secret" doc:"The Secret the keys land in, in the service's namespace: the name the claim gets when the request names the service and its configuration, else with {name} for the claim's resource name. Empty when the offering gives the workload no Secret"`
	Keys   []OfferingConnectionKey `json:"keys" nullable:"false" doc:"Each key the workload reads, in the order the offering's outputs list them"`
	None   string                  `json:"none,omitempty" doc:"Why the offering gives the workload no Secret, when it gives none"`
	Unread string                  `json:"unread,omitempty" doc:"Why Pacto cannot tell what the offering gives the workload; keys is empty then"`
	// Declared is the interface's outputs.keys: what every adapter of the
	// interface writes for the app, read even where the adapter is not.
	Declared []string     `json:"declared,omitempty" doc:"For an offering of an interface: the keys the interface's outputs declare every adapter writes for the app, said even when the adapter's own outputs are unread or land elsewhere"`
	TLS      []prereq.TLS `json:"tls,omitempty" doc:"With certificates: what each certificate on the claim changes in the workload, the variables the connection gains and where it mounts the CA (R15-fields)"`
}

// OfferingConnectionKey is one key a claim gives the workload: the key as
// the offering's outputs name it, the Secret key it is read from and the
// environment variable the workload reads it as when the configuration
// maps no other name.
type OfferingConnectionKey struct {
	Key       string `json:"key" doc:"The connection key, as the offering's outputs.keys names it: the key configurations[].env maps"`
	SecretKey string `json:"secretKey" doc:"The key of the Secret it is read from"`
	Env       string `json:"env" doc:"The environment variable the workload reads it as when configurations[].env maps no other name: the configuration and the key in upper snake case when the request names the configuration, else the key"`
	Example   string `json:"example,omitempty" doc:"With service and configuration: an example of the value that arrives, so the app's author knows what to expect; absent for a key Pacto has no example of (R15-fields)"`
}

// OfferingConnection is what a claim of the offering named gives the
// workload in env ("" for the default environment): the producers file of
// the adapter it binds there for the default class when it implements an
// interface, else its own, read from its current revision. An offering not
// in view, or a file or adapter that does not read, is Unread.
//
// ponytail: the default class's adapter; a class that binds another adapter
// in env can give other keys.
func (q *Query) OfferingConnection(offering, env string) OfferingConnection {
	out := OfferingConnection{Keys: []OfferingConnectionKey{}}
	providers := q.offeringProviders(offering)
	var b producer.Binding
	if im := q.implementationOf(offering, providers); im != nil {
		if im.iface != nil && im.iface.Contract.Interface != nil {
			out.Declared = im.iface.Contract.Interface.Outputs.Keys
		}
		ref, _ := im.binding.AdapterFor(env, "")
		ad, read := im.adapters.ByRef[ref]
		if !read {
			out.Unread = "the adapter offering " + offering + " binds in " + cmp.Or(env, "the default environment") + " is not in your view"
			return out
		}
		b = ad.Binding
		b.Outputs.SecretStore = im.binding.Outputs.SecretStore
	} else {
		var rev *ContractRevision
		var key ServiceKey
		for _, p := range providers { // the first provider by key that has a current revision
			if r := q.providerCurrentRevision(p); r != nil && (rev == nil || p.Key < key) {
				rev, key = r, p.Key
			}
		}
		if rev == nil {
			out.Unread = "no offering named " + offering + " is in your view"
			return out
		}
		var err error
		if b, err = bindingOf(rev); err != nil {
			out.Unread = "the producers file of offering " + offering + " does not read: " + err.Error()
			return out
		}
	}
	secret, ok := b.WorkloadSecret(producer.SecretNamePlaceholder)
	if !ok {
		out.None = cmp.Or(b.UndeclaredOutputs(), "its outputs land outside the workload's namespace, in an identity or a secrets store")
		return out
	}
	out.Secret = secret
	for _, k := range b.WorkloadKeys() {
		out.Keys = append(out.Keys, OfferingConnectionKey{Key: k, SecretKey: cmp.Or(b.Outputs.KeyMap[k], k), Env: k})
	}
	return out
}
