package cli

import (
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"testing"

	"github.com/trianalab/pacto/v5/pkg/recipe"
)

// alwaysFree is the one allowlist of what the free oracle recipe may
// create, by OCI CLI command, read on 2026-12-31 from
// https://docs.oracle.com/en-us/iaas/Content/FreeTier/freetier_topic-Always_Free_Resources.htm
// (one VM.Standard.A1.Flex up to 2 OCPUs and 12 GB, 200 GB of block
// storage, 20 GB of Object Storage, two VCNs, one Network Load Balancer;
// "Bastion is free for both free and paid accounts"). VCN gateways, route
// tables and security lists, IAM, compartment quotas and budgets carry no
// charge. The value is how the recipe's tear down removes it: delete or
// terminate, kept (a free guardrail that outlives the installation) or
// parent (it goes with the resource it belongs to).
var alwaysFree = map[string]string{
	"compute instance launch":                "terminate",
	"network vcn create":                     "delete",
	"network internet-gateway create":        "delete",
	"network route-table create":             "delete",
	"network security-list create":           "delete",
	"network subnet create":                  "delete",
	"nlb network-load-balancer create":       "delete",
	"bastion bastion create":                 "delete",
	"bastion session create-port-forwarding": "parent",
	"os bucket create":                       "delete",
	"iam dynamic-group create":               "delete",
	"iam policy create":                      "delete",
	"limits quota create":                    "kept",
	"budgets budget budget create":           "kept",
	"budgets budget alert-rule create":       "kept",
}

// The Always Free totals the allowlist allows, the same page.
const freeA1OCPUs, freeA1GB, freeBlockGB, freeNLBs = 2, 12, 200, 1

// createRE is an OCI CLI command that creates something.
var createRE = regexp.MustCompile(`\boci((?: [a-z][-a-z]*){2,3}?) (create\S*|launch)\b`)

// createKey is the allowlist key of a createRE match: the command without oci.
func createKey(m []string) string { return strings.TrimSpace(m[1]) + " " + m[2] }

// oraclePaths are the oracle plans of every path: no domain, a domain and
// keyless CI.
func oraclePaths(t *testing.T) []recipe.Plan {
	return []recipe.Plan{oraclePlan(t, nil), oraclePlan(t, map[string]string{"domain": "pacto.example.com"}), oraclePlan(t, oidcInputs)}
}

// TestOracleRecipeStaysFree (W14-COST-3): every command any path of the
// oracle recipe creates something with is on the Always Free allowlist,
// the tear down creates nothing, the one shape is the A1 one at the free
// size, the boot volumes fit the free block storage, no reserved address
// is asked for and the guard's own totals are the allowlist's.
func TestOracleRecipeStaysFree(t *testing.T) {
	boot := 0
	for _, p := range oraclePaths(t) {
		all := ""
		for _, s := range p.Steps {
			all += s.Command + "\n"
		}
		checkStaysFree(t, all)
		for _, b := range regexp.MustCompile(`--(?:boot-volume-size-in-gbs|size-in-gbs) (\d+)`).FindAllStringSubmatch(all, -1) {
			n, _ := strconv.Atoi(b[1])
			boot = max(boot, n)
		}
	}
	if boot == 0 || boot > freeBlockGB {
		t.Errorf("the boot volume is %d GB, the free block storage %d", boot, freeBlockGB)
	}
	if m := createRE.FindString(oracleTeardown(t)); m != "" {
		t.Errorf("the tear down creates: %s", m)
	}
	guard := oracleGuard(t)
	want := "FREE_A1_OCPUS=" + strconv.Itoa(freeA1OCPUs) + " FREE_A1_GB=" + strconv.Itoa(freeA1GB) +
		" FREE_BLOCK_GB=" + strconv.Itoa(freeBlockGB) + " FREE_NLBS=" + strconv.Itoa(freeNLBs)
	if !strings.Contains(guard, want) || !strings.Contains(guard, "freetier_topic-Always_Free_Resources.htm") {
		t.Errorf("the guard's totals are not the allowlist's (%s) with its source page", want)
	}
}

