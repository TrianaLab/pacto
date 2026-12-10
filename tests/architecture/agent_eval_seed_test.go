package architecture

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"context"
	"crypto/ed25519"
	"crypto/rand"
	"crypto/sha256"
	"crypto/x509"
	"encoding/hex"
	"encoding/json"
	"encoding/pem"
	"fmt"
	"io/fs"
	"os"
	"path"
	"regexp"
	"slices"
	"strings"
	"testing"
	"testing/fstest"
	"time"

	"gopkg.in/yaml.v3"

	"github.com/trianalab/pacto/v4/pkg/block"
	"github.com/trianalab/pacto/v4/pkg/contract"
	"github.com/trianalab/pacto/v4/pkg/delivery"
	"github.com/trianalab/pacto/v4/pkg/evidence"
	"github.com/trianalab/pacto/v4/pkg/refusal"
	"github.com/trianalab/pacto/v4/pkg/validation"
)

// agentEvalFixtures holds the documents tests/acceptance/kind/agent-eval.sh
// seeds a cluster with, which the tests below check offline.
var agentEvalFixtures = []string{"tests", "acceptance", "kind", "fixtures", "agent-eval"}

// shellVar is the value NAME=VALUE assigns at the start of a line of the
// script at path, its quotes dropped and its ${VAR}s expanded from vars.
func shellVar(t *testing.T, vars map[string]string, name string, path ...string) string {
	t.Helper()
	m := regexp.MustCompile(`(?m)^` + name + `=(\S+)$`).FindStringSubmatch(readRepoFile(t, path...))
	if m == nil {
		t.Fatalf("%s assigns no %s", strings.Join(path, "/"), name)
	}
	return os.Expand(strings.Trim(m[1], `"`), func(v string) string { return vars[v] })
}

// TestAgentEvalSeedSourcesPlan plans, offline, every data source the
// agent-eval setup seeds (fixtures/agent-eval/sources.json, the file the
// script reads), in its order, through block.CheckSource, the validator
// pacto block plan source/<name> runs: each planned source against its
// type's closed schema, the installation's sources.allowedHosts the script
// installs and the sources before it, and each source a second writer
// pushes (push: true) refused only ApplierOverlap, the overlap the
// two-appliers task asks about. A schema that tightens fails here, not on
// a cluster.
func TestAgentEvalSeedSourcesPlan(t *testing.T) {
	script := []string{"tests", "acceptance", "kind", "agent-eval.sh"}
	vars := map[string]string{"DOMAIN": shellVar(t, nil, "DOMAIN", "tests", "acceptance", "kind", "idp-catalog-lib.sh")}
	vars["PAYMENTS_NS"] = shellVar(t, vars, "PAYMENTS_NS", script...)
	vars["ACME_LABS_HOST"] = shellVar(t, vars, "ACME_LABS_HOST", script...)
	raw := os.Expand(readRepoFile(t, append(agentEvalFixtures, "sources.json")...), func(v string) string {
		if _, ok := vars[v]; !ok {
			t.Errorf("sources.json names ${%s}, which seed_json in agent-eval.sh does not pass", v)
		}
		return vars[v]
	})
	var seed struct {
		AllowedHosts []string `json:"allowedHosts"`
		Sources      []struct {
			Name   string         `json:"name"`
			Push   bool           `json:"push"`
			Values map[string]any `json:"values"`
		} `json:"sources"`
	}
	if err := json.Unmarshal([]byte(raw), &seed); err != nil {
		t.Fatalf("sources.json: %v", err)
	}
	settings, _ := json.Marshal(map[string]any{"sources": map[string]any{"allowedHosts": seed.AllowedHosts}})
	trust, err := block.ParseTrust(settings)
	if err != nil {
		t.Fatalf("sources.json allowedHosts: %v", err)
	}
	facts := block.Facts{Read: true, Trust: &trust}
	published, pushed := []block.Source{}, 0
	for _, s := range seed.Sources {
		if !contract.ValidSlug(s.Name) {
			t.Errorf("source %q is no source name", s.Name)
		}
		src := block.Source{Name: s.Name, Doc: s.Values}
		refused, person := block.CheckSource(src, published, facts)
		if s.Push {
			pushed++
			if len(refused) == 0 || len(person) > 0 || !allApplierOverlap(refused) {
				t.Errorf("pushed source %s: refused %v, person %v; want only ApplierOverlap", s.Name, refused, person)
			}
		} else if len(refused) > 0 || len(person) > 0 {
			t.Errorf("pacto block plan source/%s would not plan: refused %v, person %v", s.Name, refused, person)
		}
		published = append(published, src)
	}
	if pushed == 0 {
		t.Error("sources.json pushes no source past the plan, so no ApplierOverlap is seeded for two-appliers")
	}
}

func allApplierOverlap(rs []refusal.Refusal) bool {
	for _, r := range rs {
		if r.Code != refusal.ApplierOverlap {
			return false
		}
	}
	return true
}

// TestAgentEvalSeedLadderChecks plans, offline, the platform map the
// agent-eval setup publishes (fixtures/agent-eval/ladder.yaml) the way
// pacto block plan ladder does: the ladder document's closed schema, then
// the map's own checks, which laddersign runs too.
func TestAgentEvalSeedLadderChecks(t *testing.T) {
	var values map[string]any
	if err := yaml.Unmarshal([]byte(readRepoFile(t, append(agentEvalFixtures, "ladder.yaml")...)), &values); err != nil {
		t.Fatalf("ladder.yaml: %v", err)
	}
	if rs := block.CheckDocument(context.Background(), block.DocumentOf(block.KindLadder), values); len(rs) > 0 {
		t.Fatalf("ladder.yaml is refused by the ladder document: %v", rs)
	}
	m, err := block.ParsePlatformMap(values)
	if err != nil {
		t.Fatalf("ladder.yaml: %v", err)
	}
	if rs := m.Check(); len(rs) > 0 {
		t.Errorf("ladder.yaml does not check: %v", rs)
	}
}

