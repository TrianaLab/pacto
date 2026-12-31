package block

import (
	"encoding/json"
	"reflect"
	"strings"
	"testing"

	"github.com/trianalab/pacto/v5/pkg/adapterkit"
	"github.com/trianalab/pacto/v5/pkg/contract"
	"github.com/trianalab/pacto/v5/pkg/producer"
	"github.com/trianalab/pacto/v5/pkg/refusal"
	"github.com/trianalab/pacto/v5/pkg/validation"
)

// attachInterface is a canonical interface name of family, attaching to
// attaches (nil: none), whose core is core.
func attachInterface(name, family string, attaches *contract.InterfaceAttaches, core map[string]any) *adapterkit.Bundle {
	data, _ := json.Marshal(core)
	return &adapterkit.Bundle{
		Contract: &contract.Contract{Service: contract.Service{Name: name},
			Interface:      &contract.CanonicalInterface{Family: family, Attaches: attaches},
			Configurations: []contract.Configuration{{Name: contract.CoreConfiguration, Schema: "core.json"}}},
		Files: map[string][]byte{"core.json": data},
	}
}

// dependencyOn is a schema whose property at path (dotted) names another
// configuration providing offering.
func dependencyOn(offering string, path ...string) map[string]any {
	node := map[string]any{"type": "string", "x-pacto-dependency": offering}
	for i := len(path) - 1; i >= 0; i-- {
		node = map[string]any{"type": "object", "properties": map[string]any{path[i]: node}}
	}
	return node
}

func TestAttach(t *testing.T) {
	cert := AttachSide{Offering: "tls", Interface: attachInterface("certificate", "certificate",
		&contract.InterfaceAttaches{To: []string{"gateway", "relational", "cache", "service", "environment"}, Hint: "gateway"}, nil)}
	gateway := AttachSide{Offering: "gateway", Interface: attachInterface("gateway", "gateway", nil, dependencyOn("certificate", "tls", "certificate"))}
	// postgresql takes a certificate through the cloudnativepg adapter's
	// extensions only; aws-rds, bound in production, takes none.
	pg := AttachSide{Offering: "postgresql", Interface: attachInterface("postgresql", "relational", nil, dependencyOn("bucket", "backupBucket")),
		Adapters: validation.OfferingAdapters{
			Binding: producer.Binding{Adapter: "cnpg@sha256:1", Adapters: map[string]producer.AdapterBinding{"production": {Ref: "rds@sha256:2"}}},
			ByRef: map[string]validation.OfferingAdapter{
				"cnpg@sha256:1": {Key: "cloudnativepg", Ext: dependencyOn("tls", "tls", "certificate")},
				"rds@sha256:2":  {Key: "awsRds", Ext: dependencyOn("bucket", "snapshots")},
			}}}
	cache := AttachSide{Offering: "cache", Interface: attachInterface("cache", "keyValue", nil, nil)}
	queue := AttachSide{Offering: "queue", Interface: attachInterface("queue", "queue", nil, nil)}
	for name, tc := range map[string]struct {
		a, t   AttachSide
		envs   []string
		want   []Attachment
		refuse string // part of the AttachmentNotAccepted message; "" for none
		next   string
	}{
		"a gateway takes it in its core":           {a: cert, t: gateway, envs: []string{"production"}, want: []Attachment{{Input: "tls.certificate"}}},
		"the service itself takes its claim":       {a: cert, t: AttachSide{Offering: contract.AttachService}, want: []Attachment{{Input: AttachClaim}}},
		"an environment makes it available":        {a: cert, t: AttachSide{Offering: contract.AttachEnvironment}, want: []Attachment{{Input: AttachEnvironmentInput}}},
		"a database by its family, on its adapter": {a: cert, t: pg, envs: []string{"dev"}, want: []Attachment{{Input: "extensions.cloudnativepg.tls.certificate", Environments: []string{"dev"}}}},
		"the default adapter with no environments": {a: cert, t: pg, want: []Attachment{{Input: "extensions.cloudnativepg.tls.certificate", Environments: []string{""}}}},
		"one environment's adapter takes none": {a: cert, t: pg, envs: []string{"dev", "production"},
			want:   []Attachment{{Input: "extensions.cloudnativepg.tls.certificate", Environments: []string{"dev"}}},
			refuse: "nor its adapter in production has an input marked x-pacto-dependency: certificate", next: "choose an adapter that consumes certificate in production"},
		"a target its interface does not list": {a: cert, t: queue, refuse: "The certificate interface attaches to gateway, relational, cache, service, environment, and the offering queue is none of them",
			next: "attach it to one of: gateway, relational, cache, service, environment"},
		"a listed target with no input":                   {a: cert, t: cache, refuse: "nor its adapter in the default environment has an input", next: "choose an adapter that consumes certificate in the default environment"},
		"an offering whose interface attaches to nothing": {a: gateway, t: cert, refuse: "The offering gateway implements no interface that declares interface.attaches"},
		"an offering that implements no interface":        {a: AttachSide{Offering: "legacy"}, t: gateway, refuse: "The offering legacy implements no interface"},
		"a target that implements no interface":           {a: cert, t: AttachSide{Offering: "cache"}, refuse: "Neither the cache interface of cache nor its adapter in the default environment"},
	} {
		t.Run(name, func(t *testing.T) {
			got, r := Attach(tc.a, tc.t, tc.envs)
			if !reflect.DeepEqual(got, tc.want) {
				t.Fatalf("attachments %+v, want %+v", got, tc.want)
			}
			if tc.refuse == "" {
				if r != nil {
					t.Fatalf("refused %v", r)
				}
				return
			}
			if r == nil || r.Code != refusal.AttachmentNotAccepted || r.Path != "edit.attach" || !strings.Contains(r.Message, tc.refuse) || !strings.Contains(r.CLI, tc.next) {
				t.Fatalf("got %+v, want %q next %q", r, tc.refuse, tc.next)
			}
		})
	}
}

func TestAttachHint(t *testing.T) {
	cert := AttachSide{Offering: "tls", Interface: attachInterface("certificate", "certificate", &contract.InterfaceAttaches{To: []string{"gateway", "service"}, Hint: "gateway"}, nil)}
	gateway := AttachSide{Offering: "edge", Interface: attachInterface("gateway", "gateway", nil, nil)}
	if !AttachHint(cert, gateway) || AttachHint(cert, AttachSide{Offering: contract.AttachService}) || AttachHint(gateway, cert) {
		t.Fatal("the hint names the gateway interface alone")
	}
}

// TestAttachDescribesItsTarget: a refusal names the service itself, an
// environment or the offering it does not attach to.
func TestAttachDescribesItsTarget(t *testing.T) {
	for side, want := range map[string]string{contract.AttachService: "the service itself", contract.AttachEnvironment: "an environment", "cache": "the offering cache"} {
		if got := describe(AttachSide{Offering: side}); got != want {
			t.Errorf("%s: %q", side, got)
		}
	}
}