// checkStaysFree checks one path's commands against the allowlist and the
// free shape.
func checkStaysFree(t *testing.T, all string) {
	t.Helper()
	for _, m := range createRE.FindAllStringSubmatch(all, -1) {
		if _, ok := alwaysFree[createKey(m)]; !ok {
			t.Errorf("the oracle recipe runs %q, which is not on the Always Free allowlist", m[0])
		}
	}
	for _, shape := range regexp.MustCompile(`--shape \S+`).FindAllString(all, -1) {
		if shape != "--shape VM.Standard.A1.Flex" {
			t.Errorf("a shape outside Always Free: %s", shape)
		}
	}
	for _, cfg := range regexp.MustCompile(`--shape-config '\{"ocpus":(\d+),"memoryInGBs":(\d+)\}'`).FindAllStringSubmatch(all, -1) {
		if o, _ := strconv.Atoi(cfg[1]); o > freeA1OCPUs {
			t.Errorf("%s asks for more than %d OCPUs", cfg[0], freeA1OCPUs)
		}
		if g, _ := strconv.Atoi(cfg[2]); g > freeA1GB {
			t.Errorf("%s asks for more than %d GB", cfg[0], freeA1GB)
		}
	}
	if n := strings.Count(all, "instance launch"); n != 1 || !strings.Contains(all, "--shape-config '{") {
		t.Errorf("%d launches, want 1 with a shape config", n)
	}
	for _, bad := range []string{"--reserved-ips", "RESERVED", "customer-secret-key", "api-key", "oci setup config", "oci lb ", "VM.Standard.E"} {
		if strings.Contains(all, bad) {
			t.Errorf("the oracle recipe holds %q", bad)
		}
	}
	if n := strings.Count(all, "--is-private false"); n > freeNLBs {
		t.Errorf("%d public load balancers, Always Free gives %d", n, freeNLBs)
	}
}

// TestOracleEveryCreateRunsTheGuardFirst (W14-COST-1, W14-COST-4): in
// every step of every path, each command that creates something runs after
// the free-tier guard (free_tier, which checks the home region and the free
// totals left) and after a lookup of what it would create, so a resumed step
// takes what an earlier run made instead of making a second one. A
// session goes with its bastion, so only its lookup is asked for, and a
// VCN's own parts follow the VCN the step made.
func TestOracleEveryCreateRunsTheGuardFirst(t *testing.T) {
	for _, p := range oraclePaths(t) {
		for _, s := range p.Steps {
			for _, at := range createRE.FindAllStringSubmatchIndex(s.Command, -1) {
				before, noun := s.Command[:at[0]], strings.TrimSpace(s.Command[at[2]:at[3]])
				m := []string{"", s.Command[at[2]:at[3]], s.Command[at[4]:at[5]]}
				cmd := "oci " + createKey(m)
				if alwaysFree[createKey(m)] != "parent" && !regexp.MustCompile(`(?m)^\s*free_tier \d+ \d+ \d+ \d+$`).MatchString(before) {
					t.Errorf("step %d runs %q before the free-tier guard", s.N, cmd)
				}
				looked := regexp.MustCompile(`oci ` + noun + ` (list|get)\b`).MatchString(before)
				if !looked && !(strings.HasPrefix(noun, "network ") && strings.Contains(before, "oci network vcn create")) {
					t.Errorf("step %d runs %q without first looking for the one an earlier run made", s.N, cmd)
				}
			}
		}
	}
}

// oracleGuard is the free-tier guard the preflight step writes.
func oracleGuard(t *testing.T) string {
	t.Helper()
	for _, s := range oraclePlan(t, nil).Steps {
		if _, body, ok := strings.Cut(s.Command, `cat > "$S/free-tier" <<'EOF'`+"\n"); ok {
			body, _, _ = strings.Cut(body, "\nEOF")
			return body + "\n"
		}
	}
	t.Fatal("no step writes the free-tier guard")
	return ""
}

// fakeOCI answers the reads the guard makes from FAKE_* variables and fails
// on any other call, so the guard is proven to create nothing.
const fakeOCI = `#!/usr/bin/env bash
case "$1 $2 $3" in
"iam region-subscription list") printf %s "$FAKE_HOME" ;;
"iam compartment get") printf ocid1.tenancy.oc1..aaaa ;;
"search resource structured-search") printf %s "$FAKE_IDS" ;;
"compute instance get") printf %s "$FAKE_A1" ;;
"bv boot-volume get") printf %s "$FAKE_DISK" ;;
*) echo "the guard called oci $*" >&2; exit 9 ;;
esac
`