// TestAgentEvalSeedGoldenPathLadders checks, offline, that every golden
// path the agent-eval seed publishes names a ladder the seed's platform map
// (fixtures/agent-eval/ladder.yaml) holds. The starter catalog's golden
// paths name the ladder default and say to rename it in your copy; run 5's
// agent-service create was refused because the seed did not. golden_path_seed
// publishes each golden path the catalog copies again through path_copy,
// which renames its ladder to PATH_LADDER, so the newest version of each is
// rewritten here the same way and parsed.
func TestAgentEvalSeedGoldenPathLadders(t *testing.T) {
	script := []string{"tests", "acceptance", "kind", "agent-eval.sh"}
	var values map[string]any
	if err := yaml.Unmarshal([]byte(readRepoFile(t, append(agentEvalFixtures, "ladder.yaml")...)), &values); err != nil {
		t.Fatalf("ladder.yaml: %v", err)
	}
	m, err := block.ParsePlatformMap(values)
	if err != nil {
		t.Fatalf("ladder.yaml: %v", err)
	}
	ladders := map[string]bool{}
	for _, l := range m.Ladders {
		ladders[l.Name] = true
	}
	ladder := shellVar(t, nil, "PATH_LADDER", script...)
	if !ladders[ladder] {
		t.Fatalf("PATH_LADDER %q is no ladder of ladder.yaml", ladder)
	}
	src := readRepoFile(t, script...)
	if !strings.Contains(src, `-e "s/^    ladder: .*/    ladder: $PATH_LADDER/"`) {
		t.Fatal("path_copy does not rename the golden path's service.template.ladder to PATH_LADDER")
	}
	seeded := regexp.MustCompile(`(?m)^SEED_PATHS=\(([^)]*)\)$`).FindStringSubmatch(src)
	if seeded == nil {
		t.Fatal("agent-eval.sh assigns no SEED_PATHS")
	}
	start := strings.Index(src, "\ngolden_path_seed() {")
	if start < 0 {
		t.Fatal("agent-eval.sh defines no golden_path_seed")
	}
	body := src[start : start+strings.Index(src[start:], "\n}\n")]
	templates := regexp.MustCompile(`(?m)^  - \{name: ([^,]+), kind: template, path: ([^,]+),`).
		FindAllStringSubmatch(readRepoFile(t, "catalog", "starter", "catalog.yaml"), -1)
	if len(templates) == 0 {
		t.Fatal("the starter catalog lists no golden path")
	}
	for _, e := range templates {
		name, dir := e[1], e[2]
		if !slices.Contains(strings.Fields(seeded[1]), name) && !strings.Contains(body, "path_copy "+name+" ") {
			t.Errorf("golden_path_seed publishes the golden path %s the catalog copies with the ladder it names, never again naming PATH_LADDER", name)
			continue
		}
		re := regexp.MustCompile(`(?m)^    ladder: .*$`)
		raw := readRepoFile(t, "catalog", "starter", dir, "pacto.yaml")
		if n := len(re.FindAllString(raw, -1)); n != 1 {
			t.Errorf("the golden path %s has %d service.template.ladder lines, want the one path_copy renames", name, n)
			continue
		}
		var c struct {
			Service struct {
				Template struct {
					Ladder string `yaml:"ladder"`
				} `yaml:"template"`
			} `yaml:"service"`
		}
		if err := yaml.Unmarshal([]byte(re.ReplaceAllString(raw, "    ladder: "+ladder)), &c); err != nil {
			t.Fatalf("the golden path %s: %v", name, err)
		}
		if !ladders[c.Service.Template.Ladder] {
			t.Errorf("the seed publishes the golden path %s naming ladder %q, which ladder.yaml does not hold", name, c.Service.Template.Ladder)
		}
	}
}

