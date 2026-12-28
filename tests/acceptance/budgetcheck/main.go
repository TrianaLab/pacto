// Command budgetcheck holds #452 decision 1's pactification budget (as
// amended on 2026-11-17) and decision 11's push prefixes in one place, so the
// local CI step and the kind day-one journey read the same rule:
//
//	budgetcheck contract FILE                    pacto.yaml has at most 2 non-blank lines
//	budgetcheck caller FILE                      the CI caller has at most 15
//	budgetcheck values [--allow KEY]...          the chart values a person set (helm get values -o json on stdin)
//	budgetcheck pushes --host H --prefixes JSON  every cluster-side registry write (zot's request log on stdin)
//
// Exit 0 within the budget, 1 over it, 2 on a usage or read error.
package main

import (
	"bufio"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"maps"
	"net"
	"os"
	"slices"
	"strings"

	"github.com/trianalab/pacto/v5/pkg/oci"
	"github.com/trianalab/pacto/v5/pkg/words"
)

const (
	maxContractLines = 2
	maxCallerLines   = 15
)

// errBudget marks a verdict over the budget (exit 1) apart from a read error (exit 2).
var errBudget = errors.New("budget exceeded")

// harnessKeys are the chart values that exist only because kind is neither the
// internet nor a release. Growing this list is a reviewed edit: TestHarnessAllowlistIsPinned.
var harnessKeys = map[string]string{
	"global.imageRegistry":                      "images come from the kind node, not a public registry",
	"image.repository":                          "the operator image built by this run",
	"image.tag":                                 "the operator image built by this run",
	"image.pullPolicy":                          "the image is loaded into the node, never pulled",
	"delivery.image.repository":                 "the promoter image built by this run",
	"delivery.image.tag":                        "the promoter image built by this run",
	"delivery.image.pullPolicy":                 "the image is loaded into the node, never pulled",
	"fullnameOverride":                          "fixed object names so diagnostics find the logs",
	"insecureRegistries":                        "the in-cluster registry speaks plain HTTP",
	"delivery.insecureRegistries":               "the in-cluster registry speaks plain HTTP",
	"delivery.publishers.trustedRoot":           "the private Sigstore that stands in for public-good Sigstore",
	"delivery.publishers.trustedRootNamespaces": "the namespaces that private Sigstore root is copied to, a Role each",
	"delivery.publishers.registry":              "the in-cluster registry stands in for ghcr.io, the only host besides registry.gitlab.com with a derived publisher rule",
	"delivery.promoter.poll":                    "time: a run cannot wait for the release default",
	"delivery.promoter.resync":                  "time: a run cannot wait for the release default",
}

// harnessValues are the harness keys accepted only with one value.
var harnessValues = map[string]string{"delivery.publishers.registry": "ghcr.io/acme"}

// optIn is the consent the amended decision 2 requires, each with its one
// accepted value. Any other value is configuration.
var optIn = map[string]string{"profile": "platform", "delivery.enabled": "true", "platform.flux.install": "true"}

// optInOrder is the order the verdict lists the opt-in in.
var optInOrder = []string{"profile", "delivery.enabled", "platform.flux.install"}

func main() { os.Exit(run(os.Args[1:], os.Stdin, os.Stdout)) }

func run(args []string, stdin io.Reader, stdout io.Writer) int {
	if len(args) == 0 {
		_, _ = fmt.Fprintln(stdout, "usage: budgetcheck contract|caller|values|pushes ...")
		return 2
	}
	switch args[0] {
	case "contract":
		return runFile(args[1:], "pacto.yaml", maxContractLines, stdout)
	case "caller":
		return runFile(args[1:], "the CI caller", maxCallerLines, stdout)
	case "values":
		return runValues(args[1:], stdin, stdout)
	case "pushes":
		return runPushes(args[1:], stdin, stdout)
	}
	_, _ = fmt.Fprintf(stdout, "unknown subcommand %q\n", args[0])
	return 2
}

// verdict prints out or err and returns the exit code.
func verdict(stdout io.Writer, out string, err error) int {
	switch {
	case err == nil:
		_, _ = fmt.Fprintln(stdout, out)
		return 0
	case errors.Is(err, errBudget):
		_, _ = fmt.Fprintln(stdout, err)
		return 1
	}
	_, _ = fmt.Fprintln(stdout, err)
	return 2
}

