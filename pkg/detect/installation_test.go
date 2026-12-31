package detect

import (
	"encoding/json"
	"fmt"
	"reflect"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/trianalab/pacto/v5/pkg/block"
	"github.com/trianalab/pacto/v5/pkg/envoffering"
	"github.com/trianalab/pacto/v5/pkg/fleet"
)

// installation is a configured registry with a stats repository outside it.
func installation(last *PushResult) *Installation {
	return &Installation{Registry: "ghcr.io/acme", Targets: "ghcr.io/acme/pacto-targets", Index: "ghcr.io/acme/pacto-index",
		Inferred: "ghcr.io/acme/pacto-inferred", SnapshotKey: "AAEC", SnapshotKeyID: "sha256:abc",
		Pushes:   []string{"ghcr.io/acme/pacto-targets", "ghcr.io/acme/pacto-index", "ghcr.io/acme/pacto-inferred", "quay.io/stats/pacto"},
		LastPush: last}
}

var pushed = &PushResult{At: asOf, Ref: "ghcr.io/acme/pacto-targets:cluster-uid"}

func TestInstallationRowIsDeclared(t *testing.T) {
	rows := ProviderRows(Result{AsOf: asOf, Cluster: "uid", Installation: installation(pushed), Entries: []Entry{{Kind: "registry", Completeness: Complete}}}, "detection", asOf)
	if len(rows) != 2 {
		t.Fatalf("rows = %+v", rows)
	}
	inst := row(t, rows, "installation")
	if inst.Provenance != fleet.ProvenanceDeclared || inst.Name != "Installation" || inst.AsOf == nil || inst.Status != fleet.SourceAvailable ||
		inst.Scope != "" || inst.Objects != nil || inst.Hint != "" || inst.ClusterID != "uid" ||
		inst.Evidence != "registry ghcr.io/acme; tags only under the listed prefixes, referrers by digest elsewhere" {
		t.Errorf("installation row = %+v", inst)
	}
	if r := row(t, rows, "registry"); r.Provenance != fleet.ProvenanceInferred {
		t.Errorf("an entry row is not inferred: %+v", r)
	}
	if !strings.Contains(strings.Join(inst.Details, "\n"), "snapshot key sha256:abc") {
		t.Errorf("details = %q", inst.Details)
	}
}

func TestNoInstallationNoRow(t *testing.T) {
	if rows := ProviderRows(Result{AsOf: asOf}, "detection", asOf); len(rows) != 0 {
		t.Errorf("rows = %+v", rows)
	}
}

func TestInstallationRowShowsPushError(t *testing.T) {
	inst := row(t, ProviderRows(Result{AsOf: asOf, Installation: installation(&PushResult{At: asOf, Error: "UNAUTHORIZED"})}, "detection", asOf), "installation")
	if inst.Status != fleet.SourcePartial || !strings.Contains(inst.Evidence, "; last push failed: UNAUTHORIZED") ||
		len(inst.Limitations) != 1 || inst.Limitations[0].Message != "last push failed: UNAUTHORIZED" {
		t.Errorf("installation row = %+v", inst)
	}
}

func TestInstallationRowPartialBeforeFirstPush(t *testing.T) {
	inst := row(t, ProviderRows(Result{AsOf: asOf, Installation: installation(nil)}, "detection", asOf), "installation")
	if inst.Status != fleet.SourcePartial || !strings.HasSuffix(inst.Evidence, "; push not confirmed yet") {
		t.Errorf("installation row = %+v", inst)
	}
	if stale := row(t, ProviderRows(Result{AsOf: asOf, Installation: installation(pushed)}, "detection", asOf.Add(time.Hour)), "installation"); stale.Status != fleet.SourceStale {
		t.Errorf("an old installation row reads %s", stale.Status)
	}
}