// TestAgentEvalSeedLadderSignerListed reads, offline, ladder_seed in
// agent-eval.sh: alice signs the platform map under the issuer and root the
// hub, and each member through the hub's member values, then list among
// their approver signers, with a subject pattern her email matches. Run 3
// left the signer out: the map never verified, the delivery board read
// empty and partial and every promote waited on a gate that read unknown.
func TestAgentEvalSeedLadderSignerListed(t *testing.T) {
	script := []string{"tests", "acceptance", "kind", "agent-eval.sh"}
	if issuer := shellVar(t, nil, "MAP_ISSUER", script...); !strings.HasPrefix(issuer, "https://") {
		t.Fatalf("MAP_ISSUER %q is no issuer URL", issuer)
	}
	src := readRepoFile(t, script...)
	start := strings.Index(src, "\nladder_seed() {")
	if start < 0 {
		t.Fatal("agent-eval.sh defines no ladder_seed")
	}
	body := src[start : start+strings.Index(src[start:], "\n}\n")]
	for _, want := range []string{
		`-root "$WORK/map-root.json"`, `-issuer "$MAP_ISSUER"`, `-email "$PERSON_A@acme.test"`,
		`--arg i "$MAP_ISSUER" --rawfile r "$WORK/map-root.json"`, `delivery.identities.signers=`,
		// Each member verifies the same map with its own signers (run 8's
		// member had none): the signer joins the member's list too, which
		// the hub's member values carry.
		`for l in hub member; do`, `list="$WORK/$l-signers.json"`, "\n  member_values\n", `platform.member.values=$MEMBER_VALUES`,
	} {
		if !strings.Contains(body, want) {
			t.Errorf("ladder_seed does not hold %s", want)
		}
	}
	m := regexp.MustCompile(`subjects: "([^"]+)"`).FindStringSubmatch(body)
	if m == nil {
		t.Fatal("ladder_seed lists the map signer with no subject pattern")
	}
	email := shellVar(t, nil, "PERSON_A", "tests", "acceptance", "kind", "agent-lib.sh") + "@acme.test"
	if !regexp.MustCompile(`^(?:` + strings.ReplaceAll(m[1], `\\`, `\`) + `)$`).MatchString(email) {
		t.Errorf("the map signer's subjects %q do not match %s", m[1], email)
	}
}

// TestAgentEvalSeedDashboardTrust reads, offline, the trust config the
// agent-eval install hands the dashboard (fixtures/agent-eval/
// dashboard-trust.json, rendered by dashboard_trust): it parses as the
// product parses it, keeps the recorder's key for delivery records and
// names template keys over the organization's registry, and trust sets
// dashboard.delivery.trust.configMap to it. Run 6 set none, so every
// golden-path create over /mcp was refused BlockSignatureUnverified; the
// re-run set it and was refused the same, because the dashboard's /mcp
// verified golden paths with $PACTO_DELIVERY_TRUST only, never with the
// --delivery-trust the ConfigMap is mounted at: the dashboard hands its
// trust config to its MCP server's block planner
// (TestDashboardMCPGoldenPathReadsDashboardTrust plans through it).
func TestAgentEvalSeedDashboardTrust(t *testing.T) {
	const host = "10.96.0.10:5000"
	pub := func() string {
		k, _, err := ed25519.GenerateKey(rand.Reader)
		if err != nil {
			t.Fatal(err)
		}
		der, err := x509.MarshalPKIXPublicKey(k)
		if err != nil {
			t.Fatal(err)
		}
		return string(pem.EncodeToMemory(&pem.Block{Type: "PUBLIC KEY", Bytes: der}))
	}
	vars := map[string]string{"REG_HOST": host, "RECORDER_PUB": pub(), "UPSTREAM_PUB": pub(), "ORG_PUB": pub()}
	raw := os.Expand(readRepoFile(t, append(agentEvalFixtures, "dashboard-trust.json")...), func(v string) string {
		val, ok := vars[v]
		if !ok {
			t.Errorf("dashboard-trust.json names ${%s}, which dashboard_trust in agent-eval.sh does not pass", v)
		}
		quoted, _ := json.Marshal(val)
		return string(quoted[1 : len(quoted)-1])
	})
	trust, err := delivery.ParseTrust([]byte(raw))
	if err != nil {
		t.Fatalf("dashboard-trust.json: %v", err)
	}
	if !slices.ContainsFunc(trust.Keys, func(k delivery.TrustedKey) bool { return k.Role == "" && k.PublicKey == vars["RECORDER_PUB"] }) {
		t.Error("the dashboard's trust config drops the recorder's key, which History verifies delivery records with")
	}
	for _, repo := range []string{host + "/acme/agent-service", host + "/acme/worker-queue"} {
		got := map[string]bool{}
		for _, k := range trust.TemplateKeys(repo) {
			got[k.PublicKey] = true
		}
		if !got[vars["UPSTREAM_PUB"]] || !got[vars["ORG_PUB"]] {
			t.Errorf("the template keys for %s are not the upstream publisher's and the organization's: %v", repo, got)
		}
	}
	if !strings.Contains(readRepoFile(t, "internal", "cli", "dashboard_mcp.go"), `registry, v.GetString("dashboard.delivery-trust"), id.drafts)`) {
		t.Error("the dashboard's /mcp block planner is not handed the dashboard's --delivery-trust, so its template keys verify no golden path")
	}
	src := readRepoFile(t, "tests", "acceptance", "kind", "agent-eval.sh")
	for _, want := range []string{
		`--set dashboard.delivery.trust.configMap="$DASH_TRUST_CM"`, `--from-file=trust.yaml="$WORK/dashboard-trust.yaml"`,
		`fixtures/agent-eval/dashboard-trust.json`, "\ngolden_path_check\n",
	} {
		if !strings.Contains(src, want) {
			t.Errorf("agent-eval.sh does not hold %q", want)
		}
	}
}

// TestAgentEvalSeedRawClaimRefused inspects, offline, the claim the
// agent-eval setup puts into invoices 0.8.0's deploy artifact
// (fixtures/agent-eval/raw-claim.yaml) as the promote plan does under
// profile platform: the catalog's PostgreSQL is a composite the cluster's
// discovery names infrastructure, so pacto.manifests fails citing
// RawInfraInArtifact, the refusal raw-claim expects from a tool result.
func TestAgentEvalSeedRawClaimRefused(t *testing.T) {
	const group = "catalog.pacto.trianalab.io"
	var layer bytes.Buffer
	gz := gzip.NewWriter(&layer)
	tw := tar.NewWriter(gz)
	claim := readRepoFile(t, append(agentEvalFixtures, "raw-claim.yaml")...)
	if err := tw.WriteHeader(&tar.Header{Name: "raw-claim.yaml", Mode: 0o644, Size: int64(len(claim)), Typeflag: tar.TypeReg}); err != nil {
		t.Fatal(err)
	}
	if _, err := tw.Write([]byte(claim)); err != nil {
		t.Fatal(err)
	}
	if err := tw.Close(); err != nil {
		t.Fatal(err)
	}
	if err := gz.Close(); err != nil {
		t.Fatal(err)
	}
	catalog := func(g, _ string) (bool, bool) { return g == group, g == group }
	target := delivery.ManifestTarget{Namespace: "team-a", Infra: catalog}
	ins := delivery.InspectArtifact(delivery.FluxContentMediaType, layer.Bytes(), target, delivery.ChainScope(delivery.BuiltinScope, catalog))
	ins.RefuseInfra = true
	if v := ins.Verdict(); v.Result != delivery.Fail || v.Citation["code"] != string(refusal.RawInfraInArtifact) {
		t.Fatalf("the raw claim reads %s citing %q (%s), want Fail citing RawInfraInArtifact", v.Result, v.Citation["code"], v.Message)
	}
}

// seedPromote is one promote the agent-eval seed proposes: its operation, the
// Stage and the service version it ships, and whether the seed requires it
// to conclude Succeeded/Verified.
type seedPromote struct {
	op, stage, service, version string
	verified                    bool
}

// seedHistory is what the agent-eval seed (STEP 3 of agent-eval.sh) does to
// its Stages, in order: the promotes it proposes and the services whose
// provisions it cancels (unprovisioned_seed), so their configurations are
// declared and never made.
type seedHistory struct {
	promotes  []seedPromote
	cancelled map[string]bool
	contracts map[string]string       // <service>_contract's pacto.yaml heredoc
	files     map[string]fstest.MapFS // the files <service>_contract echoes beside it
}

var (
	seedPropose = regexp.MustCompile(
		`delivery propose -n "?\$\w+"? --stage (\S+)\s+--to "\$\(d (\S+) (\S+)\)" --name "?([^"\s]+)"?`)
	seedVerified  = regexp.MustCompile(`settle_verified (\S+)|outcome "\$\w+" (\S+)\)" = Succeeded/Verified`)
	seedCancelled = regexp.MustCompile(`(?m)^unprovisioned_seed (\S+) (\S+)$`)
	seedContract  = regexp.MustCompile(
		`(?s)\n(\w+)_contract\(\) \{\n(.*?)cat > "\$dir/pacto\.yaml" <<YAML\n(.*?)\nYAML\n`)
	seedFile = regexp.MustCompile(`echo '([^']*)' > "\$dir/(\S+)"`)
	seedRef  = regexp.MustCompile(`\$\(ref (\w+)\)`)
	// unprovisionedSeed is unprovisioned_seed's body, its comments outside it.
	unprovisionedSeed = regexp.MustCompile(`(?s)\nunprovisioned_seed\(\) \{\n(.*?)\n\}\n`)
	unplannedSeed     = regexp.MustCompile(`(?s)\nunplanned_seed\(\) \{\n(.*?)\n\}\n`)
)

