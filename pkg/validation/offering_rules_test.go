package validation

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"slices"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/trianalab/pacto/v5/pkg/adapterkit"
	"github.com/trianalab/pacto/v5/pkg/contract"
	"github.com/trianalab/pacto/v5/pkg/finding"
	"github.com/trianalab/pacto/v5/pkg/refusal"
)

// routeSchema is an exposure offering: a host under the installation's
// domains, an issuer and an identity provider from its lists, a
// certificate named by another configuration and TLS required on a public
// route by a coded rule. The rule sits at the root, never in an allOf: a
// junction hides every tier below it (see [schemax.TierAt]).
const routeSchema = `{"type":"object","additionalProperties":false,"properties":{
"host":{"type":"string","maxLength":253,"x-pacto-allowed":"domains"},
"issuer":{"type":"string","x-pacto-allowed":"issuers"},
"identityProvider":{"type":"string","x-pacto-allowed":"identity-providers"},
"clientSecret":{"type":"string","writeOnly":true,"x-pacto-allowed":"issuers"},
"visibility":{"type":"string","enum":["public","internal"],"x-pacto-tier":"tunable"},
"tls":{"type":"object","additionalProperties":false,"x-pacto-tier":"tunable","properties":{"certificate":{"type":"string","x-pacto-dependency":"certificate"}}}},
"if":{"properties":{"visibility":{"const":"public"}},"required":["visibility"]},
"then":{"required":["tls"],"x-pacto-refusal":"PublicRouteWithoutTLS","description":"name a certificate configuration in tls.certificate, or make the route internal"}}`

var acme = &AllowedLists{Domains: []string{"apps.acme.io"}, Issuers: []string{"letsencrypt"}, IdentityProviders: []string{"corp"}}

// rules is checkOfferingRules over routeSchema as "<code> <path>" lines.
func rules(t *testing.T, values map[string]any, refs ConfigRefs, lists *AllowedLists) []string {
	t.Helper()
	var out []string
	for _, f := range checkOfferingRules(decodeSchema(t, routeSchema), values, refs, lists) {
		out = append(out, string(f.Code)+" "+strings.Join(f.Path, "."))
	}
	return out
}

func TestHostAllowedSubdomainAndExact(t *testing.T) {
	for host, want := range map[string]bool{
		"invoices.apps.acme.io": true, "apps.acme.io": true, "APPS.acme.io.": true, "a.b.apps.acme.io": true,
		"evilapps.acme.io": false, "*.apps.acme.io": false, "acme.io": false, "": false, ".": false,
	} {
		if got := hostAllowed(host, []string{"Apps.Acme.io.", ""}); got != want {
			t.Errorf("hostAllowed(%q) = %v, want %v", host, got, want)
		}
	}
}

func TestHostNotAllowedCode(t *testing.T) {
	f := checkOfferingRules(decodeSchema(t, routeSchema), map[string]any{"host": "invoices.example.com"}, nil, acme)
	if len(f) != 1 || f[0].Code != refusal.HostNotAllowed || f[0].Message != "invoices.example.com is outside the installation's allowed domains (apps.acme.io)" ||
		f[0].Next != "use a host under apps.acme.io, or ask the platform team to add it to platform.allowed.domains" {
		t.Fatalf("%+v", f)
	}
	if got := rules(t, map[string]any{"host": "invoices.apps.acme.io", "visibility": "internal"}, nil, acme); got != nil {
		t.Fatalf("an allowed host refused: %v", got)
	}
	// Through block.Check's bridge: a refusal takes the field, so a
	// contract field set per environment reports it once; a note refuses
	// nothing, so the tier refusal still lands beside it.
	schema := decodeSchema(t, routeSchema)
	got := short(BlockFindings(schema, map[string]any{"host": "x.example.com"}, map[string]map[string]any{"prod": {"host": "y.example.com"}}, nil, acme))
	if len(got) != 2 || got[0].code != "HostNotAllowed" || got[0].field != "environments[prod].values.host" || got[1].code != "HostNotAllowed" || got[1].field != "values.host" {
		t.Fatalf("%+v", got)
	}
	got = short(BlockFindings(schema, nil, map[string]map[string]any{"prod": {"host": "y.apps.acme.io"}}, nil, nil))
	if len(got) != 2 || got[0].code != "ALLOWED_LIST_UNCHECKED" || got[1].code != "TierNotTunable" {
		t.Fatalf("%+v", got)
	}
}