func runFile(args []string, name string, limit int, stdout io.Writer) int {
	if len(args) != 1 {
		_, _ = fmt.Fprintln(stdout, "usage: budgetcheck contract|caller FILE")
		return 2
	}
	out, err := checkFile(name, args[0], limit)
	return verdict(stdout, out, err)
}

// countLines counts the lines holding a non-space character.
func countLines(r io.Reader) (int, error) {
	n := 0
	s := bufio.NewScanner(r)
	for s.Scan() {
		if strings.TrimSpace(s.Text()) != "" {
			n++
		}
	}
	return n, s.Err()
}

func checkFile(name, path string, limit int) (string, error) {
	f, err := os.Open(path)
	if err != nil {
		return "", err
	}
	defer func() { _ = f.Close() }()
	n, err := countLines(f)
	if err != nil {
		return "", err
	}
	if n > limit {
		return "", fmt.Errorf("%w: %s has %s (max %d)", errBudget, name, words.Count(n, "line", "lines"), limit)
	}
	return fmt.Sprintf("budget: %s has %s (at most %d)", name, words.Count(n, "line", "lines"), limit), nil
}

// stringList is a repeatable flag.
type stringList []string

func (l *stringList) String() string     { return strings.Join(*l, ",") }
func (l *stringList) Set(v string) error { *l = append(*l, v); return nil }

func runValues(args []string, stdin io.Reader, stdout io.Writer) int {
	fs := flag.NewFlagSet("values", flag.ContinueOnError)
	fs.SetOutput(stdout)
	var allow stringList
	fs.Var(&allow, "allow", "a key that exists only because of this scenario's setup (repeatable)")
	if fs.Parse(args) != nil || fs.NArg() != 0 {
		return 2
	}
	var values map[string]any // helm prints null when a person set nothing
	if err := json.NewDecoder(stdin).Decode(&values); err != nil {
		return verdict(stdout, "", fmt.Errorf("read chart values: %w", err))
	}
	out, err := checkValues(values, allow)
	return verdict(stdout, out, err)
}

// flatten writes every leaf of v under prefix into out. Lists are one leaf.
func flatten(prefix string, v any, out map[string]any) {
	m, ok := v.(map[string]any)
	if !ok {
		out[prefix] = v
		return
	}
	for k, child := range m {
		if prefix != "" {
			k = prefix + "." + k
		}
		flatten(k, child, out)
	}
}

func checkValues(values map[string]any, allow []string) (string, error) {
	leaves := map[string]any{}
	flatten("", values, leaves)
	delivery := 0
	for _, k := range slices.Sorted(maps.Keys(leaves)) {
		v := fmt.Sprint(leaves[k])
		switch {
		case k == "registry":
			delivery++
		case slices.Contains(allow, k):
		case isHarness(k, v):
		case optIn[k] != "" && optIn[k] == v:
		default:
			return "", fmt.Errorf("%w: chart value %s (max: registry)", errBudget, k)
		}
	}
	out := fmt.Sprintf("budget: observation values 0, delivery values %d", delivery)
	if delivery > 0 {
		out += " (registry)"
	}
	var opted []string
	for _, k := range optInOrder {
		if _, ok := leaves[k]; ok {
			opted = append(opted, k+"="+optIn[k])
		}
	}
	if len(opted) > 0 {
		out += ", opt-in " + strings.Join(opted, " ")
	}
	for _, k := range allow {
		out += ", scenario harness: " + k
	}
	return out, nil
}

func isHarness(k, v string) bool {
	if _, ok := harnessKeys[k]; !ok {
		return false
	}
	want, pinned := harnessValues[k]
	return !pinned || want == v
}

// write is one 2xx name-bearing registry write from zot's request log.
type write struct{ Client, Method, Path, Repo, Ref string }

// loopback reports a write by the runner: kubectl port-forward reaches the pod over its loopback.
func (w write) loopback() bool { return w.Client == "127.0.0.1" || w.Client == "::1" }

// zotLine holds the fields of zot's "HTTP API" session log line (see main_test.go).
type zotLine struct {
	ClientIP   string `json:"clientIP"`
	Method     string `json:"method"`
	Path       string `json:"path"`
	StatusCode int    `json:"statusCode"`
}