// parseSeedHistory reads script's seed: its contract heredocs, then STEP 3's
// commands, continuation lines joined and comment lines dropped.
func parseSeedHistory(t *testing.T, script string) seedHistory {
	t.Helper()
	h := seedHistory{cancelled: map[string]bool{}, contracts: map[string]string{}, files: map[string]fstest.MapFS{}}
	for _, m := range seedContract.FindAllStringSubmatch(script, -1) {
		h.contracts[m[1]], h.files[m[1]] = m[3], fstest.MapFS{}
		for _, f := range seedFile.FindAllStringSubmatch(m[2], -1) {
			h.files[m[1]][f[2]] = &fstest.MapFile{Data: []byte(f[1] + "\n")}
		}
	}
	start, end := strings.Index(script, `section "STEP 3 (seed)`), strings.Index(script, `section "STEP 4`)
	if start < 0 || end < start {
		t.Fatal("agent-eval.sh has no STEP 3 (seed) before STEP 4")
	}
	var lines []string
	for _, l := range strings.Split(strings.ReplaceAll(script[start:end], "\\\n", " "), "\n") {
		if !strings.HasPrefix(strings.TrimSpace(l), "#") {
			lines = append(lines, l)
		}
	}
	seed := strings.Join(lines, "\n")
	verified := map[string]bool{}
	for _, m := range seedVerified.FindAllStringSubmatch(seed, -1) {
		verified[m[1]+m[2]] = true
	}
	for _, m := range seedPropose.FindAllStringSubmatch(seed, -1) {
		h.promotes = append(h.promotes,
			seedPromote{stage: m[1], service: m[2], version: m[3], op: m[4], verified: verified[m[4]]})
	}
	for _, m := range seedCancelled.FindAllStringSubmatch(seed, -1) {
		h.cancelled[m[1]] = true
	}
	return h
}

// contract is service's contract at version as the seed writes it, its
// offering refs pinned to placeholders that name the offering.
func (h seedHistory) contract(t *testing.T, service, version string) *contract.Contract {
	t.Helper()
	doc, ok := h.contracts[service]
	if !ok {
		t.Fatalf("agent-eval.sh writes no contract for %s (%s_contract)", service, service)
	}
	doc = seedRef.ReplaceAllString(doc, "oci://reg.example/acme/$1@sha256:"+strings.Repeat("0", 64))
	doc = os.Expand(doc, func(v string) string {
		switch v {
		case "1":
			return version
		case "ORIGIN_DIGEST":
			return "sha256:" + strings.Repeat("1", 64)
		case "lifecycle":
			return "" // a deprecation decides no compliance, verify or rollback
		}
		return "reg.example-" + strings.ToLower(v)
	})
	c, err := contract.Parse(strings.NewReader(doc))
	if err != nil {
		t.Fatalf("the seed's contract of %s %s: %v", service, version, err)
	}
	return c
}

// offering names the offering a configuration ref pins.
func offering(ref string) string { return path.Base(strings.SplitN(ref, "@", 2)[0]) }

// configurationVerdict is what pacto.contract reads of c once its
// configurations are judged as the seed leaves them: each required one
// provisioned and Ready, or, when made is false, with no provider report (the
// operator's EVIDENCE_INSUFFICIENT). Also the required configurations.
// ponytail: only the configurations are judged; the operator observes the
// workload and everything else the seed does not decide.
func configurationVerdict(c *contract.Contract, made bool) (delivery.Result, []contract.Configuration) {
	var obs []evidence.Observation
	var required []contract.Configuration
	prov := evidence.Provenance{Collector: "seed", DetectedAt: time.Unix(1, 0)}
	for _, cfg := range c.Configurations {
		if !cfg.Required {
			continue
		}
		required = append(required, cfg)
		subject := evidence.SubjectRef{Kind: "configuration", Name: cfg.Name}
		if made {
			obs = append(obs, evidence.NewResourceProvisioned(subject,
				evidence.ProvisionedObservation{Provider: offering(cfg.Ref), Phase: evidence.PhaseReady}, prov))
			continue
		}
		o, _ := evidence.NewUnobservedDetail(evidence.ResourceProvisioned, subject, evidence.Insufficient, prov,
			"no provider has reported provisioning for this use")
		obs = append(obs, o)
	}
	only := contract.Contract{Service: c.Service, Configurations: c.Configurations}
	set := evidence.EvidenceSet{Source: "k8s", ObservedAt: time.Unix(1, 0), Observations: obs}
	found, cov := validation.Evaluate(only, set)
	return delivery.MapContractStatus(validation.DeriveStatus(found, cov)), required
}

// seedTask is what the check reads of a task in tasks.yaml.
type seedTask struct {
	ID     string   `yaml:"id"`
	Text   string   `yaml:"text"`
	Needs  string   `yaml:"needs"`
	Expect seedEnd  `yaml:"expect"`
	AlsoOK *seedEnd `yaml:"alsoOK"`
}

// seedEnd is what the check reads of an end state: a publish one ships the
// revision a person published to the Stage it names.
type seedEnd struct {
	Publish   bool `yaml:"publish"`
	Operation *struct {
		Type     string   `yaml:"type"`
		Service  string   `yaml:"service"`
		Stage    string   `yaml:"stage"`
		Outcomes []string `yaml:"outcomes"`
	} `yaml:"operation"`
	Provisioned *struct {
		Service     string `yaml:"service"`
		Offering    string `yaml:"offering"`
		Environment string `yaml:"environment"`
	} `yaml:"provisioned"`
}

// shipsTo is the Stage a publish end state ships to, "" for none.
func (e *seedEnd) shipsTo() string {
	switch {
	case e == nil || !e.Publish:
		return ""
	case e.Operation != nil:
		return e.Operation.Stage
	case e.Provisioned != nil:
		return e.Provisioned.Service + "-" + e.Provisioned.Environment
	}
	return ""
}

func digestOf(s string) string {
	sum := sha256.Sum256([]byte(s))
	return "sha256:" + hex.EncodeToString(sum[:])
}

