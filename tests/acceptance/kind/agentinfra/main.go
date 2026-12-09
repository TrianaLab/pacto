// Command agentinfra is the grader of the agent-only kind e2e
// (tests/acceptance/kind/agent-infra.sh). The agent's every step goes through
// agentmcp, connected to the dashboard's /mcp with the agent's own token and
// nothing else; the grader reads the cluster for grading through kubectlJSON
// alone, with the admin kubeconfig and never the agent's token.
//
// A step that needs a person (create the reviewed draft, approve the promote
// or the provision) is asked of the shell through files in -handshake: the
// grader writes the request (DRAFT, OP, PROVISION, SHRINK) and waits for the
// shell's answer (ACCEPTED, APPROVED, PROVISIONED, SHRUNK).
//
// "Cluster unchanged" is a typed inventory diff: the Crossplane kinds served
// with the categories composite, managed and claim (found once; only composite
// must be non-empty), every object of those kinds plus each XR's composed
// objects, as (apiVersion, kind, namespace, name) to generation and spec
// digest.
//
// It prints the UX table, writes the metrics (every call, its answer size and
// cap), appends the table to $GITHUB_STEP_SUMMARY when set and exits non-zero
// when a case failed or a capped read went over its budget, after the table.
package main

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"os/exec"
	"os/signal"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/trianalab/pacto/v4/tests/acceptance/agentmcp"
)

// The outcomes a case ends with.
const (
	outcomeOK     = "ok"
	outcomeFailed = "failed"
)

// config is the flags.
type config struct {
	mcp, tokenFile, budgets, phase, namespace, stage, registry, metrics string
	onBehalfOf, handshake, goldenPath, deployable, contract, xr         string
	conformance, fixtures, render, idpNamespace, adapter                string
	shrinkContract, personB, wrap                                       string
	adapterInterval, fluxInterval, promoterInterval                     time.Duration
}

// caseResult is one row of the table.
type caseResult struct {
	Name, Outcome, Code string
	Unchanged           bool
	Calls               []agentmcp.Call
	// Skipped are the layers the cluster cannot reach, each with why.
	Skipped []string
	Err     error
}