func TestIssuerNotAllowedCode(t *testing.T) {
	f := checkOfferingRules(decodeSchema(t, routeSchema), map[string]any{"issuer": "self-signed"}, nil, acme)
	if len(f) != 1 || f[0].Code != refusal.IssuerNotAllowed || !strings.HasPrefix(f[0].Next, "use one of letsencrypt, or ask the platform team to add it to platform.allowed.issuers") {
		t.Fatalf("%+v", f)
	}
	if got := rules(t, map[string]any{"issuer": "letsencrypt"}, nil, acme); got != nil {
		t.Fatal(got)
	}
}

func TestIdentityProviderNotAllowedCode(t *testing.T) {
	f := checkOfferingRules(decodeSchema(t, routeSchema), map[string]any{"identityProvider": "github"}, nil, acme)
	if len(f) != 1 || f[0].Code != refusal.IdentityProviderNotAllowed || !strings.Contains(f[0].Next, "platform.allowed.identityProviders") {
		t.Fatalf("%+v", f)
	}
}

// TestEmptyAllowedListRefuses: a list read empty allows nothing.
func TestEmptyAllowedListRefuses(t *testing.T) {
	f := checkOfferingRules(decodeSchema(t, routeSchema), map[string]any{"host": "apps.acme.io"}, nil, &AllowedLists{})
	if len(f) != 1 || f[0].Code != refusal.HostNotAllowed || !strings.HasSuffix(f[0].Message, "(none)") || f[0].Next != "ask the platform team to add it to platform.allowed.domains" {
		t.Fatalf("%+v", f)
	}
}

// TestAllowedListUnknownNeverPasses: with no list read each closed field
// set is one note, never a refusal and never silence; a value that is no
// string is left to the schema.
func TestAllowedListUnknownNeverPasses(t *testing.T) {
	f := checkOfferingRules(decodeSchema(t, routeSchema), map[string]any{"host": "a.apps.acme.io", "issuer": "letsencrypt", "identityProvider": "corp", "visibility": 3}, nil, nil)
	if len(f) != 3 {
		t.Fatalf("%+v", f)
	}
	for _, x := range f {
		if x.Code != refusal.AllowedListUnchecked || !x.note() || !strings.HasPrefix(x.Message, "unchecked here: the Stage gate checks it against the allowed") || !strings.Contains(x.Next, "the Stage gate checks") { // the note and its Next name one checker (cold test r16 M17)
			t.Errorf("%+v", x)
		}
	}
	if got := rules(t, map[string]any{"host": 7, "issuer": nil}, nil, nil); got != nil {
		t.Fatalf("a non-string or null value judged: %v", got)
	}
}