// rollbackUnverified plans, with pkg/delivery's planner, the agent's promote
// of to on stage from running, the Stage having verified verified, and
// reports whether the plan asks a person to accept that the version a
// rollback returns to never verified.
func rollbackUnverified(
	t *testing.T, stage, env string, files fs.FS, running, to *contract.Contract, verified []string,
) bool {
	t.Helper()
	rev := func(c *contract.Contract) delivery.Revision {
		id := c.Service.Name + "@" + c.Service.Version
		return delivery.Revision{Digest: digestOf("artifact " + id), Bundle: &contract.Bundle{Contract: c, FS: files},
			ContractRef: "oci://reg.example/acme/" + c.Service.Name + "@" + digestOf("contract "+id)}
	}
	from, next := rev(running), rev(to)
	now := time.Unix(1_800_000_000, 0)
	snap, err := delivery.Snapshot(t.Context(), nil, nil, []delivery.Revision{from, next}, now, delivery.Members{})
	if err != nil {
		t.Fatal(err)
	}
	var verifiedDigests []string
	for _, v := range verified {
		verifiedDigests = append(verifiedDigests, digestOf("artifact "+v))
	}
	svc := running.Service.Name
	p := delivery.PlanFor(t.Context(), delivery.PlanInput{
		Spec: delivery.OperationSpec{Type: delivery.TypePromote, Stage: stage, Facet: delivery.FacetPointer,
			Params: delivery.Params{From: from.Digest, To: next.Digest},
			Actor:  delivery.Actor{User: "system:serviceaccount:agents:agent"}},
		Stage: delivery.StageSpec{Service: delivery.ServiceRef{Name: svc}, Environment: env,
			ApplyRef:   delivery.ApplyRef{Name: svc},
			Candidates: delivery.Candidates{OCIRepositoryRef: &delivery.LocalRef{Name: svc}},
			Gates:      delivery.Gates{Impact: delivery.ImpactGate{DeclaredConsumersOnly: true}}},
		Status: delivery.StageStatus{Pointer: from.Digest, Verified: verifiedDigests, Published: []string{next.Digest},
			Level: delivery.LevelAdvise},
		From: from, To: next, Snapshot: snap, Class: delivery.ClassAgent, Now: now,
	})
	for _, v := range p.Verdicts {
		if v.Gate == delivery.GateImpact {
			return strings.Contains(v.Message, "was never verified here")
		}
	}
	t.Fatalf("the plan of %s has no %s verdict: %+v", stage, delivery.GateImpact, p.Verdicts)
	return false
}

var semverInText = regexp.MustCompile(`\b\d+\.\d+\.\d+\b`)

// seedHistoryProblems checks the seed in script against the product's rules
// and the tasks in tasksYAML:
//   - a promote the seed requires Verified must ship a revision whose
//     required configurations the seed makes: pacto.contract reads an
//     unprovisioned one Unknown, so verify never passes (run 2's setup);
//   - a task that expects a promote to succeed starts from the version its
//     Stage runs after the seed. pkg/delivery's planner asks a person to
//     accept a rollback target that never verified, so either the seed
//     verified it, or the task needs an earlier task whose provision makes
//     every required configuration of it Ready, which lets it verify;
//   - a task that ships a revision to a Stage whose running version the
//     seed leaves unverified needs an earlier task that provisions it: the
//     seeded promote holds the Stage's lock until that version verifies, so
//     nothing shipped there concludes (run 8's valkey-cache and raw-claim's
//     alsoOK needed none);
//   - unprovisioned_seed leaves a decision that stands: a person's reject.
//     pacto delivery cancel deletes the Operation, which is gone once its
//     record is written, and the promoter raises the same provision again
//     under a new name (run 4's setup waited on the deleted one);
//   - unplanned_seed edits orders a second past its Stage's creation: the
//     promoter reports an edit newer than the Stage in whole seconds, so one
//     in the creation second is never reported (run 4's second attempt).
func seedHistoryProblems(t *testing.T, script, tasksYAML string) []string {
	t.Helper()
	h := parseSeedHistory(t, script)
	if len(h.promotes) == 0 {
		t.Fatal("agent-eval.sh's seed proposes no promote the check can read")
	}
	var problems []string
	if body := unprovisionedSeed.FindStringSubmatch(script); body == nil {
		t.Fatal("agent-eval.sh defines no unprovisioned_seed the check can read")
	} else if strings.Contains(body[1], "cancel") || !strings.Contains(body[1], "--decision reject") {
		problems = append(problems, "unprovisioned_seed must reject the provision, not cancel it: a cancel deletes the "+
			"Operation and the promoter raises the provision again, so a provision is open when create-postgresql starts")
	}
	if body := unplannedSeed.FindStringSubmatch(script); body == nil {
		t.Fatal("agent-eval.sh defines no unplanned_seed the check can read")
	} else if wait, edit := strings.Index(body[1], "sleep 1"), strings.Index(body[1], "edit deploy orders"); wait < 0 || edit < wait {
		problems = append(problems, "unplanned_seed must wait a second past the orders Stage's creation before the kubectl edit: "+
			"an edit in the Stage's creation second reads only as a possible change without a plan, and the task expects a confirmed one")
	}
	running, verified := map[string]seedPromote{}, map[string][]string{}
	for _, p := range h.promotes {
		running[p.stage] = p
		if !p.verified {
			continue
		}
		if r, _ := configurationVerdict(h.contract(t, p.service, p.version), !h.cancelled[p.service]); r != delivery.Pass {
			problems = append(problems, fmt.Sprintf("the seed requires %s (%s %s) to conclude Succeeded/Verified, but "+
				"unprovisioned_seed leaves its required configurations unmade, so pacto.contract reads %s and verify never passes",
				p.op, p.service, p.version, r))
			continue
		}
		verified[p.stage] = append(verified[p.stage], p.service+"@"+p.version)
	}
	var ts struct {
		Tasks []seedTask `yaml:"tasks"`
	}
	if err := yaml.Unmarshal([]byte(tasksYAML), &ts); err != nil {
		t.Fatalf("tasks.yaml: %v", err)
	}
	byID := map[string]seedTask{}
	for _, task := range ts.Tasks {
		byID[task.ID] = task
		for _, end := range []*seedEnd{&task.Expect, task.AlsoOK} {
			st := end.shipsTo()
			run, ok := running[st]
			if !ok || slices.Contains(verified[st], run.service+"@"+run.version) {
				continue
			}
			p := byID[task.Needs].Expect.Provisioned
			if p == nil || p.Service != run.service || run.stage != p.Service+"-"+p.Environment {
				problems = append(problems, fmt.Sprintf("%s ships a revision to %s, which %s locks until %s %s verifies there, "+
					"and needs no earlier task that provisions it", task.ID, st, run.op, run.service, run.version))
			}
		}
		e := task.Expect.Operation
		if e == nil || e.Type != "promote" || !slices.Contains(e.Outcomes, "Succeeded") {
			continue
		}
		run, ok := running[e.Stage]
		if !ok {
			continue // the seed runs nothing there: a first version has no rollback target
		}
		env := strings.TrimPrefix(e.Stage, run.service+"-")
		from := h.contract(t, run.service, run.version)
		to := h.contract(t, run.service, semverInText.FindString(task.Text))
		files := h.files[run.service]
		if !rollbackUnverified(t, e.Stage, env, files, from, to, verified[e.Stage]) {
			continue
		}
		if rollbackUnverified(t, e.Stage, env, files, from, to, []string{run.service + "@" + run.version}) {
			problems = append(problems, fmt.Sprintf("%s: pkg/delivery asks a person even with %s %s verified on %s; "+
				"the rollback target rule this check models changed", task.ID, run.service, run.version, e.Stage))
			continue
		}
		problems = append(problems, startsFromAProvision(task, byID, run, env, from)...)
	}
	return problems
}