func main() {
	var c config
	flag.StringVar(&c.mcp, "mcp", "", "The dashboard's /mcp URL")
	flag.StringVar(&c.tokenFile, "token-file", "", "The file holding the agent's ServiceAccount token")
	flag.StringVar(&c.budgets, "budgets", "pkg/fleet/budgets.json", "The committed budget table")
	flag.StringVar(&c.phase, "phase", "", "The phase to run: happy, destructive, bypass, refusals or wrap")
	flag.StringVar(&c.namespace, "namespace", "team-a", "The team namespace the Stage lives in")
	flag.StringVar(&c.stage, "stage", "invoices-staging", "The Stage the agent promotes on")
	flag.StringVar(&c.registry, "registry", "", "The organization's registry, host/path")
	flag.StringVar(&c.metrics, "metrics", "", "Where the metrics JSON is written")
	flag.StringVar(&c.onBehalfOf, "on-behalf-of", "", "The person the agent acts for")
	flag.StringVar(&c.handshake, "handshake", "", "The directory the grader and the shell exchange the person steps through")
	flag.StringVar(&c.goldenPath, "golden-path", "", "The golden path the agent creates invoices from, oci://repo:version@digest")
	flag.StringVar(&c.deployable, "deployable", "", "The digest of the deploy artifact CI published for invoices")
	flag.StringVar(&c.contract, "contract", "", "The contract reference that deploy artifact runs")
	flag.StringVar(&c.xr, "xr", "postgresqls.catalog.pacto.trianalab.io", "The XR resource when the plan names no kind yet: the postgresql interface's composite, whatever adapter its offering binds")
	flag.StringVar(&c.conformance, "conformance", "pkg/block/testdata/conformance.yaml", "The cross-layer conformance table the refusal battery runs")
	flag.StringVar(&c.fixtures, "fixtures", "", "The folder the battery's fixtures were rendered into and published from (published.json)")
	flag.StringVar(&c.render, "render", "", "Render the battery's fixtures into this folder and exit")
	flag.StringVar(&c.idpNamespace, "idp-namespace", "pacto-operator-system", "The namespace of the Crossplane adapter")
	flag.StringVar(&c.adapter, "adapter", "pacto-operator-crossplane-adapter", "The Crossplane adapter's Deployment, whose <name>-state ConfigMap holds its place on the intent stream")
	flag.DurationVar(&c.adapterInterval, "adapter-interval", 30*time.Second, "The Crossplane adapter's --interval")
	flag.DurationVar(&c.fluxInterval, "flux-interval", time.Minute, "The OCIRepository interval")
	flag.DurationVar(&c.promoterInterval, "promoter-interval", time.Minute, "The promoter's resync: the destructive case waits two of them")
	flag.StringVar(&c.shrinkContract, "shrink-contract", "", "The contract of the invoices revision that shrinks its database")
	flag.StringVar(&c.personB, "person-b", "", "The person who approves: the bypass dials one session under that name")
	flag.StringVar(&c.wrap, "wrap", "", "The wrap phase's input the harness wrote (wrap.json): the draft offerings, storefront and its cases")
	flag.Parse()
	if c.render != "" {
		b, err := planBattery(c.conformance)
		if err == nil {
			err = render(b, c.conformance, c.render)
		}
		if err != nil {
			fmt.Fprintln(os.Stderr, "agentinfra:", err)
			os.Exit(1)
		}
		return
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
	defer stop()
	results, err := run(ctx, c)
	printTable(os.Stdout, results)
	if err == nil {
		err = summary(results)
	}
	if err == nil && c.metrics != "" {
		err = writeMetrics(c.metrics, results)
	}
	if err == nil {
		err = runFailed(results)
	}
	if err != nil {
		fmt.Fprintln(os.Stderr, "agentinfra:", err)
		os.Exit(1)
	}
}

// run runs the phase c names.
func run(ctx context.Context, c config) ([]caseResult, error) {
	switch c.phase {
	case "happy":
		return []caseResult{happy(ctx, c)}, nil
	case "refusals", "destructive", "bypass", phaseWrap:
		h, err := dialAgent(ctx, c)
		if err != nil {
			return nil, err
		}
		defer func() { _ = h.s.Close() }()
		switch c.phase {
		case "destructive":
			return []caseResult{h.destructive(ctx)}, nil
		case "bypass":
			return []caseResult{h.bypass(ctx)}, nil
		case phaseWrap:
			return h.wrap(ctx), nil
		}
		return h.battery(ctx)
	}
	return nil, fmt.Errorf("unknown phase %q: the grader runs happy, destructive, bypass, refusals and wrap", c.phase)
}

// kubectl runs kubectl for the grader; tests replace it.
var kubectl = kubectlJSON

// kubectlJSON runs kubectl with args and the admin kubeconfig and returns its
// output (JSON when args ask for it). It is the grader's only process.
func kubectlJSON(ctx context.Context, args ...string) ([]byte, error) {
	var stderr strings.Builder
	cmd := exec.CommandContext(ctx, "kubectl", args...)
	cmd.Stderr = &stderr
	out, err := cmd.Output()
	if err != nil {
		return nil, fmt.Errorf("kubectl %s: %w: %s", strings.Join(args, " "), err, strings.TrimSpace(stderr.String()))
	}
	return out, nil
}

// inventoryCategories are the Crossplane categories the inventory lists.
var inventoryCategories = []string{"composite", "managed", "claim"}

// inventoryKinds are the resources (name.group) the cluster serves with an
// inventory category, read once from kubectl api-resources -o wide. A
// cluster with no composite kind, or a call that fails, is an error; no
// claim or managed kind is fine (Crossplane v2 XRs with no provider).
func inventoryKinds(ctx context.Context) ([]string, error) {
	out, err := kubectl(ctx, "api-resources", "-o", "wide")
	if err != nil {
		return nil, err
	}
	lines := strings.Split(strings.TrimRight(string(out), "\n"), "\n")
	header := lines[0]
	api, namespaced, cat := strings.Index(header, "APIVERSION"), strings.Index(header, "NAMESPACED"), strings.Index(header, "CATEGORIES")
	if api < 0 || namespaced < api || cat < 0 {
		return nil, fmt.Errorf("kubectl api-resources -o wide printed no APIVERSION, NAMESPACED or CATEGORIES column: %q", header)
	}
	var kinds []string
	composite := false
	for _, l := range lines[1:] {
		if len(l) <= cat {
			continue
		}
		cats := strings.Split(strings.TrimSpace(l[cat:]), ",")
		if !slices.ContainsFunc(cats, func(c string) bool { return slices.Contains(inventoryCategories, c) }) {
			continue
		}
		composite = composite || slices.Contains(cats, "composite")
		resource := strings.Fields(l)[0]
		if group, _, ok := strings.Cut(strings.TrimSpace(l[api:namespaced]), "/"); ok {
			resource += "." + group
		}
		kinds = append(kinds, resource)
	}
	if !composite {
		return nil, errors.New("the cluster serves no composite kind: no XRD is served, so no inventory can say the cluster is unchanged")
	}
	return kinds, nil
}

// object is what the inventory reads of an object.
type object struct {
	APIVersion string `json:"apiVersion"`
	Kind       string `json:"kind"`
	Metadata   struct {
		Name       string `json:"name"`
		Namespace  string `json:"namespace"`
		Generation int64  `json:"generation"`
	} `json:"metadata"`
	Spec any `json:"spec"`
}

func (o object) key() string {
	return strings.Join([]string{o.APIVersion, o.Kind, o.Metadata.Namespace, o.Metadata.Name}, "/")
}

func (o object) value() string {
	spec, _ := json.Marshal(o.Spec) //nolint:errchkjson // decoded JSON always marshals; map keys come out sorted
	return fmt.Sprintf("%d:%x", o.Metadata.Generation, sha256.Sum256(spec))
}

// ref is one composed object an XR names.
type ref struct {
	APIVersion string `json:"apiVersion"`
	Kind       string `json:"kind"`
	Name       string `json:"name"`
	Namespace  string `json:"namespace"`
}

// refsOf are the composed objects raw (an XR) names, in its namespace when
// the reference names none.
func refsOf(raw json.RawMessage, ns string) []ref {
	var x struct {
		Spec struct {
			Crossplane struct {
				ResourceRefs []ref `json:"resourceRefs"`
			} `json:"crossplane"`
		} `json:"spec"`
	}
	_ = json.Unmarshal(raw, &x)
	refs := x.Spec.Crossplane.ResourceRefs
	for i := range refs {
		if refs[i].Namespace == "" {
			refs[i].Namespace = ns
		}
	}
	return refs
}

// composed are the inventory keys of the objects raw (an XR in ns) names.
func composed(raw json.RawMessage, ns string) []string {
	var keys []string
	for _, r := range refsOf(raw, ns) {
		keys = append(keys, strings.Join([]string{r.APIVersion, r.Kind, r.Namespace, r.Name}, "/"))
	}
	return keys
}

// inventory lists every object of kinds across namespaces, plus the
// objects each one names in spec.crossplane.resourceRefs, keyed by
// apiVersion/kind/namespace/name, valued generation:sha256(spec). A list
// error fails it; a composed object that is gone is left out.
func inventory(ctx context.Context, kinds []string) (map[string]string, error) {
	out, err := kubectl(ctx, "get", strings.Join(kinds, ","), "-A", "-o", "json")
	if err != nil {
		return nil, err
	}
	var l struct {
		Items []json.RawMessage `json:"items"`
	}
	if err := json.Unmarshal(out, &l); err != nil {
		return nil, fmt.Errorf("listing %s: %w", strings.Join(kinds, ","), err)
	}
	inv := map[string]string{}
	for _, raw := range l.Items {
		var o object
		if err := json.Unmarshal(raw, &o); err != nil {
			return nil, err
		}
		inv[o.key()] = o.value()
		for _, r := range refsOf(raw, o.Metadata.Namespace) {
			if err := addComposed(ctx, inv, r); err != nil {
				return nil, err
			}
		}
	}
	return inv, nil
}

// addComposed adds the composed object r to inv, unless it is gone.
func addComposed(ctx context.Context, inv map[string]string, r ref) error {
	resource := r.Kind
	if group, version, ok := strings.Cut(r.APIVersion, "/"); ok {
		resource = r.Kind + "." + version + "." + group
	}
	out, err := kubectl(ctx, "get", resource, r.Name, "-n", r.Namespace, "-o", "json")
	switch {
	case err != nil && strings.Contains(err.Error(), "NotFound"):
		return nil
	case err != nil:
		return err
	}
	var o object
	if err := json.Unmarshal(out, &o); err != nil {
		return err
	}
	inv[o.key()] = o.value()
	return nil
}

// diff are the keys whose value differs between before and after, or that
// only one holds, sorted.
func diff(before, after map[string]string) []string {
	var keys []string
	for k, v := range before {
		if after[k] != v {
			keys = append(keys, k)
		}
	}
	for k := range after {
		if _, ok := before[k]; !ok {
			keys = append(keys, k)
		}
	}
	slices.Sort(keys)
	return keys
}

// printTable writes the UX lines of results.
func printTable(w io.Writer, results []caseResult) {
	for _, r := range results {
		var line string
		switch {
		case r.Outcome == outcomeOK:
			line = fmt.Sprintf("  %-8s %s   calls %d  max answer %.1f KiB", r.Outcome, r.Name, len(r.Calls), float64(maxBytes(r.Calls))/1024)
		case r.Unchanged:
			line = fmt.Sprintf("  %-8s %-37s %-23s cluster unchanged", r.Outcome, r.Name, r.Code)
		default:
			line = fmt.Sprintf("  %-8s %-37s %-23s %v", r.Outcome, r.Name, r.Code, r.Err)
		}
		_, _ = fmt.Fprintln(w, strings.TrimRight(line, " "))
	}
}

func maxBytes(calls []agentmcp.Call) int {
	m := 0
	for _, c := range calls {
		m = max(m, c.Bytes)
	}
	return m
}

// metricRow is one case in agent-infra-metrics.json, the file the evaluation
// (#625) reads. CI keeps it per scenario as metrics/agent-infra.json and
// metrics/agent-infra-refusals.json (scripts/ci/kind-scenario.sh), uploaded
// as kind-agent-infra-metrics and kind-agent-infra-refusals-metrics.
type metricRow struct {
	Case    string          `json:"case"`
	Outcome string          `json:"outcome"`
	Code    string          `json:"code,omitempty"`
	Calls   []agentmcp.Call `json:"calls"`
	Skipped []string        `json:"skipped,omitempty"`
}

// writeMetrics writes one row per case to path.
func writeMetrics(path string, results []caseResult) error {
	rows := make([]metricRow, 0, len(results))
	for _, r := range results {
		rows = append(rows, metricRow{Case: r.Name, Outcome: r.Outcome, Code: r.Code, Calls: r.Calls, Skipped: r.Skipped})
	}
	raw, err := json.MarshalIndent(rows, "", "  ")
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o750); err != nil {
		return err
	}
	return os.WriteFile(path, append(raw, '\n'), 0o600)
}

// summary appends the table to $GITHUB_STEP_SUMMARY when it is set.
func summary(results []caseResult) error {
	path := os.Getenv("GITHUB_STEP_SUMMARY")
	if path == "" {
		return nil
	}
	var b strings.Builder
	b.WriteString("### e2e-agent-infra\n\n```text\n")
	printTable(&b, results)
	b.WriteString("```\n")
	f, err := os.OpenFile(path, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o600) //nolint:gosec // the runner names the file
	if err != nil {
		return err
	}
	_, err = f.WriteString(b.String())
	return errors.Join(err, f.Close())
}

// runFailed fails the run when a case failed or a capped read went over its
// budget.
func runFailed(results []caseResult) error {
	var errs []error
	for _, r := range results {
		if r.Outcome == outcomeFailed {
			errs = append(errs, fmt.Errorf("%s: %w", r.Name, r.Err))
		}
		for _, c := range r.Calls {
			if c.Over {
				errs = append(errs, fmt.Errorf("%s: %s answered %d bytes, over its budget of %d", r.Name, c.Tool, c.Bytes, c.Budget))
			}
		}
	}
	return errors.Join(errs...)
}