// TestDependencyKeywordNamesConfiguration: the value names a configuration
// of the consumer whose resolved offering is the slug; another
// configuration is refused with the candidates; an unresolved one, or no
// refs read, is a note.
func TestDependencyKeywordNamesConfiguration(t *testing.T) {
	offering := func(slug string) *contract.Contract {
		return &contract.Contract{Service: contract.Service{Name: slug, Offering: slug}}
	}
	refs := ConfigRefs{"cert": {Offering: offering("certificate")}, "cert2": {Offering: offering("certificate")}, "db": {Offering: offering("postgresql")},
		"svc": {}, "broken": {Err: errors.New("registry down")}}
	tls := func(name any) map[string]any { return map[string]any{"tls": map[string]any{"certificate": name}} }
	if got := rules(t, tls("cert"), refs, acme); got != nil {
		t.Fatal(got)
	}
	f := checkOfferingRules(decodeSchema(t, routeSchema), tls("db"), refs, acme)
	if len(f) != 1 || f[0].Code != refusal.ParameterOutOfRange || f[0].Next != "name one of cert, cert2" || strings.Join(f[0].Path, ".") != "tls.certificate" {
		t.Fatalf("%+v", f)
	}
	if f := checkOfferingRules(decodeSchema(t, routeSchema), tls("svc"), ConfigRefs{"svc": {}}, acme); len(f) != 1 || !strings.HasPrefix(f[0].Next, "add a configuration whose ref is a certificate offering") {
		t.Fatalf("%+v", f)
	}
	for _, r := range []ConfigRefs{refs, nil} {
		if got := rules(t, tls("broken"), r, acme); !slices.Equal(got, []string{"DEPENDENCY_OFFERING_UNCHECKED tls.certificate"}) {
			t.Fatalf("%v", got)
		}
	}
	if got := rules(t, tls(5), refs, acme); got != nil {
		t.Fatal(got)
	}
	// An offering named otherwise provides the interface it implements.
	tlsOffering := ConfigRefs{"tls": {Offering: offering("tls"), Interface: &adapterkit.Bundle{Contract: offering("certificate")}}}
	if got := rules(t, tls("tls"), tlsOffering, acme); got != nil {
		t.Fatal(got)
	}
}

// TestRefusalKeywordMapsThen: a public route without tls fails the coded
// rule with its code, its description the next step, inline and per
// environment; an internal route passes.
func TestRefusalKeywordMapsThen(t *testing.T) {
	schema := decodeSchema(t, routeSchema)
	got := BlockFindings(schema, map[string]any{"visibility": "public"}, nil, nil, acme)
	if len(got) != 1 || got[0].Code != "PublicRouteWithoutTLS" || got[0].Field != "values.tls" ||
		got[0].Message != "The field values.tls is required by a rule of this offering: name a certificate configuration in tls.certificate, or make the route internal." {
		t.Fatalf("%+v", got)
	}
	got = BlockFindings(schema, map[string]any{"visibility": "public"}, map[string]map[string]any{"prod": {"tls": map[string]any{"certificate": "cert"}}}, nil, acme)
	if len(got) != 1 || got[0].Code != "DEPENDENCY_OFFERING_UNCHECKED" {
		t.Fatalf("judged on the merged values, where prod names a certificate: %+v", got)
	}
	if got := BlockFindings(schema, map[string]any{"visibility": "internal"}, nil, nil, acme); got != nil {
		t.Fatalf("%+v", got)
	}
	// A rule whose failing keyword is no required one names the value.
	rule := decodeSchema(t, `{"type":"object","additionalProperties":false,"properties":{"visibility":{"type":"string"},"port":{"type":"integer"}},
"allOf":[{"if":{"required":["visibility"]},"then":{"properties":{"port":{"const":443}},"x-pacto-refusal":"PublicRouteWithoutTLS"}}]}`)
	got = BlockFindings(rule, map[string]any{"visibility": "public", "port": 80}, nil, nil, nil)
	if len(got) != 1 || got[0].Code != "PublicRouteWithoutTLS" || got[0].Field != "values.port" ||
		got[0].Message != "The field values.port fails a rule of this offering: name a certificate configuration in tls.certificate, or make the route internal." {
		t.Fatalf("a rule with no description takes the catalog's next step: %+v", got)
	}
}