// TestOracleFreeTierGuardRefuses (W14-COST-1, W14-COST-4): against a fake
// OCI CLI, the guard refuses with exit 78 and a code naming the limit a
// region that is not the home region, A1 VMs past the free total, block
// storage past 200 GB and a second Network Load Balancer, and lets through
// a step whose additions fit, the recipe's own VM counted.
func TestOracleFreeTierGuardRefuses(t *testing.T) {
	dir := t.TempDir()
	guard := filepath.Join(dir, "free-tier")
	if err := os.WriteFile(guard, []byte(oracleGuard(t)), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "oci"), []byte(fakeOCI), 0o700); err != nil { //nolint:gosec // a test fake on PATH
		t.Fatal(err)
	}
	home := k3sInputs["region"]
	for name, c := range map[string]struct {
		adds, home, ids, a1, disk, code string
	}{
		"not the home region": {"2 12 50 0", "us-ashburn-1", "", "", "", "FreeTierNotHomeRegion"},
		"A1 already used":     {"2 12 50 0", home, "ocid1.instance.oc1..x", "a1 1 6", "", "FreeTierA1InUse"},
		"block storage full":  {"2 12 50 0", home, "ocid1.bootvolume.oc1..a ocid1.bootvolume.oc1..b", "", "disk 100", "FreeTierBlockStorage"},
		"a second NLB":        {"0 0 0 1", home, "ocid1.networkloadbalancer.oc1..x", "", "", "FreeTierNLBInUse"},
		"a clean tenancy":     {"2 12 50 1", home, "", "", "", ""},
		"the recipe's own VM": {"0 0 0 0", home, "ocid1.instance.oc1..x ocid1.bootvolume.oc1..b", "a1 2 12", "disk 50", ""},
	} {
		cmd := exec.CommandContext(t.Context(), "bash", "-euo", "pipefail", "-c", `. "$1"; free_tier `+c.adds, "_", guard)
		cmd.Env = append(os.Environ(), "PATH="+dir+string(os.PathListSeparator)+os.Getenv("PATH"),
			"FAKE_HOME="+c.home, "FAKE_IDS="+c.ids, "FAKE_A1="+c.a1, "FAKE_DISK="+c.disk)
		out, err := cmd.CombinedOutput()
		code := 0
		if ee, ok := err.(*exec.ExitError); ok {
			code = ee.ExitCode()
		} else if err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		switch {
		case c.code == "" && code != 0:
			t.Errorf("%s: refused (%d): %s", name, code, out)
		case c.code != "" && (code != 78 || !strings.Contains(string(out), c.code+":")):
			t.Errorf("%s: exit %d, want 78 with %s: %s", name, code, c.code, out)
		}
	}
}

// TestOracleGuardrailsMatchTheTenancyPolicy (W14-COST-2): unless the
// tenancy already carries guardrails, a step before the first resource sets
// the quota policy pacto-free-tier (the maintainer tenancy's statements,
// scoped to the compartment and to the home region, with Object Storage
// capped too), checks each quota name it sets with oci limits definition
// list first, and sets a budget with alert rules at 0.01 USD on actual and
// forecast spend; with existingGuardrails the step is dropped.
func TestOracleGuardrailsMatchTheTenancyPolicy(t *testing.T) {
	p := oraclePlan(t, nil)
	var g *recipe.Step
	for i, s := range p.Steps {
		if strings.Contains(s.Command, "oci limits quota create") {
			g = &p.Steps[i]
			break
		}
	}
	if g == nil {
		t.Fatal("no step sets the free-tier quota policy")
	}
	for _, s := range p.Steps {
		if s.N < g.N && createRE.MatchString(s.Command) {
			t.Errorf("step %d creates something before the guardrails (step %d)", s.N, g.N)
		}
	}
	for _, want := range []string{"--name pacto-free-tier", "zero compute-core quotas $in", "set compute-core quota standard-a1-core-count to 2 $in $at",
		"zero compute-memory quotas $in", "set compute-memory quota standard-a1-memory-count to 12 $in $at", "zero block-storage quotas $in",
		"set block-storage quota total-storage-gb to $((200 / ads)) $in $at", "zero object-storage quotas $in", "zero load-balancer quotas $in",
		"zero database quotas $in", "zero filesystem quotas $in", "at=\"where request.region = 'eu-frankfurt-1'\"",
		"oci limits definition list", "compute:standard-a1-core-count compute:standard-a1-memory-count block-storage:total-storage-gb",
		"oci budgets budget budget create", "--target-type COMPARTMENT", "for kind in ACTUAL FORECAST", "--threshold 0.01", "--threshold-type ABSOLUTE"} {
		if !strings.Contains(g.Command, want) {
			t.Errorf("the guardrails step misses %q", want)
		}
	}
	if strings.Index(g.Command, "oci limits definition list") > strings.Index(g.Command, "oci limits quota create") {
		t.Error("the quota names are checked after the quota policy is set")
	}
	if planHas(oraclePlan(t, map[string]string{"existingGuardrails": "pacto-free-tier"}), "oci limits quota create") {
		t.Error("existingGuardrails still sets a quota policy")
	}
}