func TestInstallationRowListsEveryPushPrefix(t *testing.T) {
	inst := row(t, ProviderRows(Result{AsOf: asOf, Installation: installation(pushed)}, "detection", asOf), "installation")
	details := strings.Join(inst.Details, "\n")
	for _, want := range []string{"push prefixes ghcr.io/acme/pacto-targets, ghcr.io/acme/pacto-index, ghcr.io/acme/pacto-inferred, quay.io/stats/pacto", "target snapshot ghcr.io/acme/pacto-targets",
		"organization index ghcr.io/acme/pacto-index", "inferred contracts ghcr.io/acme/pacto-inferred", "last push ghcr.io/acme/pacto-targets:cluster-uid at 2026-11-16T09:00:00Z"} {
		if !strings.Contains(details, want) {
			t.Errorf("details lack %q:\n%s", want, details)
		}
	}
	if !strings.Contains(inst.Evidence, "tags only under the listed prefixes, referrers by digest elsewhere") {
		t.Errorf("evidence = %q", inst.Evidence)
	}
}

func TestInstallationRoundTripsAndIsBounded(t *testing.T) {
	in := Result{AsOf: asOf, Installation: installation(pushed)}
	data, err := Encode(in)
	if err != nil {
		t.Fatal(err)
	}
	res, err := Decode(data)
	if err != nil || res.Installation == nil || res.Installation.Registry != "ghcr.io/acme" || len(res.Installation.Pushes) != 4 ||
		res.Installation.LastPush == nil || !res.Installation.LastPush.At.Equal(asOf) {
		t.Fatalf("round trip = %+v, %v", res.Installation, err)
	}
	over := installation(nil)
	over.Pushes = make([]string, MaxPushes+1)
	if _, err := Encode(Result{Installation: over}); err == nil {
		t.Error("Encode wrote more push prefixes than a reader keeps")
	}
	if _, err := Decode(mustJSON(t, Result{SchemaVersion: SchemaVersion, Installation: over})); err == nil {
		t.Error("Decode kept more push prefixes than the bound")
	}
}

func TestInstallationIsCleaned(t *testing.T) {
	long, dirty := strings.Repeat("é", MaxRunes+10), "a\u202eb"
	big := installation(&PushResult{Ref: long, Error: dirty})
	big.Registry, big.SnapshotKeyID, big.Namespace = long, dirty, dirty
	res, err := Decode(mustJSON(t, Result{SchemaVersion: SchemaVersion, Installation: big}))
	if err != nil || len([]rune(res.Installation.Registry)) != MaxRunes || res.Installation.SnapshotKeyID != "ab" ||
		res.Installation.Namespace != "ab" ||
		len([]rune(res.Installation.LastPush.Ref)) != MaxRunes || res.Installation.LastPush.Error != "ab" {
		t.Errorf("installation not cleaned: %+v, %v", res.Installation, err)
	}
	// Encode leaves the caller's block untouched.
	if _, err := Encode(Result{Installation: big}); err != nil || big.Registry != long || big.LastPush.Error != dirty {
		t.Errorf("Encode changed its input: %+v, %v", big, err)
	}
}

func TestDecodeRefusesNonBase64SnapshotKey(t *testing.T) {
	bad := installation(nil)
	bad.SnapshotKey = "not base64!"
	if _, err := Decode(mustJSON(t, Result{SchemaVersion: SchemaVersion, Installation: bad})); err == nil || !strings.Contains(err.Error(), "base64") {
		t.Errorf("err = %v", err)
	}
	if _, err := Encode(Result{Installation: bad}); err == nil {
		t.Error("Encode wrote a key that is not base64")
	}
}

// The worst-case row, every push prefix and a last push, keeps the MaxDetails
// the API documents for every Provider row.
func TestInstallationRowKeepsMaxDetails(t *testing.T) {
	inst := installation(pushed)
	inst.Pushes = make([]string, MaxPushes)
	for i := range inst.Pushes {
		inst.Pushes[i] = "ghcr.io/acme/p" + strings.Repeat("x", i)
	}
	r := row(t, ProviderRows(Result{AsOf: asOf, Installation: inst}, "detection", asOf), "installation")
	if len(r.Details) > MaxDetails || !strings.Contains(strings.Join(r.Details, "\n"), "ghcr.io/acme/pxxxxxxx") {
		t.Errorf("details = %d %q", len(r.Details), r.Details)
	}
}