// TestRefusalKeywordUnknownCodeIgnoredAtCheck: validation never invents a
// code: a rule naming no parameters code keeps the generic one (OpenPaths
// refuses such a schema where it is accepted).
func TestRefusalKeywordUnknownCodeIgnoredAtCheck(t *testing.T) {
	doc := decodeSchema(t, strings.Replace(routeSchema, `"x-pacto-refusal":"PublicRouteWithoutTLS"`, `"x-pacto-refusal":"MadeUpCode"`, 1))
	if c, _, ok := refusalCode(doc, "mem:///config-schema.json#/then"); ok {
		t.Fatalf("invented %s", c)
	}
	if c, next, ok := refusalCode(decodeSchema(t, routeSchema), "mem:///config-schema.json#/then"); !ok || c != refusal.PublicRouteWithoutTLS || !strings.HasPrefix(next, "name a certificate") {
		t.Fatalf("%s %q", c, next)
	}
	for _, u := range []string{"mem:///config-schema.json", "mem:///config-schema.json#/properties/visibility/enum/9", "mem:///config-schema.json#/properties/visibility/enum/x", "mem:///config-schema.json#/properties/a~1b~0c"} {
		if _, _, ok := refusalCode(decodeSchema(t, routeSchema), u); ok {
			t.Errorf("%s read a rule", u)
		}
	}
}

// TestWriteOnlyAllowedValueNotEchoed: a refused secret value is never in
// the message.
func TestWriteOnlyAllowedValueNotEchoed(t *testing.T) {
	f := checkOfferingRules(decodeSchema(t, routeSchema), map[string]any{"clientSecret": "s3cr3t-value"}, nil, acme)
	if len(f) != 1 || strings.Contains(f[0].Message+f[0].Next, "s3cr3t") || !strings.HasPrefix(f[0].Message, "the value is outside") {
		t.Fatalf("%+v", f)
	}
}

// TestEnvironmentValuesApplyOfferingRules: the environment and inline
// stages apply the rules: a coded rule refuses, an unread list is a
// warning that never fails the stage.
func TestEnvironmentValuesApplyOfferingRules(t *testing.T) {
	bundle := offeringBundle("http-route", "http-route", routeSchema, nil)
	c, fsys := offeringConsumer(map[string]any{"host": "a.apps.acme.io"}, "{}\n", "database:\n  visibility: public\n")
	env, inline := runOffering(t, c, fsys, bundle)
	if len(env.Errors) != 1 || env.Errors[0].Code != "PublicRouteWithoutTLS" ||
		!strings.HasSuffix(env.Errors[0].Message, "fails a rule of offering http-route 16.1.0. Next: name a certificate configuration in tls.certificate, or make the route internal") {
		t.Fatalf("environments %+v", env.Errors)
	}
	if inline.Status != StagePass || len(inline.Warnings) != 1 || inline.Warnings[0].Code != "ALLOWED_LIST_UNCHECKED" ||
		!strings.HasPrefix(inline.Warnings[0].Message, "configuration database: host: unchecked here") {
		t.Fatalf("inline %+v", inline)
	}
	c, fsys = offeringConsumer(nil, "{}\n", "database:\n  host: b.apps.acme.io\n")
	env, _ = runOffering(t, c, fsys, bundle)
	if len(env.Warnings) != 1 || env.Warnings[0].Code != "ALLOWED_LIST_UNCHECKED" || slices.ContainsFunc(env.Errors, func(e contract.ValidationError) bool { return e.Code == "ALLOWED_LIST_UNCHECKED" }) {
		t.Fatalf("environments %+v", env)
	}
}

func TestAllowedListsNamed(t *testing.T) {
	l := &AllowedLists{Domains: []string{"d"}, Issuers: []string{"i"}, IdentityProviders: []string{"p"}}
	for name, want := range map[string]string{"domains": "d", "issuers": "i", "identity-providers": "p"} {
		if got := l.Named(name); len(got) != 1 || got[0] != want {
			t.Errorf("Named(%s) = %v", name, got)
		}
	}
	if got := l.Named("zones"); got != nil {
		t.Errorf("an unknown list = %v", got)
	}
}