// ruleRE is one TCP ingress rule of a security list: its source and first port.
var ruleRE = regexp.MustCompile(`\{\\?"source\\?":\\?"([^"\\]+)\\?",\\?"protocol\\?":\\?"6\\?",\\?"tcpOptions\\?":\{\\?"destinationPortRange\\?":\{\\?"min\\?":(\d+)`)

// TestOracleOnlyTheLoadBalancerIsPublic (W14-SCAN-4, W14-RECIPE-1): the
// Network Load Balancer is the only public entry. No security list rule
// opens a port to the internet but 443 and 80 on the public entry's own
// list; SSH is open only to the bastion's private address; the VM takes 80
// and 443 only from the load balancer's subnet; admin goes through OCI
// Bastion; no step asks a third party for this machine's address, and every
// state file a later step sources is written shell-quoted (%q).
func TestOracleOnlyTheLoadBalancerIsPublic(t *testing.T) {
	for _, p := range oraclePaths(t) {
		all := ""
		for _, s := range p.Steps {
			all += s.Command + "\n"
		}
		checkRulesStayBehindTheEntry(t, all)
		checkAdminAndState(t, all)
	}
	if p := oraclePlan(t, nil); !planHas(p, "oci nlb network-load-balancer create", `\"isPpv2Enabled\":true`, `\"isPreserveSource\":false`, "--is-private false") {
		t.Error("the default path's public entry is not the Network Load Balancer passing the caller in PROXY protocol v2")
	}
	if planHas(oraclePlan(t, map[string]string{"domain": "pacto.example.com"}), "network-load-balancer create") {
		t.Error("the domain path makes a public entry")
	}
}

// checkRulesStayBehindTheEntry: SSH only from the bastion, the internet
// only on 443 and 80 of the public entry's own list.
func checkRulesStayBehindTheEntry(t *testing.T, all string) {
	t.Helper()
	for _, m := range ruleRE.FindAllStringSubmatch(all, -1) {
		src, port := m[1], m[2]
		switch {
		case port == "22" && src != "$bip/32" && src != "$BIP/32":
			t.Errorf("SSH is open to %s, not the bastion's address", src)
		case src == "0.0.0.0/0" && port != "443" && port != "80":
			t.Errorf("port %s is open to the internet", port)
		case port != "22" && src != "0.0.0.0/0" && src != "10.0.1.0/24":
			t.Errorf("port %s is open to %s", port, src)
		}
	}
	checkInternetRulesSitInTheEntry(t, all)
}

// checkAdminAndState: admin goes through OCI Bastion, no step asks a third
// party for this machine's address and state files are written quoted.
func checkAdminAndState(t *testing.T, all string) {
	t.Helper()
	for _, bad := range []string{"api.ipify.org", "ifconfig", "icanhazip", "checkip"} {
		if strings.Contains(all, bad) {
			t.Errorf("a step asks %s for this machine's address", bad)
		}
	}
	if !strings.Contains(all, "oci bastion session create-port-forwarding") || !strings.Contains(all, "host.bastion.eu-frankfurt-1.oci.oraclecloud.com") {
		t.Error("admin does not go through OCI Bastion")
	}
	for _, w := range regexp.MustCompile(`printf '[^']*'[^>\n]*>>? "\$S/[a-z]+\.env"`).FindAllString(all, -1) {
		if strings.Contains(w, "=%s") || !strings.Contains(w, "=%q") {
			t.Errorf("a state file a step sources is written unquoted: %s", w)
		}
	}
}

// checkInternetRulesSitInTheEntry: every rule open to the internet is in
// the public entry's own security list.
func checkInternetRulesSitInTheEntry(t *testing.T, all string) {
	t.Helper()
	for i := 0; ; {
		j := strings.Index(all[i:], `\"source\":\"0.0.0.0/0\"`)
		if j < 0 {
			break
		}
		i += j + 1
		create := strings.LastIndex(all[:i], "oci network security-list create")
		if create < 0 || !strings.HasPrefix(all[create:], "oci network security-list create $c --display-name pacto-public") || strings.Contains(all[create:i], "--query") {
			t.Error("a rule open to the internet sits outside the public entry's own security list")
		}
	}
}