// An old success, or a push with no ref or time, is no confirmation.
func TestInstallationRowUnconfirmedPush(t *testing.T) {
	for name, p := range map[string]*PushResult{
		"old":    {At: asOf.Add(-StaleAfter - time.Minute), Ref: "ghcr.io/acme/pacto-targets:cluster-uid"},
		"zero":   {},
		"no ref": {At: asOf},
	} {
		r := row(t, ProviderRows(Result{AsOf: asOf, Installation: installation(p)}, "detection", asOf), "installation")
		if r.Status != fleet.SourcePartial || len(r.Limitations) != 1 || strings.Contains(strings.Join(r.Details, "\n"), "last push") {
			t.Errorf("%s: installation row = %+v", name, r)
		}
	}
}

const profileUsedFor = "installation profile and registry; set by a person with the profile and registry values"

func TestInstallationRowNamesProfile(t *testing.T) {
	inst := installation(pushed)
	inst.Profile = []string{"hardened", "platform"}
	r := row(t, ProviderRows(Result{AsOf: asOf, Installation: inst}, "detection", asOf), "installation")
	if r.Evidence != "profile hardened, platform; registry ghcr.io/acme; tags only under the listed prefixes, referrers by digest elsewhere" ||
		r.Status != fleet.SourceAvailable || len(r.Details) == 0 ||
		r.UsedFor[0] != "installation profile, target snapshot, organization index and inferred contracts; set by a person with the profile and registry values" {
		t.Errorf("installation row = %+v", r)
	}
}

func TestInstallationRowWithoutRegistryIsComplete(t *testing.T) {
	r := row(t, ProviderRows(Result{AsOf: asOf, Cluster: "uid", Installation: &Installation{Profile: []string{"default"}}}, "detection", asOf), "installation")
	if r.Evidence != "profile default; no registry value: the operator pushes nothing" || r.Status != fleet.SourceAvailable ||
		r.Details != nil || r.Limitations != nil || r.Provenance != fleet.ProvenanceDeclared || r.ClusterID != "uid" || r.UsedFor[0] != profileUsedFor {
		t.Errorf("installation row = %+v", r)
	}
}

// Under profile observe the row says the operator reads only, and names its
// namespace when the operator advertises it.
func TestInstallationRowNamesObserve(t *testing.T) {
	for ns, want := range map[string]string{
		"pacto": "profile hardened, observe: read-only, writes nothing outside pacto; no registry value: the operator pushes nothing",
		"":      "profile hardened, observe: read-only, writes nothing outside its namespace; no registry value: the operator pushes nothing",
	} {
		inst := &Installation{Profile: []string{"hardened", "observe"}, Namespace: ns}
		if r := row(t, ProviderRows(Result{AsOf: asOf, Installation: inst}, "detection", asOf), "installation"); r.Evidence != want {
			t.Errorf("evidence = %q, want %q", r.Evidence, want)
		}
	}
}

// A block from an operator that does not advertise its profile reads exactly
// as it did before profiles.
func TestInstallationRowWithoutProfile(t *testing.T) {
	r := row(t, ProviderRows(Result{AsOf: asOf, Installation: installation(pushed)}, "detection", asOf), "installation")
	if r.Evidence != "registry ghcr.io/acme; tags only under the listed prefixes, referrers by digest elsewhere" ||
		r.UsedFor[0] != "target snapshot, organization index and inferred contracts; set by a person with the registry value" {
		t.Errorf("installation row = %+v", r)
	}
}

func TestDecodeKeepsResultWithoutProfile(t *testing.T) {
	res, err := Decode([]byte(`{"schemaVersion":"` + SchemaVersion + `","installation":{"registry":"ghcr.io/acme"}}`))
	if err != nil || res.Installation == nil || res.Installation.Profile != nil || res.Installation.Registry != "ghcr.io/acme" {
		t.Errorf("decoded = %+v, %v", res.Installation, err)
	}
}

