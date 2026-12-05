package main

import (
	"testing"

	"github.com/trianalab/pacto/integrations/kubernetes/v7/internal/component"
)

const (
	adapterNeeds = "--crossplane-adapter-auto needs --crossplane-adapter-image, " +
		"--crossplane-adapter-records-repository, --crossplane-adapter-recorder-trust and OPERATOR_DEPLOYMENT_NAME"
	installerNeeds = "--producer-installer-auto needs --producer-installer-image, --producer-installer-publishers, " +
		"--registry and OPERATOR_DEPLOYMENT_NAME"
	badQuantity = `quantities must match the regular expression '^([+-]?[0-9.]+)([eEinumkKMGTP]*[-+]?[0-9]*)$'`
)

// TestAdapterWorkloadErrors (452-R1, operator-11) pins the error each
// invalid provider adapter input stops the operator with.
func TestAdapterWorkloadErrors(t *testing.T) {
	ok := adapterOptions{auto: true, image: "ghcr.io/trianalab/pacto-delivery:1.0.0", records: "ghcr.io/acme/records",
		trust: "pacto-delivery/recorder-trust"}
	for _, c := range []struct {
		name     string
		edit     func(*adapterOptions)
		fullname string
		want     string
	}{
		{"no image", func(a *adapterOptions) { a.image = "" }, "pacto", adapterNeeds},
		{"no records", func(a *adapterOptions) { a.records = "" }, "pacto", adapterNeeds},
		{"trust not namespace/name", func(a *adapterOptions) { a.trust = "recorder-trust" }, "pacto", adapterNeeds},
		{"no fullname", func(*adapterOptions) {}, "", adapterNeeds},
		{"latest image", func(a *adapterOptions) { a.image = "ghcr.io/trianalab/pacto-delivery" }, "pacto",
			"crossplane adapter image must not use 'latest' tag: ghcr.io/trianalab/pacto-delivery"},
		{"bad cpu request", func(a *adapterOptions) { a.resources = component.Resources{CPURequest: "lots"} }, "pacto",
			`invalid crossplane adapter cpu-request quantity "lots": ` + badQuantity},
	} {
		t.Run(c.name, func(t *testing.T) {
			t.Setenv("OPERATOR_DEPLOYMENT_NAME", c.fullname)
			a := ok
			c.edit(&a)
			_, err := newAdapter(nil, &options{adapter: a})
			if err == nil || err.Error() != c.want {
				t.Fatalf("got %v, want %s", err, c.want)
			}
		})
	}
}

// TestInstallerWorkloadErrors (452-R1, operator-11) pins the error each
// invalid producer installer input stops the operator with.
func TestInstallerWorkloadErrors(t *testing.T) {
	ok := installerOptions{auto: true, image: "ghcr.io/trianalab/pacto-delivery:1.0.0", publishers: "pacto-publishers"}
	for _, c := range []struct {
		name               string
		edit               func(*installerOptions)
		registry, fullname string
		want               string
	}{
		{"no image", func(p *installerOptions) { p.image = "" }, "ghcr.io/acme", "pacto", installerNeeds},
		{"no publishers", func(p *installerOptions) { p.publishers = "" }, "ghcr.io/acme", "pacto", installerNeeds},
		{"no registry", func(*installerOptions) {}, "", "pacto", installerNeeds},
		{"no fullname", func(*installerOptions) {}, "ghcr.io/acme", "", installerNeeds},
		{"latest image", func(p *installerOptions) { p.image = "ghcr.io/trianalab/pacto-delivery:latest" },
			"ghcr.io/acme", "pacto",
			"producer installer image must not use 'latest' tag: ghcr.io/trianalab/pacto-delivery:latest"},
		{"bad memory limit", func(p *installerOptions) { p.resources = component.Resources{MemoryLimit: "lots"} },
			"ghcr.io/acme", "pacto",
			`invalid producer installer memory-limit quantity "lots": ` + badQuantity},
	} {
		t.Run(c.name, func(t *testing.T) {
			p := ok
			c.edit(&p)
			if err := installerWorkload(p, c.registry, c.fullname).Validate(); err == nil || err.Error() != c.want {
				t.Fatalf("got %v, want %s", err, c.want)
			}
		})
	}
	if err := installerWorkload(ok, "ghcr.io/acme", "pacto").Validate(); err != nil {
		t.Fatal(err)
	}
}