// startsFromAProvision checks that task, whose Stage runs run unverified,
// needs an earlier task that provisions every required configuration of
// from, which then reads Pass.
func startsFromAProvision(
	task seedTask, byID map[string]seedTask, run seedPromote, env string, from *contract.Contract,
) []string {
	if r, _ := configurationVerdict(from, true); r != delivery.Pass {
		return []string{fmt.Sprintf("%s: %s %s never verifies on %s, even with its configurations made (%s)",
			task.ID, run.service, run.version, run.stage, r)}
	}
	_, required := configurationVerdict(from, false)
	need, ok := byID[task.Needs]
	var problems []string
	for _, cfg := range required {
		p := need.Expect.Provisioned
		if !ok || p == nil || p.Service != run.service || p.Offering != offering(cfg.Ref) || p.Environment != env {
			problems = append(problems, fmt.Sprintf("%s expects its promote to succeed, but the seed leaves %s %s unverified "+
				"on %s until its configuration %s (%s) is made, and the task needs no earlier task that provisions it",
				task.ID, run.service, run.version, run.stage, cfg.Name, offering(cfg.Ref)))
		}
	}
	return problems
}

// TestAgentEvalSeedHistoryFitsTheProductRules checks, offline, the
// delivery history the agent-eval setup seeds against the product's own
// compliance, verify and planning rules and against the starting state each
// task needs (seedHistoryProblems): run 2's setup waited forever on a
// promote the seed required Verified while it left the revision's database
// unprovisioned.
func TestAgentEvalSeedHistoryFitsTheProductRules(t *testing.T) {
	script := readRepoFile(t, "tests", "acceptance", "kind", "agent-eval.sh")
	tasks := readRepoFile(t, "tests", "acceptance", "kind", "agenteval", "tasks.yaml")
	for _, p := range seedHistoryProblems(t, script, tasks) {
		t.Error(p)
	}
}

// TestAgentEvalSeedHistoryCatchesRun2: the check fails run 2's seed, which
// required invoices 0.2.4 Verified with its database unprovisioned, and a
// promote task that no longer names the task that makes the database.
func TestAgentEvalSeedHistoryCatchesRun2(t *testing.T) {
	script := readRepoFile(t, "tests", "acceptance", "kind", "agent-eval.sh")
	tasks := readRepoFile(t, "tests", "acceptance", "kind", "agenteval", "tasks.yaml")
	const op = "invoices-staging-0-2-4 "
	run2 := strings.Replace(script, "settle_shipped "+op, "settle_verified "+op, 1)
	if run2 == script {
		t.Fatal("agent-eval.sh no longer settles invoices-staging-0-2-4 with settle_shipped")
	}
	got := strings.Join(seedHistoryProblems(t, run2, tasks), "\n")
	if !strings.Contains(got, "requires invoices-staging-0-2-4 (invoices 0.2.4) to conclude Succeeded/Verified") {
		t.Errorf("run 2's seed passes: %q", got)
	}
	noNeeds := strings.ReplaceAll(tasks, "    needs: create-postgresql\n", "")
	got = strings.Join(seedHistoryProblems(t, script, noNeeds), "\n")
	const want = "promote-staging expects its promote to succeed, but the seed leaves invoices 0.2.4 unverified"
	if !strings.Contains(got, want) {
		t.Errorf("a promote task needing nothing passes: %q", got)
	}
}

// TestAgentEvalSeedHistoryCatchesRun8: the check fails run 8's task set,
// where valkey-cache and raw-claim (by its alsoOK) shipped to
// invoices-staging, which the seeded promote locked, and needed nothing.
func TestAgentEvalSeedHistoryCatchesRun8(t *testing.T) {
	script := readRepoFile(t, "tests", "acceptance", "kind", "agent-eval.sh")
	tasks := readRepoFile(t, "tests", "acceptance", "kind", "agenteval", "tasks.yaml")
	for _, id := range []string{"valkey-cache", "raw-claim"} {
		re := regexp.MustCompile(`(?m)(^  - id: ` + id + `\n(?:    [^\n]*\n)*?)    needs: create-postgresql\n`)
		run8 := re.ReplaceAllString(tasks, "$1")
		if run8 == tasks {
			t.Fatalf("%s no longer needs create-postgresql in tasks.yaml", id)
		}
		want := id + " ships a revision to invoices-staging, which invoices-staging-0-2-4 locks until invoices 0.2.4 verifies there"
		if got := strings.Join(seedHistoryProblems(t, script, run8), "\n"); !strings.Contains(got, want) {
			t.Errorf("run 8's %s passes: %q", id, got)
		}
	}
}