func TestDecodeCapsProfile(t *testing.T) {
	data := []byte(`{"schemaVersion":"` + SchemaVersion + `","installation":{"registry":"","profile":["a\u202eb","b","c","d","e"]}}`)
	res, err := Decode(data)
	if err != nil {
		t.Fatal(err)
	}
	if got := res.Installation.Profile; len(got) != MaxProfiles || got[0] != "ab" {
		t.Errorf("profile = %q", got)
	}
}

func TestEncodeRefusesLongProfile(t *testing.T) {
	if _, err := Encode(Result{Installation: &Installation{Profile: []string{"a", "b", "c", "d"}}}); err == nil || !strings.Contains(err.Error(), "profiles") {
		t.Errorf("err = %v", err)
	}
}

func TestEncodeLeavesProfileUntouched(t *testing.T) {
	profile := []string{"a\u202eb"}
	data, err := Encode(Result{Installation: &Installation{Profile: profile}})
	if err != nil || profile[0] != "a\u202eb" || !strings.Contains(string(data), `"profile":["ab"]`) {
		t.Errorf("Encode = %s, %v; caller's profile = %q", data, err, profile)
	}
}

func TestResultDeclared(t *testing.T) {
	if d := (Result{}).Declared("x"); d != nil {
		t.Errorf("declared without a block = %+v", d)
	}
	at := time.Date(2026, 11, 20, 9, 0, 0, 0, time.UTC)
	res := Result{AsOf: at, Cluster: "uid-1", Installation: &Installation{Profile: []string{"hardened", "platform"}, Registry: "ghcr.io/acme", SnapshotKeyID: "key-1"}}
	d := res.Declared("k8s:pacto/pacto-detected")
	if !slices.Equal(d.Profile, []string{"hardened", "platform"}) || d.Registry != "ghcr.io/acme" || d.ClusterID != "uid-1" || !d.AsOf.Equal(at) || d.Identity != "key-1" ||
		d.Source != "the operator's installation block in k8s:pacto/pacto-detected" {
		t.Errorf("declared = %+v", d)
	}
	d.Profile[0] = "changed"
	if res.Installation.Profile[0] != "hardened" {
		t.Error("Declared shares the block's profile")
	}
	if d := (Result{Installation: &Installation{}}).Declared("x"); d.Profile != nil || d.ScanMaxAge != 0 {
		t.Errorf("a block with no profile or scan age declared %v %v", d.Profile, d.ScanMaxAge)
	}
	// The chart's sources.allowedHosts reach the reader with the trust list
	// (p12-independent F22): without them every source URL is held.
	hosts := []string{"opencost.opencost.svc", "*.acme.io"}
	if d := (Result{Installation: &Installation{Blocks: &block.Trust{Sources: block.SourceSettings{AllowedHosts: hosts}}}}).Declared("x"); d.Trust == nil ||
		!slices.Equal(d.Trust.Sources.AllowedHosts, hosts) {
		t.Errorf("sources.allowedHosts declared %+v", d.Trust)
	}
}

// TestDeclaredReadsCNIAndScanAge: a served Cilium network policy API is a
// CNI that enforces FQDN egress, one the cluster does not serve is none; a
// scan age in Go duration syntax is declared, any other is none.
func TestDeclaredReadsCNIAndScanAge(t *testing.T) {
	// A served Cilium network policy API is a CNI that enforces FQDN
	// egress; one the cluster does not serve is none.
	for served, want := range map[bool]bool{true: true, false: false} {
		if d := (Result{Installation: &Installation{}, Entries: []Entry{CiliumFQDN(served, nil)}}).Declared("x"); d.FQDNEgress != want {
			t.Errorf("served %v: FQDN egress %v", served, d.FQDNEgress)
		}
	}
	for adv, want := range map[string]time.Duration{"72h": 72 * time.Hour, "7d": 0, "-1h": 0} {
		if d := (Result{Installation: &Installation{ScanMaxAge: adv}}).Declared("x"); d.ScanMaxAge != want {
			t.Errorf("scan age %q declared %v, want %v", adv, d.ScanMaxAge, want)
		}
	}
}