func parseZot(r io.Reader) ([]write, error) {
	var writes []write
	requests := 0
	s := bufio.NewScanner(r)
	s.Buffer(make([]byte, 0, 64<<10), 4<<20)
	for s.Scan() {
		var l zotLine
		if json.Unmarshal(s.Bytes(), &l) != nil || l.Method == "" || l.Path == "" {
			continue
		}
		requests++
		if w, ok := nameBearingWrite(l); ok {
			writes = append(writes, w)
		}
	}
	if err := s.Err(); err != nil {
		return nil, err
	}
	if requests == 0 {
		return nil, errors.New("no registry request lines: the log level or format changed")
	}
	return writes, nil
}

// nameBearingWrite keeps a 2xx PUT or DELETE on /v2/<repo>/manifests/<ref>
// and a 2xx DELETE on /v2/<repo>/blobs/<digest>, the writes oci.PushScope guards.
func nameBearingWrite(l zotLine) (write, bool) {
	if l.StatusCode < 200 || l.StatusCode > 299 || (l.Method != "PUT" && l.Method != "DELETE") {
		return write{}, false
	}
	path, _, _ := strings.Cut(l.Path, "?")
	rest, ok := strings.CutPrefix(path, "/v2/")
	if !ok {
		return write{}, false
	}
	for _, kind := range []string{"manifests", "blobs"} {
		if kind == "blobs" && l.Method != "DELETE" {
			continue
		}
		i := strings.LastIndex(rest, "/"+kind+"/")
		if i <= 0 {
			continue
		}
		ref := rest[i+len(kind)+2:]
		if ref == "" || strings.Contains(ref, "/") {
			continue // blobs/uploads/<id> is an upload and names nothing
		}
		client := l.ClientIP
		if h, _, err := net.SplitHostPort(client); err == nil {
			client = h
		}
		return write{Client: client, Method: l.Method, Path: path, Repo: rest[:i], Ref: ref}, true
	}
	return write{}, false
}

// checkPushes sorts writes: the runner's (loopback, collected unchecked), the
// digest PUTs outside the prefixes the caller must prove are referrers, and
// the violations. Loopback and referrer entries name the repository as zot
// logged it, ready to fetch through the port-forward; a violation names the
// host-qualified repository the prefixes were compared with.
func checkPushes(writes []write, host string, prefixes []string) (loopback, referrers, errs []string) {
	scope := oci.NewPushScope("", prefixes...)
	for _, w := range writes {
		repo := w.Repo
		if host != "" {
			repo = host + "/" + w.Repo
		}
		switch {
		case w.loopback():
			loopback = append(loopback, w.Repo)
		case scope.Allows(repo):
		case w.Method == "PUT" && strings.Contains(w.Ref, ":"):
			referrers = append(referrers, w.Repo+"@"+w.Ref) // tags never contain ':'
		default:
			errs = append(errs, fmt.Sprintf("push outside prefixes: %s (%s %s from %s)", repo, w.Method, w.Path, w.Client))
		}
	}
	slices.Sort(loopback)
	slices.Sort(referrers)
	return slices.Compact(loopback), slices.Compact(referrers), errs
}

func runPushes(args []string, stdin io.Reader, stdout io.Writer) int {
	fs := flag.NewFlagSet("pushes", flag.ContinueOnError)
	fs.SetOutput(stdout)
	host := fs.String("host", "", "the registry host the cluster pushes to")
	rawPrefixes := fs.String("prefixes", "", "the advertised push prefixes, a JSON list of host/path")
	var prefixes []string
	if fs.Parse(args) != nil || fs.NArg() != 0 || *host == "" || json.Unmarshal([]byte(*rawPrefixes), &prefixes) != nil {
		_, _ = fmt.Fprintln(stdout, "usage: budgetcheck pushes --host HOST --prefixes JSON < registry.log")
		return 2
	}
	writes, err := parseZot(stdin)
	if err != nil {
		return verdict(stdout, "", err)
	}
	loopback, referrers, errs := checkPushes(writes, *host, prefixes)
	_, _ = fmt.Fprintf(stdout, "checked %d cluster-side writes\n", len(writes)-countLoopback(writes))
	for _, r := range loopback {
		_, _ = fmt.Fprintln(stdout, "loopback", r)
	}
	for _, r := range referrers {
		_, _ = fmt.Fprintln(stdout, "referrer?", r)
	}
	for _, e := range errs {
		_, _ = fmt.Fprintln(stdout, e)
	}
	if len(errs) > 0 {
		return 1
	}
	return 0
}

func countLoopback(writes []write) int {
	n := 0
	for _, w := range writes {
		if w.loopback() {
			n++
		}
	}
	return n
}
