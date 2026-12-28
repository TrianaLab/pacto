package main

import (
	"context"
	"strings"
)

// dumpDiagStep prints best-effort diagnostics of a failed run (lib.sh
// dump_diag and, with starter, idp-catalog-lib.sh dump_starter). Nothing it
// runs can fail the step.
//
//	dumpDiag:
//	  namespace: NS
//	  starter: {appNamespace: NS, deliveryNamespace: NS, gatewayNamespace: NS, adapter: NAME, group: GROUP}
type dumpDiagStep struct {
	Namespace string       `yaml:"namespace"`
	Starter   *starterDiag `yaml:"starter,omitempty"`
}

type starterDiag struct {
	AppNamespace      string `yaml:"appNamespace"`
	DeliveryNamespace string `yaml:"deliveryNamespace"`
	GatewayNamespace  string `yaml:"gatewayNamespace"`
	Adapter           string `yaml:"adapter"`
	Group             string `yaml:"group"`
}

func init() { register("dumpDiag", func() Typed { return &dumpDiagStep{} }) }

// dump is one diagnostic: a header, then what the command printed.
type dump struct {
	header string
	argv   []string
}

func (d *dumpDiagStep) Run(ctx context.Context, r *Runner, s *scope, _ Action) error {
	ns, err := s.Expand(d.Namespace)
	if err != nil {
		return err
	}
	r.printf("== DIAGNOSTICS (namespace: %s) ==\n", orDefault(ns, "<none>"))
	list := []dump{
		{"pods (all namespaces)", kubectl("get", "pods", "-A")},
		{"events (" + ns + ", by time)", kubectl("get", "events", "-n", ns, "--sort-by=.lastTimestamp")},
		{"deployments (" + ns + ")", kubectl("describe", "deploy", "-n", ns)},
		// The Pacto CRs carry the verdict and the findings that produced it.
		{"pacto CRs (all namespaces)", kubectl("get", "pactos", "-A", "-o", "yaml")},
	}
	for _, dep := range []string{"pacto-operator", "pacto-dashboard", "pacto-evidence"} {
		list = append(list,
			dump{"logs deploy/" + dep + " (" + ns + ")", kubectl("logs", "-n", ns, "deploy/"+dep, "--all-containers", "--tail=200")},
			dump{"logs deploy/" + dep + " (" + ns + ", previous)", kubectl("logs", "-n", ns, "deploy/"+dep, "--all-containers", "--previous", "--tail=200")})
	}
	list = append(list, dump{"pvc (" + ns + ")", kubectl("get", "pvc", "-n", ns, "-o", "wide")})
	// Whether the Evidence Server can read the registry: readiness names the
	// subject that would not resolve, the targets carry the health block.
	if r.runIn(ctx, s, "", nil, "", kubectl("-n", ns, "get", "deploy", "pacto-evidence")...).ok() {
		list = append(list,
			dump{"evidence readiness/health (" + ns + ")", kubectl("-n", ns, "exec", "deploy/pacto-evidence", "--", "sh", "-c",
				"wget -qO- http://127.0.0.1:8686/api/evidence/v1/ready; echo; wget -qO- http://127.0.0.1:8686/api/evidence/v1/health; echo")},
			dump{"evidence registry read state (" + ns + ")", kubectl("-n", ns, "exec", "deploy/pacto-evidence", "--", "sh", "-c",
				"wget -qO- http://127.0.0.1:8686/api/evidence/v1/targets")})
	}
	if d.Starter != nil {
		starter, err := d.Starter.dumps(s, ns)
		if err != nil {
			return err
		}
		list = append(list, starter...)
	}
	for _, x := range list {
		if x.header != "" {
			r.printf("--- %s ---\n", x.header)
		}
		out := r.runIn(ctx, s, "", nil, "", x.argv...).combined()
		// The targets list is long: its head names the health block.
		if l := strings.SplitAfter(out, "\n"); strings.HasPrefix(x.header, "evidence registry") && len(l) > 30 {
			out = strings.Join(l[:30], "")
		}
		r.printf("%s", out)
	}
	return nil
}

func (d *starterDiag) dumps(s *scope, ns string) ([]dump, error) {
	f, err := s.expandAll([]string{d.AppNamespace, d.DeliveryNamespace, d.GatewayNamespace, d.Adapter, d.Group})
	if err != nil {
		return nil, err
	}
	app, dns, gw, adapter, g := f[0], f[1], f[2], f[3], f[4]
	xrs := strings.Join([]string{"postgresqls." + g, "buckets." + g, "routes." + g, "tlscertificates." + g, "oidcauths." + g}, ",")
	return []dump{
		{"XRs, Configurations and Functions", kubectl("get", xrs, "-A", "-o", "yaml")},
		// The kinds a smaller catalog may not define sit apart: an unknown
		// kind fails the whole get.
		{"", kubectl("get", "gateways."+g+",grpcroutes."+g+",dnsrecords."+g, "-A", "-o", "yaml")},
		{"", kubectl("get", "lgtms."+g+",observabilities."+g+",backups."+g, "-A", "-o", "yaml")},
		{"", kubectl("get", "configurations.pkg.crossplane.io,functions.pkg.crossplane.io,compositions.apiextensions.crossplane.io", "-o", "wide")},
		{"stages + operations (" + app + ")", kubectl("-n", app, "get", "stages,operations", "-o", "yaml")},
		{"gateways, routes, certificates, security policies", kubectl("get",
			"gateways.gateway.networking.k8s.io,httproutes.gateway.networking.k8s.io,certificates.cert-manager.io,securitypolicies.gateway.envoyproxy.io", "-A", "-o", "yaml")},
		{"", kubectl("get", "helmreleases.helm.toolkit.fluxcd.io,gatewayclasses.gateway.networking.k8s.io", "-A", "-o", "wide")},
		{"logs deploy/" + adapter + ", the promoter and Crossplane", kubectl("-n", ns, "logs", "deploy/"+adapter, "--tail=300")},
		{"", kubectl("-n", dns, "logs", "deploy/pacto-operator-delivery", "--tail=300")},
		{"", kubectl("-n", ns, "logs", "deploy/crossplane", "--tail=200")},
		{"", kubectl("-n", gw, "logs", "deploy/envoy-gateway", "--tail=200")},
	}, nil
}