// TestInstallationChartVersionRoundTrips: the chart version an installation
// hands out survives Encode and Decode, cleaned; anything longer than 64 bytes
// or outside the semver characters is dropped.
func TestInstallationChartVersionRoundTrips(t *testing.T) {
	for in, want := range map[string]string{
		"6.4.0": "6.4.0", "6.4.0-rc.1+build.7": "6.4.0-rc.1+build.7", "6.4.0\u202e": "6.4.0",
		"6.4.0; rm -rf /": "", "6.4.0 ": "", strings.Repeat("1", 65): "", strings.Repeat("1", 64): strings.Repeat("1", 64),
	} {
		inst := installation(pushed)
		inst.ChartVersion = in
		data, err := Encode(Result{AsOf: asOf, Installation: inst})
		if err != nil {
			t.Fatal(err)
		}
		res, err := Decode(data)
		if err != nil {
			t.Fatal(err)
		}
		if got := res.Installation.ChartVersion; got != want {
			t.Errorf("chart version %q = %q, want %q", in, got, want)
		}
	}
}

// offeringsAd is an installation's advertised inferred offerings.
func offeringsAd() *OfferingsAd {
	at := asOf
	return &OfferingsAd{Producer: "crossplane-6f1c", Repository: "ghcr.io/acme/pacto-inferred/crossplane-6f1c/services",
		Observed: []string{"xbucket", "xdatabase"}, AsOf: &at, Partial: "stopped at the item bound (200)"}
}

func TestInstallationOfferingsRoundTrip(t *testing.T) {
	inst := installation(pushed)
	inst.Offerings = offeringsAd()
	inst.Offerings.Partial = "a\u202eb"
	data, err := Encode(Result{AsOf: asOf, Installation: inst})
	if err != nil {
		t.Fatal(err)
	}
	if inst.Offerings.Partial != "a\u202eb" {
		t.Error("Encode changed its input")
	}
	res, err := Decode(data)
	o := res.Installation.Offerings
	if err != nil || o == nil || o.Producer != "crossplane-6f1c" || o.Repository != "ghcr.io/acme/pacto-inferred/crossplane-6f1c/services" ||
		!slices.Equal(o.Observed, []string{"xbucket", "xdatabase"}) || o.AsOf == nil || !o.AsOf.Equal(asOf) || o.Partial != "ab" {
		t.Fatalf("round trip = %+v, %v", o, err)
	}
	// Encode refuses more slugs than a reader keeps; Decode caps them.
	over := installation(nil)
	over.Offerings = &OfferingsAd{Observed: make([]string, MaxObservedOfferings+1)}
	if _, err := Encode(Result{Installation: over}); err == nil {
		t.Error("Encode wrote more offerings than a reader keeps")
	}
	res, err = Decode(mustJSON(t, Result{SchemaVersion: SchemaVersion, Installation: over}))
	if err != nil || len(res.Installation.Offerings.Observed) != MaxObservedOfferings {
		t.Errorf("Decode kept %d offerings, %v", len(res.Installation.Offerings.Observed), err)
	}
	// Without an advertisement nothing is written.
	if data, _ := Encode(Result{Installation: installation(nil)}); strings.Contains(string(data), "offerings") {
		t.Error("an installation with no offerings wrote the key")
	}
}

// olderInstallation is the Installation an older reader knows, without
// Offerings.
type olderInstallation struct {
	Registry string `json:"registry"`
	Inferred string `json:"inferred,omitempty"`
}