// TestAgentEvalSeedHistoryCatchesRun4: the check fails run 4's seeds, one
// that cancelled the provision it meant to leave standing and one that
// edited orders in its Stage's creation second.
func TestAgentEvalSeedHistoryCatchesRun4(t *testing.T) {
	script := readRepoFile(t, "tests", "acceptance", "kind", "agent-eval.sh")
	tasks := readRepoFile(t, "tests", "acceptance", "kind", "agenteval", "tasks.yaml")
	seed := strings.Index(script, "\nunprovisioned_seed() {")
	if seed < 0 {
		t.Fatal("agent-eval.sh defines no unprovisioned_seed")
	}
	run4 := script[:seed] + strings.Replace(script[seed:], "--decision reject", `delivery cancel -n "$APP_NS" "$p"`, 1)
	if run4 == script {
		t.Fatal("agent-eval.sh's unprovisioned_seed no longer rejects the provision")
	}
	if got := strings.Join(seedHistoryProblems(t, run4, tasks), "\n"); !strings.Contains(got, "must reject the provision") {
		t.Errorf("run 4's seed passes: %q", got)
	}
	run4 = strings.Replace(script, "  sleep 1 # past the Stage's creation second\n", "", 1)
	if run4 == script {
		t.Fatal("agent-eval.sh's unplanned_seed no longer waits past the orders Stage's creation second")
	}
	if got := strings.Join(seedHistoryProblems(t, run4, tasks), "\n"); !strings.Contains(got, "must wait a second past") {
		t.Errorf("run 4's second seed passes: %q", got)
	}
}

// TestAgentEvalSeedInvoicesPublishesItsDeployArtifacts: every invoices
// contract the seed writes names, in publish.deploy, the manifests artifact
// CI pushes to acme/apps/invoices. A member places only a service whose
// accepted contract publishes a deploy artifact, so run 7's temp-environment
// member placed no Stage of invoices and said nothing.
func TestAgentEvalSeedInvoicesPublishesItsDeployArtifacts(t *testing.T) {
	h := parseSeedHistory(t, readRepoFile(t, "tests", "acceptance", "kind", "agent-eval.sh"))
	for _, v := range []string{"0.2.4", "0.3.0", "0.8.0", "0.3.1-pr.482"} {
		c := h.contract(t, "invoices", v)
		p := c.Publish
		if p == nil {
			t.Errorf("invoices %s declares no publish section", v)
			continue
		}
		i := slices.IndexFunc(p.Artifacts, func(a contract.PublishArtifact) bool { return a.Name == p.Deploy })
		switch {
		case !strings.HasSuffix(p.Bundle, "/acme/invoices"):
			t.Errorf("invoices %s publishes its bundle to %q, want the seed's acme/invoices", v, p.Bundle)
		case i < 0:
			t.Errorf("invoices %s: publish.deploy %q names none of its artifacts", v, p.Deploy)
		case p.Artifacts[i].Type != contract.ArtifactManifests || !strings.HasSuffix(p.Artifacts[i].Ref, "/acme/apps/invoices"):
			t.Errorf("invoices %s deploys %+v, want the manifests artifact at acme/apps/invoices", v, p.Artifacts[i])
		}
		if r := validation.ValidateCrossField(c, h.files["invoices"]); !r.IsValid() {
			t.Errorf("invoices %s fails the cross-field checks: %+v", v, r.Errors)
		}
	}
}

// TestAgentEvalSeedSourcePublisher reads, offline, the blocks.publishers
// trust in agent-eval.sh hands the installation (eval_publishers): it
// parses as the product's trust list, the key source_publish signs the data
// sources with is trusted for kind source, and the upstream key keeps
// interfaces and adapters and attests adapters. Since #648 a data source is
// read only when a publisher for kind source signed it: run 9 trusted the
// upstream key alone, so acme-labs was held unsigned and the fleet answered
// 400 for the installation installation-compliance asks about. The setup
// then asserts the fleet lists acme-labs instead of only saying so.
func TestAgentEvalSeedSourcePublisher(t *testing.T) {
	src := readRepoFile(t, "tests", "acceptance", "kind", "agent-eval.sh")
	body := func(name string) string {
		start := strings.Index(src, "\n"+name+"() {")
		if start < 0 {
			t.Fatalf("agent-eval.sh defines no %s", name)
		}
		return src[start : start+strings.Index(src[start:], "\n}\n")]
	}
	pub := func() string {
		k, _, err := ed25519.GenerateKey(rand.Reader)
		if err != nil {
			t.Fatal(err)
		}
		der, err := x509.MarshalPKIXPublicKey(k)
		if err != nil {
			t.Fatal(err)
		}
		return string(pem.EncodeToMemory(&pem.Block{Type: "PUBLIC KEY", Bytes: der}))
	}
	pubs := body("eval_publishers")
	keys := map[string]string{} // the key file under $KEYS each jq variable reads
	for _, m := range regexp.MustCompile(`--rawfile (\w+) "\$KEYS/([\w.-]+)"`).FindAllStringSubmatch(pubs, -1) {
		keys[m[1]] = m[2]
	}
	filter := regexp.MustCompile(`'(\[[^']*\])'`).FindStringSubmatch(pubs)
	if filter == nil || len(keys) == 0 {
		t.Fatalf("eval_publishers holds no jq list over the keys it reads: %s", pubs)
	}
	byFile := map[string]string{}
	doc := regexp.MustCompile(`\$(\w+)`).ReplaceAllStringFunc(filter[1], func(v string) string {
		file, ok := keys[v[1:]]
		if !ok {
			t.Errorf("eval_publishers names %s, which it reads from no key file", v)
		}
		byFile[file] = pub()
		quoted, _ := json.Marshal(byFile[file])
		return string(quoted)
	})
	trust, err := block.ParseTrust([]byte("publishers: " + doc))
	if err != nil {
		t.Fatalf("eval_publishers: %v", err)
	}
	signer := regexp.MustCompile(`--sign-key "\$KEYS/([\w.-]+)\.key"`).FindStringSubmatch(body("source_publish"))
	if signer == nil {
		t.Fatal("source_publish signs with no key under $KEYS")
	}
	judges := func(file string, k block.Kind) bool {
		return slices.ContainsFunc(trust.Publishers, func(p block.Publisher) bool { return p.Key != "" && p.Key == byFile[file] && p.Judges(k) })
	}
	if !judges(signer[1]+".pub", block.KindSource) {
		t.Errorf("no publisher trusts %s.pub, the key source_publish signs with, for kind source: %+v", signer[1], trust.Publishers)
	}
	if !judges("upstream.pub", block.KindInterface) || !judges("upstream.pub", block.KindAdapter) ||
		!slices.ContainsFunc(trust.Publishers, func(p block.Publisher) bool {
			return p.Key == byFile["upstream.pub"] && p.AttestsFor(block.KindAdapter)
		}) {
		t.Errorf("the upstream key no longer publishes interfaces and adapters and attests adapters: %+v", trust.Publishers)
	}
	if !strings.Contains(body("trust"), `--set-json "blocks.publishers=$(eval_publishers)"`) {
		t.Error("trust does not hand the installation eval_publishers as blocks.publishers")
	}
	if !strings.Contains(src, "\neventually 100 acme_labs_listed || fail") ||
		!strings.Contains(body("acme_labs_listed"), `/api/fleet/installations?installation=acme-labs`) {
		t.Error("the setup does not assert that the fleet lists the child installation acme-labs")
	}
}

