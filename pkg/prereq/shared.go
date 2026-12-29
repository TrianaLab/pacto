package prereq

import (
	"slices"
	"strings"

	"github.com/trianalab/pacto/v5/pkg/validation"
)

// HostFor is the address a service labelled label answers at under a
// gateway's base domain base in env: <label>.<env>.<base>, or <label>.<base>
// where base already names env; "" with no base.
func HostFor(label, env, base string) string {
	switch {
	case base == "":
		return ""
	case slices.Contains(strings.Split(base, "."), env):
		return label + "." + base
	}
	return label + "." + env + "." + base
}

// SharedFit is why the shared gateway g is not offered to the service svc
// that runs in envs, "" when it is (R12-07, R15-fields: the server's rule, the
// builder's Add list reads it): a gateway whose certificates and base domains
// were not read is not offered yet, one that runs in none of the service's
// environments is not offered, and one whose certificates leave out an
// address the service would answer at through it (HostFor, in each
// environment both run in) is not offered, naming what they cover.
func SharedFit(svc string, envs []string, g *Gateway) string {
	if g == nil || g.Certs == nil || g.Domains == nil {
		return "not offered yet: Pacto has not read its certificate and base domains"
	}
	in := slices.DeleteFunc(slices.Clone(envs), func(e string) bool { return len(g.Delivered) > 0 && !slices.Contains(g.Delivered, e) })
	if len(in) == 0 {
		return "not offered: it runs in none of the environments " + svc + " runs in"
	}
	var miss []string
	for _, e := range in {
		h := HostFor(svc, e, g.Domains[e])
		if h == "" {
			return "not offered: it has no base domain where the service runs"
		}
		if !slices.ContainsFunc(g.Certs, func(c string) bool { return Covers(c, h) }) {
			miss = append(miss, h)
		}
	}
	if len(miss) == 0 {
		return ""
	}
	only := "it has no certificate"
	if len(g.Certs) > 0 {
		only = "its certificate covers only " + strings.Join(g.Certs, ", ")
	}
	return "not offered: " + only + ", not " + strings.Join(miss, " or ")
}

// Address is where a service answers in Env.
type Address struct {
	Env  string `json:"env"`
	Host string `json:"host" doc:"Its address there; empty where Pacto cannot tell"`
}

// AddressesOf is where a service labelled label answers through a gateway
// whose base domain in each environment is domains (R15-fields, the
// builder's Public address reads it): each of envs' address by the host
// rule (HostFor), and once, the address of a host set once in the contract,
// <label>.<base> under the first environment's base domain; "" where the
// gateway has none.
func AddressesOf(label string, envs []string, domains map[string]string) (per []Address, once string) {
	per = []Address{}
	for _, e := range envs {
		per = append(per, Address{Env: e, Host: HostFor(label, e, domains[e])})
		if once == "" && domains[e] != "" {
			once = label + "." + domains[e]
		}
	}
	return per, once
}

// CertHost is the host a certificate on the block target of service
// suggests (cold test 15 B1, R15-fields; the builder's certificate form reads
// it): for an issuer trusted only inside the platform, the name the app
// reaches target by inside the cluster, which needs no DNS record; else
// target under the first of domains named outright (a wildcard entry names
// no host), under the service by the host rule (HostFor), or alone when the
// certificate is on the service itself (onService); "" with neither. The
// plan judges the host it is given by the one host rule
// (validation.HostAllowedFor).
func CertHost(target, service string, onService bool, issuer string, domains []string) string {
	if target == "" {
		return ""
	}
	if validation.InternalIssuer(issuer) {
		return target
	}
	i := slices.IndexFunc(domains, func(d string) bool { return d != "" && !strings.Contains(d, "*") })
	switch {
	case i < 0:
		return ""
	case onService:
		return target + "." + domains[i]
	}
	return HostFor(target, service, domains[i])
}

// CertHosts is the host a certificate suggests in each of envs (R18-06,
// RC05): distinct in every environment, so environments that share a cluster
// never ask for one host twice (the rule delivery.HostsHeld refuses): an
// issuer trusted only inside the platform names the block in each
// environment (<target>.<env>, its name there), any other the block under the
// service by the host rule per environment (HostFor). None when CertHost
// suggests none, and with one environment or none, CertHost's one host.
func CertHosts(target, service string, onService bool, issuer string, domains, envs []string) []Address {
	one := CertHost(target, service, onService, issuer, domains)
	if one == "" || len(envs) < 2 {
		return nil
	}
	out := make([]Address, 0, len(envs))
	for _, e := range envs {
		h := target + "." + e
		if !validation.InternalIssuer(issuer) {
			i := slices.IndexFunc(domains, func(d string) bool { return d != "" && !strings.Contains(d, "*") })
			base := domains[i]
			if !onService {
				base = service + "." + base
			}
			h = HostFor(target, e, base)
		}
		out = append(out, Address{Env: e, Host: h})
	}
	return out
}

// Issuer is an issuer a certificate may be signed by, in a person's words
// (cold test 3 C4, R15-fields): Internal when it signs certificates trusted
// only inside the platform (validation.InternalIssuer), and Hint, what it is
// for.
type Issuer struct {
	Name     string `json:"name"`
	Internal bool   `json:"internal" doc:"It signs certificates trusted only inside the platform"`
	Hint     string `json:"hint" doc:"What it is for, in a person's words"`
}

// ponytail: the installation's allowed list names issuers without a kind or
// a description, so the name decides; give each allowed issuer both in the
// installation list when a name says nothing.
func publicIssuer(name string) bool {
	n := strings.ToLower(name)
	return strings.Contains(n, "public") || strings.Contains(n, "letsencrypt") || strings.Contains(n, "acme")
}

// IssuersOf is each of names in a person's words.
func IssuersOf(names []string) []Issuer {
	out := []Issuer{}
	for _, n := range names {
		x := Issuer{Name: n, Internal: validation.InternalIssuer(n), Hint: "an issuer your platform team allows: ask it which one fits"}
		switch {
		case x.Internal:
			x.Hint = "trusted only inside the platform: for connections between blocks in the cluster, such as an app to its database"
		case publicIssuer(n):
			x.Hint = "trusted by browsers and outside clients: for a host people open from the internet"
		}
		out = append(out, x)
	}
	return out
}

// DefaultIssuer is the issuer a certificate is given when none is picked:
// the only one allowed, else an internal one for a block the app reaches
// inside the cluster (inCluster) and a public one otherwise; "" when none
// fits.
func DefaultIssuer(names []string, inCluster bool) string {
	if len(names) == 1 {
		return names[0]
	}
	for _, n := range names {
		if inCluster && validation.InternalIssuer(n) || !inCluster && publicIssuer(n) {
			return n
		}
	}
	return ""
}