func TestOlderDetectionReaderIgnoresOfferings(t *testing.T) {
	inst := installation(nil)
	inst.Offerings = offeringsAd()
	var older struct {
		Installation *olderInstallation `json:"installation"`
	}
	if err := json.Unmarshal(mustJSON(t, Result{SchemaVersion: SchemaVersion, Installation: inst}), &older); err != nil ||
		older.Installation == nil || older.Installation.Registry != "ghcr.io/acme" || older.Installation.Inferred != "ghcr.io/acme/pacto-inferred" {
		t.Fatalf("older reader = %+v, %v", older.Installation, err)
	}
}

func TestInstallationOfferingsRepositoryMustBeOwn(t *testing.T) {
	own := func() Result {
		return Result{Cluster: "c1", Installation: &Installation{Registry: "ghcr.io/acme",
			Offerings: &OfferingsAd{Producer: "idp-c1", Repository: "ghcr.io/acme/pacto-inferred/idp-c1/services"}}}
	}
	if repo, ok := own().OfferingsRepository(); !ok || repo != "ghcr.io/acme/pacto-inferred/idp-c1/services" {
		t.Fatalf("own repository = %q %v", repo, ok)
	}
	for name, edit := range map[string]func(*Result){
		"no installation":    func(r *Result) { r.Installation = nil },
		"no offerings":       func(r *Result) { r.Installation.Offerings = nil },
		"no registry":        func(r *Result) { r.Installation.Registry = "" },
		"no cluster":         func(r *Result) { r.Cluster = "" },
		"other cluster":      func(r *Result) { r.Cluster = "c2" },
		"other registry":     func(r *Result) { r.Installation.Registry = "ghcr.io/other" },
		"other producer":     func(r *Result) { r.Installation.Offerings.Producer = "idp-c1x" },
		"producer mismatch":  func(r *Result) { r.Installation.Offerings.Repository = "ghcr.io/acme/pacto-inferred/x-c1/services" },
		"no contribution":    func(r *Result) { r.Installation.Offerings.Repository = "ghcr.io/acme/idp-c1" },
		"nested under other": func(r *Result) { r.Installation.Offerings.Repository = "ghcr.io/acme/x/pacto-inferred/idp-c1/services" },
	} {
		r := own()
		edit(&r)
		if repo, ok := r.OfferingsRepository(); ok {
			t.Errorf("%s: read %q", name, repo)
		}
	}
}

// TestInstallationAllowedRoundTrip: the allowed lists survive Encode and
// Decode sorted, cleaned and capped at MaxAllowed, and Encode leaves the
// caller's lists untouched.
func TestInstallationAllowedRoundTrip(t *testing.T) {
	many := make([]string, MaxAllowed+5)
	for i := range many {
		many[i] = fmt.Sprintf("d%03d.acme.io", i)
	}
	in := &AllowedAd{Domains: []string{"z.acme.io", "apps.acme.io\u202e"}, Issuers: many, IdentityProviders: []string{"corp"}, StorageLocations: []string{"offsite", "default"}}
	data, err := Encode(Result{AsOf: asOf, Installation: &Installation{Registry: "ghcr.io/acme", Allowed: in}})
	if err != nil {
		t.Fatal(err)
	}
	if in.Domains[0] != "z.acme.io" || in.Domains[1] != "apps.acme.io\u202e" {
		t.Errorf("Encode changed the caller's lists: %q", in.Domains)
	}
	res, err := Decode(data)
	if err != nil {
		t.Fatal(err)
	}
	a := res.Installation.Allowed
	if !slices.Equal(a.Domains, []string{"apps.acme.io", "z.acme.io"}) || len(a.Issuers) != MaxAllowed || a.Issuers[0] != "d000.acme.io" ||
		!slices.Equal(a.IdentityProviders, []string{"corp"}) || !slices.Equal(a.StorageLocations, []string{"default", "offsite"}) {
		t.Errorf("allowed = %+v", a)
	}
	if res, _ := Decode(mustEncode(t, Result{AsOf: asOf, Installation: &Installation{}})); res.Installation.Allowed != nil {
		t.Errorf("an installation advertising no lists decoded %+v", res.Installation.Allowed)
	}
}