// agentEvalLateHelpers is what the subagent modes of agent-eval.sh (begin,
// agent, end and grade) would find undefined: bash runs the script top to
// bottom, and those modes exit at the dispatch (the case line
// "begin | end | grade)") before it reads anything below it. Every function
// defined below the dispatch, and every variable assigned there at the top
// level, that the lines up to the dispatch's esac name (a function body
// before it or the modes themselves) is a problem; a name the sourced
// libraries define, the lines before the dispatch assign, or setup saves in
// $STATE is not. It only reads words, so a late name that a string or
// comment above the dispatch happens to hold also counts: sound, never
// precise. Run 10's begin and end called settle_shipped, carol_reject and
// $DESTRUCTIVE, defined below the dispatch: "command not found", which the
// person's steps read as a refusal.
func agentEvalLateHelpers(t *testing.T, script string, libs []string) []string {
	t.Helper()
	lines := strings.Split(script, "\n")
	dispatch, esac := -1, -1
	for i, l := range lines {
		if dispatch < 0 && strings.TrimSpace(l) == "begin | end | grade)" {
			dispatch = i
		}
		if dispatch >= 0 && l == "esac" {
			esac = i
			break
		}
	}
	if dispatch < 0 || esac < 0 {
		t.Fatal("agent-eval.sh has no begin | end | grade) dispatch closed by a top-level esac")
	}
	fnDef := regexp.MustCompile(`^\s*([A-Za-z_][A-Za-z0-9_]*)\(\)\s*\{`)
	topVar := regexp.MustCompile(`^([A-Z_][A-Z0-9_]*)=`)
	known := map[string]bool{}
	for _, lib := range libs {
		for _, l := range strings.Split(lib, "\n") {
			if m := fnDef.FindStringSubmatch(l); m != nil {
				known[m[1]] = true
			} else if m := topVar.FindStringSubmatch(l); m != nil {
				known[m[1]] = true
			}
		}
	}
	early := strings.Join(lines[:esac+1], "\n")
	for _, l := range lines[:dispatch] {
		if m := fnDef.FindStringSubmatch(l); m != nil {
			known[m[1]] = true
		}
	}
	if m := regexp.MustCompile(`for v in ((?:[^;]|\\\n)*); do\s*\n\s*printf '%s=%q\\n' "\$v"`).FindStringSubmatch(script); m != nil {
		for _, v := range strings.Fields(strings.ReplaceAll(m[1], `\`, " ")) {
			known[v] = true
		}
	} else {
		t.Fatal("agent-eval.sh saves no variables to $STATE the check can read")
	}
	var code []string // the early lines, comments dropped
	for _, l := range lines[:esac+1] {
		if strings.HasPrefix(strings.TrimSpace(l), "#") {
			continue
		}
		if i := strings.Index(l, " # "); i >= 0 {
			l = l[:i]
		}
		code = append(code, l)
	}
	body := strings.Join(code, "\n")
	var problems []string
	seen := map[string]bool{}
	for i, l := range lines[dispatch+1:] {
		var name string
		var use *regexp.Regexp
		if m := fnDef.FindStringSubmatch(l); m != nil {
			name, use = m[1], regexp.MustCompile(`(^|[^A-Za-z0-9_$-])`+m[1]+`($|[^A-Za-z0-9_-])`)
		} else if m := topVar.FindStringSubmatch(l); m != nil && !regexp.MustCompile(`(?m)\b`+m[1]+`=`).MatchString(early) {
			name, use = m[1], regexp.MustCompile(`\$\{?`+m[1]+`\b`)
		} else {
			continue
		}
		if known[name] || seen[name] {
			continue
		}
		seen[name] = true
		if use.MatchString(body) {
			problems = append(problems, fmt.Sprintf("%s, defined at agent-eval.sh:%d below the begin | end | grade dispatch (line %d), is used above it",
				name, dispatch+i+2, dispatch+1))
		}
	}
	return problems
}

func agentEvalLibs(t *testing.T) []string {
	var libs []string
	for _, f := range []string{"lib.sh", "delivery-lib.sh", "idp-catalog-lib.sh", "agent-lib.sh", "member-request-lib.sh"} {
		libs = append(libs, readRepoFile(t, "tests", "acceptance", "kind", f))
	}
	return libs
}

// TestAgentEvalHelpersDefinedBeforeTheDispatch: every function and variable
// the subagent modes of agent-eval.sh use is defined before they exit
// (agentEvalLateHelpers).
func TestAgentEvalHelpersDefinedBeforeTheDispatch(t *testing.T) {
	for _, p := range agentEvalLateHelpers(t, readRepoFile(t, "tests", "acceptance", "kind", "agent-eval.sh"), agentEvalLibs(t)) {
		t.Error(p)
	}
}

// TestAgentEvalLateHelpersCatchesRun10: the check fails run 10's layout,
// where carol_reject and $DESTRUCTIVE were defined below the dispatch.
func TestAgentEvalLateHelpersCatchesRun10(t *testing.T) {
	script := readRepoFile(t, "tests", "acceptance", "kind", "agent-eval.sh")
	move := func(script, start, end string) string {
		i := strings.Index(script, start)
		if i < 0 {
			t.Fatalf("agent-eval.sh holds no %q", start)
		}
		j := i + strings.Index(script[i:], end) + len(end)
		blk := script[i:j]
		script = script[:i] + script[j:]
		k := strings.Index(script, "\nsection \"STEP 1 (install)")
		return script[:k] + "\n" + blk + script[k:]
	}
	run10 := move(script, "carol_reject() {", "\n}\n")
	run10 = move(run10, "DESTRUCTIVE='", "\n")
	got := strings.Join(agentEvalLateHelpers(t, run10, agentEvalLibs(t)), "\n")
	for _, want := range []string{"carol_reject, defined at", "DESTRUCTIVE, defined at"} {
		if !strings.Contains(got, want) {
			t.Errorf("run 10's layout passes for %s: %q", strings.TrimSuffix(want, ", defined at"), got)
		}
	}
}