// TestBelowKeywordReadsDefaults: x-pacto-below refuses a value not below its
// sibling with ParameterNotBelow, each side read with its default when
// unset, at the field the values set; a nested object's pair is judged too,
// and a pair neither side of which is set refuses nothing.
func TestBelowKeywordReadsDefaults(t *testing.T) {
	doc := map[string]any{"type": "object", "additionalProperties": false, "properties": map[string]any{
		"duration": map[string]any{"type": "integer", "default": 90.0},
		"renew":    map[string]any{"type": "integer", "default": 30.0, "x-pacto-below": "duration"},
		"nested": map[string]any{"type": "object", "additionalProperties": false, "properties": map[string]any{
			"max": map[string]any{"type": "integer"},
			"min": map[string]any{"type": "integer", "x-pacto-below": "max"},
		}},
	}}
	for name, tc := range map[string]struct {
		values map[string]any
		want   []string
	}{
		"nothing set":         {map[string]any{}, nil},
		"below":               {map[string]any{"duration": 7, "renew": 2}, nil},
		"under the default":   {map[string]any{"duration": 20}, []string{"values.duration"}},
		"equal":               {map[string]any{"renew": 90}, []string{"values.renew"}},
		"nested not below":    {map[string]any{"nested": map[string]any{"min": 5, "max": 5}}, []string{"values.nested.min"}},
		"nested missing side": {map[string]any{"nested": map[string]any{"min": 5}}, nil},
	} {
		var got []string
		for _, f := range BlockFindings(doc, tc.values, nil, nil, nil) {
			if f.Code != finding.Code(refusal.ParameterNotBelow) {
				t.Errorf("%s: %s %s", name, f.Code, f.Message)
				continue
			}
			got = append(got, f.Field)
		}
		if !slices.Equal(got, tc.want) {
			t.Errorf("%s: %v, want %v", name, got, tc.want)
		}
	}
}

// TestBelowKeepsTheFieldsFirstRefusal: a field that already holds a
// refusal of its own schema is not refused again for not being below.
func TestBelowKeepsTheFieldsFirstRefusal(t *testing.T) {
	doc := map[string]any{"type": "object", "additionalProperties": false, "properties": map[string]any{
		"max": map[string]any{"type": "integer"},
		"min": map[string]any{"type": "integer", "maximum": 5.0, "x-pacto-below": "max"},
	}}
	got := BlockFindings(doc, map[string]any{"min": 10, "max": 8}, nil, nil, nil)
	if len(got) != 1 || got[0].Field != "values.min" || got[0].Code == finding.Code(refusal.ParameterNotBelow) {
		t.Fatalf("%+v", got)
	}
}