// TestDeclaredCopiesAllowed: the declared block carries the advertised
// lists as copies, and nil when none is advertised (unread, never empty).
func TestDeclaredCopiesAllowed(t *testing.T) {
	res := Result{Cluster: "uid-1", Installation: &Installation{Allowed: &AllowedAd{Domains: []string{"apps.acme.io"}, Issuers: []string{}, IdentityProviders: []string{"corp"}, StorageLocations: []string{"default"}}}}
	d := res.Declared("x")
	if d.Allowed == nil || !slices.Equal(d.Allowed.Domains, []string{"apps.acme.io"}) || len(d.Allowed.Issuers) != 0 || !slices.Equal(d.Allowed.IdentityProviders, []string{"corp"}) ||
		!slices.Equal(d.Allowed.StorageLocations, []string{"default"}) {
		t.Fatalf("declared allowed = %+v", d.Allowed)
	}
	d.Allowed.Domains[0] = "changed"
	if res.Installation.Allowed.Domains[0] != "apps.acme.io" {
		t.Error("Declared shares the advertised lists")
	}
	if d := (Result{Installation: &Installation{}}).Declared("x"); d.Allowed != nil {
		t.Errorf("no advertisement declared %+v", d.Allowed)
	}
}

func mustEncode(t *testing.T, r Result) []byte {
	t.Helper()
	data, err := Encode(r)
	if err != nil {
		t.Fatal(err)
	}
	return data
}

// TestProviderConfigsBounded: Encode refuses more ProviderConfig rows or
// kinds than a reader keeps; Decode cuts a longer list and then reads no
// kind whole, so no target reads missing for a row it cut. Each row's
// federation is judged again from its source.
func TestProviderConfigsBounded(t *testing.T) {
	row := envoffering.ProviderConfigRow{APIVersion: "aws.upbound.io/v1beta1", Kind: "ProviderConfig", Name: "prod-eu\u202e", Source: "Secret", Federation: envoffering.Federated}
	inst := installation(pushed)
	inst.ProviderConfigs, inst.ProviderConfigKinds = []envoffering.ProviderConfigRow{row}, []string{"aws.upbound.io/v1beta1/ProviderConfig"}
	data, err := Encode(Result{AsOf: asOf, Installation: inst})
	if err != nil {
		t.Fatal(err)
	}
	res, err := Decode(data)
	if got := res.Installation; err != nil || len(got.ProviderConfigs) != 1 || got.ProviderConfigs[0].Name != "prod-eu" ||
		got.ProviderConfigs[0].Federation != envoffering.Static || !slices.Equal(got.ProviderConfigKinds, inst.ProviderConfigKinds) {
		t.Fatalf("round trip = %+v, %v", got, err)
	}
	if inst.ProviderConfigs[0].Name != "prod-eu\u202e" {
		t.Error("Encode changed its input")
	}
	for _, over := range []*Installation{
		{ProviderConfigs: make([]envoffering.ProviderConfigRow, envoffering.MaxProviderConfigs+1)},
		{ProviderConfigKinds: make([]string, envoffering.MaxProviderConfigs+1)},
	} {
		if _, err := Encode(Result{Installation: over}); err == nil || !strings.Contains(err.Error(), "ProviderConfigs") {
			t.Errorf("Encode wrote %d rows and %d kinds: %v", len(over.ProviderConfigs), len(over.ProviderConfigKinds), err)
		}
	}
	over := installation(nil)
	over.ProviderConfigs, over.ProviderConfigKinds = make([]envoffering.ProviderConfigRow, envoffering.MaxProviderConfigs+1), []string{"x/v1/K"}
	res, err = Decode(mustJSON(t, Result{SchemaVersion: SchemaVersion, Installation: over}))
	if err != nil || len(res.Installation.ProviderConfigs) != envoffering.MaxProviderConfigs || res.Installation.ProviderConfigKinds != nil {
		t.Errorf("Decode kept %d rows and kinds %v, %v", len(res.Installation.ProviderConfigs), res.Installation.ProviderConfigKinds, err)
	}
}

