package main

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"slices"
	"time"

	"github.com/trianalab/pacto/v4/examples/story"
	"github.com/trianalab/pacto/v4/pkg/dashboard"
	"github.com/trianalab/pacto/v4/pkg/fleet"
	"github.com/trianalab/pacto/v4/pkg/producer"
)

// What makes the demo's offerings (515-S5b): two producer declarations on
// the hub's registry and the producer the postgresql offering names per
// environment. cloudnative-pg is installed on the hub only; provider-aws
// installs on the hub and eu-prod, runs under an IRSA role on each and is
// missing on eu-prod, where postgresql's prod environment needs it. The
// cloud policies are generated from postgresql's allowlist with the same
// code pacto block get --detail install runs; nothing here is a published
// demo bundle (bundle versions are immutable).

// demoMaker is one producer declaration and what each member holds.
type demoMaker struct {
	doc       producer.Doc
	signer    string
	installed map[string]bool // member -> installed; a member absent was not read
}

// demoHosts are the environments each cluster hosts, which decide where an
// offering's producer is needed.
var demoHosts = map[string][]string{"production": {story.Test, story.Prod}, "eu-prod": {story.Prod}}

// demoPostgresCreates is postgresql's resource allowlist: what its
// producers may create for a claim.
var demoPostgresCreates = []producer.GVK{{Group: "rds.aws.upbound.io", Version: "v1beta1", Kind: "Instance"}, {Group: "postgresql.cnpg.io", Version: "v1", Kind: "Cluster"}}

func demoProducers() []demoMaker {
	return []demoMaker{
		{doc: producer.Doc{Kind: "Producer", Name: "cloudnative-pg", Version: "0.23.0", Spec: producer.Spec{Type: "chart",
			Package: "oci://ghcr.io/cloudnative-pg/charts/cloudnative-pg@sha256:" + makerDigest("cloudnative-pg 0.23.0"),
			Install: []producer.Install{{Member: "production"}},
		}}, signer: "oidc:alice@northwind.example", installed: map[string]bool{"production": true, "eu-prod": false}},
		{doc: producer.Doc{Kind: "Producer", Name: "provider-aws", Version: "1.14.0", Spec: producer.Spec{Type: "provider",
			Package: "xpkg.upbound.io/upbound/provider-aws@sha256:" + makerDigest("provider-aws 1.14.0"),
			Install: []producer.Install{{Member: "production"}, {Member: "eu-prod"}},
			Identity: []producer.Identity{
				{Member: "production", Cloud: "aws", Source: "IRSA", Principal: "arn:aws:iam::123456789012:role/pacto-provider-aws-production"},
				{Member: "eu-prod", Cloud: "aws", Source: "IRSA", Principal: "arn:aws:iam::210987654321:role/pacto-provider-aws-eu-prod"}},
		}}, signer: "oidc:alice@northwind.example", installed: map[string]bool{"production": true, "eu-prod": false}},
	}
}

// makerDigest is a fixed digest for what s names.
func makerDigest(s string) string {
	sum := sha256.Sum256([]byte(s))
	return hex.EncodeToString(sum[:])
}

// demoProducerRef is the declaration's ref on the hub's registry, pinned.
func demoProducerRef(d producer.Doc) string {
	return "oci://" + producer.Repository("demo.pacto.local", d.Name) + ":" + d.Version + "@sha256:" + makerDigest(d.Name+" declaration "+d.Version)
}

// demoProducerList is what /api/fleet/producers answers in the demo.
func demoProducerList(context.Context) (dashboard.ProducerList, error) {
	ps := demoProducers()
	refs := map[string]string{}
	for _, p := range ps {
		refs[p.doc.Name] = demoProducerRef(p.doc)
	}
	postgres := dashboard.OfferingProducers{Offering: "postgresql", RendersOn: producer.RendersOnWorkload, Producers: []dashboard.EnvironmentProducer{
		{Environment: story.Test, Producer: refs["cloudnative-pg"]}, {Environment: story.Prod, Producer: refs["provider-aws"]}}}
	l := dashboard.ProducerList{Offerings: []dashboard.OfferingProducers{postgres}, Level: "govern",
		AsOf: demoNow().Format(time.RFC3339), Completeness: fleet.CompletenessComplete}
	for _, p := range ps {
		l.Producers = append(l.Producers, demoProducerView(p, refs[p.doc.Name], postgres))
	}
	return l, nil
}

// demoProducerView is p as the producer list shows it: its state on each
// member, needed where o names it for an environment the member hosts.
func demoProducerView(p demoMaker, ref string, o dashboard.OfferingProducers) dashboard.ProducerView {
	d := p.doc
	v := dashboard.ProducerView{Ref: ref, Name: d.Name, Version: d.Version, Type: d.Spec.Type, Package: d.Spec.Package, Signer: p.signer, UsedBy: []string{o.Offering}}
	for _, in := range d.Spec.Install {
		c := dashboard.ProducerCluster{Member: in.Member, State: "missing",
			Next: fmt.Sprintf("pacto block get %s --detail install --cluster %s", ref, in.Member),
			Prompt: fmt.Sprintf("Producer %s %s installs on %s. Apply the manifests pacto block get --detail install prints on %s with that cluster's own credentials, then read this detail again.",
				d.Name, d.Version, in.Member, in.Member)}
		if p.installed[in.Member] {
			c.State = "installed"
		} else {
			c.Code = "ProducerNotInstalled"
		}
		for _, e := range o.Producers {
			c.Needed = c.Needed || e.Producer == ref && slices.Contains(demoHosts[in.Member], e.Environment)
		}
		c.Identity = demoCloudIdentity(d, in.Member, o.Offering)
		v.Clusters = append(v.Clusters, c)
	}
	return v
}

// demoCloudIdentity is the identity d runs under on member with the policy
// generated from offering's allowlist; nil when d names none there.
func demoCloudIdentity(d producer.Doc, member, offering string) *dashboard.CloudIdentity {
	i := slices.IndexFunc(d.Spec.Identity, func(id producer.Identity) bool { return id.Member == member })
	if i < 0 {
		return nil
	}
	id := d.Spec.Identity[i]
	doc, snip, unknown := producer.Policy(id.Cloud, member, producer.Account(id), []producer.Use{{Offering: offering, Creates: demoPostgresCreates}})
	return &dashboard.CloudIdentity{Cloud: id.Cloud, Source: id.Source, Principal: id.Principal, Policy: string(doc), Unknown: unknown,
		ProviderConfig: string(producer.ProviderConfig(id)), Terraform: snip.Terraform, CLI: snip.CLI, Export: snip.Export,
		Check: fmt.Sprintf("pacto block test producer/%s --registry demo.pacto.local --cluster %s --attached-policy attached.json", d.Name, member)}
}