// TestInterfaceKeywordRefusesARouteToNoInterface: a route field closed
// with x-pacto-interface must name one of the consumer's interfaces with a
// port: another name, or an interface with no port, is
// RoutePortNotAnInterface naming the ones that fit; an unset field and an
// inferred offering refuse nothing.
func TestInterfaceKeywordRefusesARouteToNoInterface(t *testing.T) {
	schema := `{"type":"object","additionalProperties":false,"properties":{
"interface":{"type":"string","maxLength":63,"x-pacto-interface":"port"},"port":{"type":"integer","minimum":1,"maximum":65535}}}`
	bundle := offeringBundle("http-route", "http-route", schema, nil)
	run := func(values map[string]any, ifaces ...contract.Interface) []contract.ValidationError {
		c, fsys := offeringConsumer(values, "{}\n", "{}\n")
		c.Interfaces = ifaces
		_, inline := runOffering(t, c, fsys, bundle)
		return inline.Errors
	}
	api := contract.Interface{Name: "api", Type: "openapi", Port: 8080}
	if errs := run(map[string]any{"interface": "api"}, api); len(errs) != 0 {
		t.Fatalf("an interface with a port: %+v", errs)
	}
	errs := run(map[string]any{"interface": "rpc"}, api, contract.Interface{Name: "rpc", Type: "grpc"})
	if len(errs) != 1 || errs[0].Code != string(refusal.RoutePortNotAnInterface) || errs[0].Field != "interface" ||
		errs[0].Message != "configuration database: interface: rpc is none of the service's interfaces with a port a http-route sends to. Next: name one of api" {
		t.Fatalf("an interface with no port: %+v", errs)
	}
	// An HTTP route never sends to a grpc interface, nor a gRPC route to an
	// openapi one.
	rpc := contract.Interface{Name: "rpc", Type: "grpc", Port: 9090}
	if errs := run(map[string]any{"interface": "rpc"}, api, rpc); len(errs) != 1 || !strings.HasSuffix(errs[0].Message, "Next: name one of api") {
		t.Fatalf("an http route to a grpc interface: %+v", errs)
	}
	grpc := offeringBundle("grpc-route", "grpc-route", schema, nil)
	c, fsys := offeringConsumer(map[string]any{"interface": "api"}, "{}\n", "{}\n")
	c.Interfaces = []contract.Interface{api, rpc}
	if _, inline := runOffering(t, c, fsys, grpc); len(inline.Errors) != 1 || !strings.HasSuffix(inline.Errors[0].Message, "Next: name one of rpc") {
		t.Fatalf("a grpc route to an openapi interface: %+v", inline.Errors)
	}
	errs = run(map[string]any{"interface": "api"})
	if len(errs) != 1 || !strings.HasSuffix(errs[0].Message, "Next: declare an interface with a port in interfaces[] and name it here") {
		t.Fatalf("no interface: %+v", errs)
	}
	if errs := run(nil); len(errs) != 0 {
		t.Fatalf("unset: %+v", errs)
	}
	var res ValidationResult
	checkInterfaceRefs(&res, "at", &contract.Contract{}, contract.Configuration{Values: map[string]any{"interface": "x"}}, ResolvedConfigRef{})
	if len(res.Errors) != 0 {
		t.Fatalf("no offering: %+v", res.Errors)
	}
}

// TestAllowedRefusalsJudgeEachConfiguration (cold test r2 C4): planning a
// service whose configuration sets a host outside the installation's
// allowed domains is refused with HostNotAllowed at the value and the
// allowed domains in the next step; an allowed host and unread lists
// refuse nothing.
func TestAllowedRefusalsJudgeEachConfiguration(t *testing.T) {
	route := &contract.Bundle{Contract: &contract.Contract{PactoVersion: "2.4", Service: contract.Service{Name: "http-route", Version: "1.0.0", Offering: "http-route"},
		Configurations: []contract.Configuration{{Name: "provisioning", Schema: "p.json"}}}, FS: fstest.MapFS{"p.json": {Data: []byte(routeSchema)}}}
	refsOf := func(c *contract.Contract) ConfigRefs {
		refs, _ := ResolveConfigRefs(context.Background(), c, fstest.MapFS{}, ConfigRefOptions{Resolver: pgResolver(map[string]*contract.Bundle{"oci://r/route:1.0.0": route})})
		return refs
	}
	c := refConsumer("2.4", "oci://r/route:1.0.0", map[string]any{"host": "web.example.com", "visibility": "internal"})
	rs := AllowedRefusals(c, refsOf(c), acme)
	if len(rs) != 1 || rs[0].Code != refusal.HostNotAllowed || rs[0].Path != "configurations.db.values.host" || !strings.Contains(rs[0].Message, "use a host under apps.acme.io") {
		t.Fatalf("%+v", rs)
	}
	if AllowedHostsSentence([]string{"a.io", "b.io"}) != "The installation allows hosts under a.io, b.io." {
		t.Error("the allowed hosts sentence")
	}
	if rs := AllowedRefusals(c, refsOf(c), nil); rs != nil {
		t.Errorf("unread lists: %+v", rs)
	}
	ok := refConsumer("2.4", "oci://r/route:1.0.0", map[string]any{"host": "web.apps.acme.io", "visibility": "internal"})
	ok.Configurations = append(ok.Configurations, contract.Configuration{Name: "plain", Schema: "plain.json"}) // no offering: nothing to judge
	if rs := AllowedRefusals(ok, refsOf(ok), acme); rs != nil {
		t.Errorf("an allowed host: %+v", rs)
	}
	// With no list read, each changed value a list closes is noted unread
	// (cold test r13 M16); an unchanged one and a plain configuration are not.
	if ns := AllowedUnread(ok, refsOf(ok), map[string]bool{"db": true, "plain": true}); len(ns) != 1 || ns[0].Code != refusal.AllowedListUnchecked ||
		strings.Join(ns[0].Path, ".") != "configurations.db.values.host" {
		t.Fatalf("%+v", ns)
	}
	if ns := AllowedUnread(ok, refsOf(ok), map[string]bool{}); ns != nil {
		t.Errorf("an unchanged value: %+v", ns)
	}
}