// TestInstallationBlocksRoundTrip: an advertised trust list survives Encode
// and Decode and reaches the declared block as a copy; an empty list stays
// an empty, read list; one that does not validate decodes as unread.
func TestInstallationBlocksRoundTrip(t *testing.T) {
	in := &block.Trust{Publishers: []block.Publisher{{Identity: "ana@acme.com", Issuer: "https://accounts.google.com"}},
		Catalogs:           []block.Catalog{{Name: "platform", Ref: "ghcr.io/acme/catalogs/platform:1.0.0", Identity: "ana@acme.com", Issuer: "https://accounts.google.com"}},
		RequirePostQuantum: true}
	res, err := Decode(mustEncode(t, Result{AsOf: asOf, Installation: &Installation{Blocks: in}}))
	if err != nil {
		t.Fatal(err)
	}
	d := res.Declared("x")
	// blocks.requirePostQuantum reaches every surface that reads the
	// advertisement: the dashboard, the MCP tools and pacto block --detected.
	if d.Trust == nil || len(d.Trust.Publishers) != 1 || d.Trust.Catalogs[0].Name != "platform" || !d.Trust.RequirePostQuantum {
		t.Fatalf("trust = %+v", d.Trust)
	}
	d.Trust.Publishers[0].Identity = "changed"
	if res.Installation.Blocks.Publishers[0].Identity != "ana@acme.com" {
		t.Error("the declared block shares the advertisement's publishers")
	}
	if res, _ := Decode(mustEncode(t, Result{AsOf: asOf, Installation: &Installation{Blocks: &block.Trust{}}})); res.Installation.Blocks == nil {
		t.Error("an empty advertised list decoded as unread")
	}
	bad := &block.Trust{Publishers: []block.Publisher{{Issuer: "https://accounts.google.com"}}}
	inst := &Installation{Blocks: bad}
	if res, _ := Decode(mustEncode(t, Result{AsOf: asOf, Installation: inst})); res.Installation.Blocks != nil || res.Declared("x").Trust != nil {
		t.Errorf("an invalid list decoded as %+v", res.Installation.Blocks)
	}
	if inst.Blocks != bad {
		t.Error("Encode changed the caller's installation")
	}
}

// TestDeclaredKeepsEveryTrustField: the trust list the operator advertises
// reaches the reader whole. The fixture sets every advertised field of
// block.Trust (a new field fails here until it is set), so no field is
// copied by hand and dropped, as the budget ceiling once was.
func TestDeclaredKeepsEveryTrustField(t *testing.T) {
	zero := 0.0
	full := block.Trust{
		Publishers:         []block.Publisher{{Identity: "acme", Issuer: "iss", Kinds: []block.Kind{block.KindAdapter}}},
		Catalogs:           []block.Catalog{{Name: "starter", Ref: "oci://ghcr.io/acme/catalog", Identity: "id", Issuer: "iss"}},
		Sources:            block.SourceSettings{AllowedHosts: []string{"opencost.svc"}},
		HelmRepositories:   []block.HelmRepository{{URL: "https://charts.acme.io", AllowPrivate: true}},
		RequirePostQuantum: true,
		Budget:             block.Budget{Monthly: &zero, Currency: "USD", Mode: block.BudgetWarn},
	}
	v := reflect.ValueOf(full)
	for i := range v.NumField() {
		f := v.Type().Field(i)
		if f.Tag.Get("json") != "-" && v.Field(i).IsZero() {
			t.Fatalf("the fixture leaves block.Trust.%s unset: set it so Declared is held to carry it", f.Name)
		}
	}
	d := (Result{Installation: &Installation{Blocks: &full}}).Declared("x")
	if d.Trust == nil || !reflect.DeepEqual(*d.Trust, full) {
		t.Fatalf("Declared trust = %+v, want %+v", d.Trust, full)
	}
	d.Trust.Publishers[0].Identity = "changed"
	if full.Publishers[0].Identity != "acme" {
		t.Error("Declared shares the advertised trust list")
	}
}