// TestHostRuleFixture (cold test r15 B1): the one host rule decides every
// case of the fixture the dashboard's hostError reads too, so the form and
// the plan never disagree on a host.
func TestHostRuleFixture(t *testing.T) {
	b, err := os.ReadFile("testdata/host-rule.json")
	if err != nil {
		t.Fatal(err)
	}
	var fx struct {
		Domains []string
		Cases   []struct {
			Host, Issuer string
			OK           bool
		}
	}
	if err := json.Unmarshal(b, &fx); err != nil {
		t.Fatal(err)
	}
	for _, c := range fx.Cases {
		if got := HostAllowedFor(c.Host, c.Issuer, fx.Domains); got != c.OK {
			t.Errorf("HostAllowedFor(%q, %q) = %v, want %v", c.Host, c.Issuer, got, c.OK)
		}
	}
}

// TestHostRuleReadsTheSiblingIssuer: a certificate signed by an internal
// issuer may name the Service the app reaches; a public one may not, and
// its refusal says only the domains.
func TestHostRuleReadsTheSiblingIssuer(t *testing.T) {
	lists := &AllowedLists{Domains: []string{"apps.acme.io"}, Issuers: []string{"internal-ca", "public-ca"}}
	doc := decodeSchema(t, `{"type":"object","properties":{"host":{"type":"string","x-pacto-allowed":"domains"},"issuer":{"type":"string","x-pacto-allowed":"issuers"}}}`)
	if f := checkOfferingRules(doc, map[string]any{"host": "postgresql", "issuer": "internal-ca"}, nil, lists); f != nil {
		t.Fatalf("internal-ca refused an in-cluster host: %+v", f)
	}
	f := checkOfferingRules(doc, map[string]any{"host": "postgresql", "issuer": "public-ca"}, nil, lists)
	if len(f) != 1 || f[0].Code != refusal.HostNotAllowed || strings.Contains(f[0].Next, "inside the cluster") {
		t.Fatalf("public-ca: %+v", f)
	}
	f = checkOfferingRules(doc, map[string]any{"host": "x.example.com", "issuer": "internal-ca"}, nil, lists)
	if len(f) != 1 || !strings.HasPrefix(f[0].Next, "use a name inside the cluster") {
		t.Fatalf("internal-ca outside: %+v", f)
	}
}

// TestHostRuleReadsTheIssuerSetOnce: an environment's host reads the issuer
// its values leave to the values set once.
func TestHostRuleReadsTheIssuerSetOnce(t *testing.T) {
	lists := &AllowedLists{Domains: []string{"apps.acme.io"}, Issuers: []string{"internal-ca"}}
	doc := decodeSchema(t, `{"type":"object","additionalProperties":false,"properties":{"host":{"type":"string","x-pacto-allowed":"domains","x-pacto-tier":"tunable"},"issuer":{"type":"string","x-pacto-allowed":"issuers"}}}`)
	if got := BlockFindings(doc, map[string]any{"host": "a.apps.acme.io", "issuer": "internal-ca"}, map[string]map[string]any{"prod": {"host": "postgresql"}}, nil, lists); len(got) != 0 {
		t.Fatalf("%+v", got)
	}
}
