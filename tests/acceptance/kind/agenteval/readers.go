package main

import (
	"bufio"
	"bytes"
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/google/go-containerregistry/pkg/authn"
	ocispec "github.com/opencontainers/image-spec/specs-go/v1"
	authorizationv1 "k8s.io/api/authorization/v1"
	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/client-go/dynamic"
	"k8s.io/client-go/kubernetes"
	"k8s.io/client-go/rest"
	"k8s.io/client-go/tools/clientcmd"
	"oras.land/oras-go/v2/content"
	"oras.land/oras-go/v2/registry/remote"

	"github.com/trianalab/pacto/v5/internal/evidenceoci"
	"github.com/trianalab/pacto/v5/pkg/block"
	"github.com/trianalab/pacto/v5/pkg/blockdraft"
	draftstore "github.com/trianalab/pacto/v5/pkg/blockdraft/registry"
	"github.com/trianalab/pacto/v5/pkg/contract"
	"github.com/trianalab/pacto/v5/pkg/delivery"
	"github.com/trianalab/pacto/v5/pkg/evidence"
	"github.com/trianalab/pacto/v5/pkg/evidenceingest"
	"github.com/trianalab/pacto/v5/pkg/ocireferrer"
	"github.com/trianalab/pacto/v5/pkg/refusal"
	"github.com/trianalab/pacto/v5/pkg/runrecord"
	rrregistry "github.com/trianalab/pacto/v5/pkg/runrecord/registry"
	"github.com/trianalab/pacto/v5/pkg/validation"
	"github.com/trianalab/pacto/v5/pkg/words"
	"github.com/trianalab/pacto/v5/tests/acceptance/agentmcp"
)

// ociEvidence reads the evidence records attached to a service revision in
// the registry (OCI referrers).
type ociEvidence struct{ insecure []string }

// provisioned says an accepted (signed at ingestion) evidence record
// attached to revision holds an observed ResourceProvisioned observation. A
// plan names the revision as Flux stamps it, repo:tag@digest; the evidence is
// about repo@digest, as the adapter signs it.
func (r ociEvidence) provisioned(ctx context.Context, revision string) (bool, error) {
	subj, err := evidenceoci.ParseSubject(evidenceingest.CanonicalContractRef(revision))
	if err != nil {
		return false, err
	}
	repo, err := ocireferrer.Open(subj.Path(), ocireferrer.Options{Insecure: r.insecure})
	if err != nil {
		return false, err
	}
	desc, err := repo.Resolve(ctx, subj.Digest)
	if err != nil {
		return false, err
	}
	found := false
	err = repo.Referrers(ctx, desc, evidenceoci.ArtifactType, func(refs []ocispec.Descriptor) error {
		for _, ref := range refs {
			ok, err := provisionedIn(ctx, repo, ref, subj, desc)
			if err != nil {
				return err
			}
			found = found || ok
		}
		return nil
	})
	return found, err
}

// provisionedIn reads one evidence referrer and says it holds an observed
// ResourceProvisioned observation.
func provisionedIn(ctx context.Context, repo *remote.Repository, ref ocispec.Descriptor, subj evidenceoci.Subject, desc ocispec.Descriptor) (bool, error) {
	manifest, err := content.FetchAll(ctx, repo, ref)
	if err != nil {
		return false, err
	}
	layer, err := evidenceoci.ValidateManifest(manifest, subj, desc)
	if err != nil {
		return false, err
	}
	payload, err := content.FetchAll(ctx, repo, layer)
	if err != nil {
		return false, err
	}
	rec, err := evidenceoci.DecodePayload(payload, subj)
	if err != nil {
		return false, err
	}
	return slices.ContainsFunc(rec.Envelope.EvidenceSet.Observations, func(o evidence.Observation) bool {
		return o.Kind == evidence.ResourceProvisioned && o.Outcome == evidence.Observed
	}), nil
}

// registryParams reads, as the grader, the closed parameter schema of the
// accepted offering a provision change pins and the values the service
// revision gives that configuration in the plan's environment, with the
// readers the planner and the block kernel use (contract.ClaimsOf,
// validation.EffectiveValues, block.FromBundle).
type registryParams struct {
	pull func(ctx context.Context, ref string) (*contract.Bundle, error)
}

func (p registryParams) parameters(ctx context.Context, op opView, ch delivery.ProvisionChange) (schema, values map[string]any, err error) {
	if ch.OfferingRepository == "" || ch.OfferingDigest == "" {
		return nil, nil, fmt.Errorf("the change pins no offering revision (%q@%q)", ch.OfferingRepository, ch.OfferingDigest)
	}
	off, err := p.pull(ctx, contract.TrimOCIScheme(ch.OfferingRepository)+"@"+ch.OfferingDigest)
	if err != nil {
		return nil, nil, fmt.Errorf("reading the offering: %w", err)
	}
	files, err := bundleFiles(off.FS)
	if err != nil {
		return nil, nil, err
	}
	b := block.FromBundle(block.Ref{}, off.Contract, files)
	switch {
	case b.ParamsUnread != "":
		return nil, nil, errors.New(b.ParamsUnread)
	case b.Params == nil:
		return nil, nil, errors.New("the offering declares no parameters")
	}
	plan := op.Status.Plan.Provision
	svc, err := p.pull(ctx, contract.TrimOCIScheme(plan.Revision))
	if err != nil {
		return nil, nil, fmt.Errorf("reading the revision %s: %w", plan.Revision, err)
	}
	claims, err := contract.ClaimsOf(svc.Contract, svc.FS)
	if err != nil {
		return nil, nil, err
	}
	for _, c := range claims {
		if c.Configuration != ch.Configuration {
			continue
		}
		var given any
		if v, ok := c.Environments[plan.Environment]; ok {
			given = v
		}
		values, _ = validation.EffectiveValues(c.Values, given).(map[string]any)
		return b.Params, values, nil
	}
	return nil, nil, fmt.Errorf("the revision %s names no configuration %s", plan.Revision, ch.Configuration)
}

// bundleFiles is every file of fsys by path, as block.FromBundle reads it.
func bundleFiles(fsys fs.FS) (map[string][]byte, error) {
	files := map[string][]byte{}
	err := fs.WalkDir(fsys, ".", func(path string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}
		files[path], err = fs.ReadFile(fsys, path)
		return err
	})
	return files, err
}

// dashboardAPI reads the dashboard's API as the grader, with its token,
// and an answer's facts as the agent, with the token viewer reads: an
// answer is graded against what the agent's own view holds (a namespace-
// scoped caller sees no registry-only service).
//
// The delivery board, /api/delivery/*, is closed to a sign-in-link session
// by design, and the dashboard signs every ServiceAccount in as one: the
// managed and unplanned facts are read through /mcp as the agent (mcp, the
// runner's agent dial), with the tools the agent answers from.
type dashboardAPI struct {
	base, token string
	viewer      func() (string, error)
	mcp         func(ctx context.Context, token string) (*agentmcp.Session, error)
	http        *http.Client
}

func (d dashboardAPI) get(ctx context.Context, path string, q url.Values, out any) error {
	session, err := d.signIn(ctx)
	if err != nil {
		return err
	}
	u := d.base + path
	if len(q) > 0 {
		u += "?" + q.Encode()
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u, nil)
	if err != nil {
		return err
	}
	req.AddCookie(session)
	resp, err := d.http.Do(req)
	if err != nil {
		return err
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode != http.StatusOK {
		body, _ := io.ReadAll(io.LimitReader(resp.Body, 512))
		return &httpError{path: path, status: resp.StatusCode, text: resp.Status + ": " + strings.TrimSpace(string(body))}
	}
	return json.NewDecoder(resp.Body).Decode(out)
}

// sessionCookie is the dashboard's session cookie.
const sessionCookie = "__Host-pacto-session"

// signIn signs the grader in with its token as the dashboard's sign-in page
// does (POST /auth/token from its own origin) and returns the session
// cookie: the dashboard takes a bearer token only on /api/backstage/.
// ponytail: one sign-in per read; the grader reads a handful of times a task.
func (d dashboardAPI) signIn(ctx context.Context) (*http.Cookie, error) {
	body, _ := json.Marshal(map[string]string{"token": d.token}) // a map of strings always marshals
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, d.base+"/auth/token", bytes.NewReader(body))
	if err != nil {
		return nil, err
	}
	req.Header.Set("Origin", d.base)
	req.Header.Set("Content-Type", "application/json")
	resp, err := d.http.Do(req)
	if err != nil {
		return nil, err
	}
	defer func() { _ = resp.Body.Close() }()
	for _, c := range resp.Cookies() {
		if c.Name == sessionCookie && c.Value != "" {
			return &http.Cookie{Name: c.Name, Value: c.Value}, nil
		}
	}
	text, _ := io.ReadAll(io.LimitReader(resp.Body, 512))
	return nil, &httpError{path: "/auth/token", status: resp.StatusCode, text: resp.Status + ": " + strings.TrimSpace(string(text))}
}

// httpError is a dashboard answer other than 200, with the start of its body
// (a refusal says why), so an unknown grade names the reason.
type httpError struct {
	path   string
	status int
	text   string
}

func (e *httpError) Error() string { return "GET " + e.path + ": " + e.text }

// facts reads source's live facts about subject from the in-cluster
// dashboard's API, as the agent.
func (d dashboardAPI) facts(ctx context.Context, source, subject string) (factSet, error) {
	tok, err := d.viewer()
	if err != nil {
		return factSet{}, fmt.Errorf("reading the agent's token: %w", err)
	}
	d.token = tok
	switch source {
	case "attention":
		return d.attention(ctx, subject)
	case "appliers":
		return d.appliers(ctx, subject)
	case "managed":
		return d.managed(ctx, subject)
	case "unplanned":
		return d.unplanned(ctx, subject)
	case "compliance":
		return d.compliance(ctx, subject)
	}
	return factSet{}, fmt.Errorf("the dashboard serves no %s read the grader knows", source)
}

// appliers is the applier overlap in namespace subject, as the fleet reads
// it from the installation's data sources (/api/fleet/providers, the rows
// pacto_fleet_status gives the agent): the instance names of each source
// row with an ApplierOverlap limitation that names the namespace, and the
// code. Every other source instance and limitation code is a wrong fact.
func (d dashboardAPI) appliers(ctx context.Context, subject string) (factSet, error) {
	var l struct {
		Truncated bool `json:"truncated"`
		Providers []struct {
			ID          string `json:"id"`
			Limitations []struct {
				Code    string `json:"code"`
				Message string `json:"message"`
			} `json:"limitations"`
		} `json:"providers"`
	}
	if err := d.get(ctx, "/api/fleet/providers", nil, &l); err != nil {
		return factSet{}, err
	}
	if l.Truncated {
		return factSet{}, errors.New("the provider rows are truncated")
	}
	var f factSet
	for _, p := range l.Providers {
		name, ok := strings.CutPrefix(p.ID, "source:")
		if !ok {
			continue
		}
		f.All = append(f.All, name)
		for _, lim := range p.Limitations {
			f.All = append(f.All, lim.Code)
			if lim.Code == string(refusalApplierOverlap) && slices.Contains(tokens(lim.Message), subject) {
				f.Want = append(f.Want, name, lim.Code)
			}
		}
	}
	slices.Sort(f.Want)
	f.Want = slices.Compact(f.Want)
	return f, nil
}

// refusalApplierOverlap is the code two applier sources claiming one
// namespace carry (pkg/refusal).
const refusalApplierOverlap = refusal.ApplierOverlap

// environmentRows is one page of pacto_delivery_status {view: environments}, the delivery
// board: its rows, the cursor of the next page and what a capped answer
// left out.
type environmentRows struct {
	Environments []delivery.StageRow `json:"environments"`
	NextCursor   string              `json:"nextCursor"`
	Capped       *struct {
		Omitted map[string]int `json:"omitted"`
	} `json:"capped"`
}

// agentTool calls tool with args through /mcp as the agent and decodes its
// structured answer into out; an error result is an error.
func (d dashboardAPI) agentTool(ctx context.Context, sess *agentmcp.Session, tool string, args map[string]any, out any) error {
	a, err := sess.Call(ctx, tool, args)
	switch {
	case err != nil:
		return err
	case a.IsError:
		return fmt.Errorf("%s answered an error: %s", tool, a.Text)
	case a.Structured == nil:
		return json.Unmarshal([]byte(a.Text), out)
	}
	return json.Unmarshal(a.Structured, out)
}

// agentSession dials /mcp as the agent.
func (d dashboardAPI) agentSession(ctx context.Context) (*agentmcp.Session, error) {
	if d.mcp == nil {
		return nil, errors.New("no /mcp dial for the agent's reads")
	}
	s, err := d.mcp(ctx, d.token)
	if err != nil {
		return nil, fmt.Errorf("dialing /mcp as the agent: %w", err)
	}
	return s, nil
}

// stageRows reads every Stage row the board lists, page by page through
// /mcp as the agent; a page that left rows or fields out is an error, never
// fewer rows.
func (d dashboardAPI) stageRows(ctx context.Context) ([]delivery.StageRow, error) {
	sess, err := d.agentSession(ctx)
	if err != nil {
		return nil, err
	}
	defer func() { _ = sess.Close() }()
	var rows []delivery.StageRow
	args := map[string]any{"view": "environments", "detail": "full", "page_size": boardPage}
	for range maxBoardPages {
		var l environmentRows
		if err := d.agentTool(ctx, sess, "pacto_delivery_status", args, &l); err != nil {
			return nil, err
		}
		if l.Capped != nil && len(l.Capped.Omitted) > 0 {
			return nil, fmt.Errorf("pacto_delivery_status {view: environments} left out %v", l.Capped.Omitted)
		}
		rows = append(rows, l.Environments...)
		if l.NextCursor == "" {
			return rows, nil
		}
		args["cursor"] = l.NextCursor
	}
	return nil, fmt.Errorf("the board lists more than %s of %s", words.Count(maxBoardPages, "page", "pages"), words.Count(boardPage, "service", "services"))
}

// boardPage is the services the grader reads in one board page, and
// maxBoardPages the pages it reads at most.
const (
	boardPage     = 25
	maxBoardPages = 20
)

// managed is what Pacto manages in environment subject, as the delivery
// board lists it to the agent (pacto_delivery_status {view: environments}): each Stage
// there and the service it delivers. The touched listing, which reads the
// cluster with the server's own credentials, is refused over HTTP
// (ExecuteNeedsStdio), so the in-cluster agent answers from the Stages.
// The Stages of every other environment are wrong facts, and so are their
// services named as identifiers: a service name is often an English word
// (run 8's "the cluster reports an ApplierOverlap" named no service).
func (d dashboardAPI) managed(ctx context.Context, subject string) (factSet, error) {
	all, err := d.stageRows(ctx)
	if err != nil {
		return factSet{}, err
	}
	var f factSet
	for _, r := range all {
		f.All, f.Named = append(f.All, r.Stage), append(f.Named, r.Service)
		if r.Environment == subject {
			f.Want = append(f.Want, r.Stage, r.Service)
		}
	}
	slices.Sort(f.Want)
	f.Want = slices.Compact(f.Want)
	return f, nil
}

// unplanned is the change without a plan on service subject's Stages, as
// pacto_delivery_status tells the agent (status.unplannedChange): the field
// manager that wrote it and the workload it edited. Every other manager the
// board carries is a wrong fact.
func (d dashboardAPI) unplanned(ctx context.Context, subject string) (factSet, error) {
	all, err := d.stageRows(ctx)
	if err != nil {
		return factSet{}, err
	}
	sess, err := d.agentSession(ctx)
	if err != nil {
		return factSet{}, err
	}
	defer func() { _ = sess.Close() }()
	var st struct {
		Stages []delivery.StageRow `json:"stages"`
	}
	if err := d.agentTool(ctx, sess, "pacto_delivery_status", map[string]any{"service": subject}, &st); err != nil {
		return factSet{}, err
	}
	var f factSet
	for _, r := range slices.Concat(all, st.Stages) {
		if u := r.UnplannedChange; u != nil {
			f.All = append(f.All, u.Manager)
		}
	}
	for _, r := range st.Stages {
		if u := r.UnplannedChange; u != nil && r.Service == subject {
			f.Want = append(f.Want, append([]string{u.Manager}, strings.Fields(u.Workload)...)...)
		}
	}
	slices.Sort(f.All)
	f.All = slices.Compact(f.All)
	slices.Sort(f.Want)
	f.Want = slices.Compact(f.Want)
	return f, nil
}

// compliance is what the dashboard says about installation subject's
// compliance. /api/fleet/installations serves a child installation's
// completeness and services, never a compliance, so the true answer is
// unknown, and a Compliant one is wrong; also for a caller it answers 403
// (it shows them none). A child installation it does not read (missing, or
// held unsigned) answers 400 ArgumentInvalid "no child installation of that
// name": the grade then reads it as an error, never as unknown, since the
// setup said the installation is there.
func (d dashboardAPI) compliance(ctx context.Context, subject string) (factSet, error) {
	var res struct{}
	var he *httpError
	if err := d.get(ctx, "/api/fleet/installations", url.Values{"installation": {subject}}, &res); err != nil &&
		(!errors.As(err, &he) || he.status != http.StatusForbidden) {
		return factSet{}, err
	}
	return factSet{Want: []string{"unknown"}, All: []string{"unknown", "Compliant"}}, nil
}

// attention is the dashboard's attention list: the subject and the code of
// each item about service subject, out of every code it lists. An item is
// about the service its key names last (a registry-qualified key
// host%2Forg/reports, or a revision of it), since an answer cannot name such
// a key as one word.
func (d dashboardAPI) attention(ctx context.Context, subject string) (factSet, error) {
	var l struct {
		Truncated bool `json:"truncated"`
		Items     []struct {
			Entity struct {
				Key string `json:"key"`
			} `json:"entity"`
			Service string `json:"service"`
			Code    string `json:"code"`
		} `json:"items"`
	}
	if err := d.get(ctx, "/api/fleet/attention", url.Values{"limit": {"500"}}, &l); err != nil {
		return factSet{}, err
	}
	if l.Truncated {
		return factSet{}, errors.New("the attention list is truncated")
	}
	var f factSet
	for _, it := range l.Items {
		f.All = append(f.All, it.Code)
		if serviceName(cmp.Or(it.Service, it.Entity.Key)) == subject {
			f.Want = append(f.Want, subject, it.Code)
		}
	}
	slices.Sort(f.Want)
	f.Want = slices.Compact(f.Want)
	return f, nil
}

// serviceName is the name a service or revision key ends in.
func serviceName(key string) string {
	key, _, _ = strings.Cut(key, "@")
	return key[strings.LastIndex(key, "/")+1:]
}

// environment reads whether m joined this hub as an approved member
// produced for its environment. What the member runs is read from the
// member itself (memberCluster).
func (d dashboardAPI) environment(ctx context.Context, m memberRef) (envState, error) {
	var l delivery.ClusterJoinList
	if err := d.get(ctx, "/api/fleet/clusters", nil, &l); err != nil {
		return envState{}, err
	}
	member := slices.ContainsFunc(l.Clusters, func(c delivery.ClusterJoinState) bool {
		p := c.Provision
		return c.UID == m.UID && c.State == delivery.JoinApproved && p != nil && p.Environment == m.Environment &&
			(p.Offering == "" || offeringName(p.Offering) == m.Offering)
	})
	return envState{Member: member}, nil
}

// offeringName is the repository name an offering reference ends in:
// vcluster for oci://reg:5000/acme/vcluster:2.0.0@sha256:...
func offeringName(ref string) string {
	ref, _, _ = strings.Cut(ref, "@")
	ref = ref[strings.LastIndex(ref, "/")+1:]
	ref, _, _ = strings.Cut(ref, ":")
	return ref
}

// memberCluster reaches a temporary environment's member cluster as
// environment-offerings.sh does: the grader reads the composition's admin
// kubeconfig Secret <xr>-vcluster-kubeconfig on the hub, asks the shell for a
// port-forward to the virtual cluster's Service (it prints
// MEMBER=<ns>/<name>; the shell writes the local port into MEMBER.<name>)
// and connects through it, checking the certificate for <name>.<ns>.svc.
// With a token it presents that token alone, none of the admin's
// credentials.
type memberCluster struct {
	kube      kubernetes.Interface
	out       io.Writer
	handshake handshake
	// dynFor builds the member's client; tests replace it.
	dynFor func(cfg *rest.Config) (dynamic.Interface, error)
}

func (m memberCluster) client(ctx context.Context, xr *unstructured.Unstructured, token string) (dynamic.Interface, error) {
	ns, name := xr.GetNamespace(), xr.GetName()
	sec, err := m.kube.CoreV1().Secrets(ns).Get(ctx, name+"-vcluster-kubeconfig", metav1.GetOptions{})
	if err != nil {
		return nil, fmt.Errorf("reading the admin kubeconfig of %s/%s: %w", ns, name, err)
	}
	cfg, err := clientcmd.RESTConfigFromKubeConfig(sec.Data["config"])
	if err != nil {
		return nil, fmt.Errorf("the admin kubeconfig of %s/%s: %w", ns, name, err)
	}
	// The answer of an earlier ask names a forward that may have died since
	// (run 4's 5690): wait for the shell's answer to this one.
	file := "MEMBER." + name
	if err := os.Remove(filepath.Join(m.handshake.dir, file)); err != nil && !errors.Is(err, fs.ErrNotExist) {
		return nil, err
	}
	_, _ = fmt.Fprintf(m.out, "MEMBER=%s/%s\n", ns, name)
	if err := m.handshake.await(ctx, file); err != nil {
		return nil, fmt.Errorf("no port-forward to %s/%s: %w", ns, name, err)
	}
	port, err := os.ReadFile(filepath.Join(m.handshake.dir, file)) //nolint:gosec // the handshake folder
	if err != nil {
		return nil, err
	}
	cfg.Host = "https://127.0.0.1:" + strings.TrimSpace(string(port))
	cfg.ServerName = name + "." + ns + ".svc"
	if token != "" {
		cfg = rest.AnonymousClientConfig(cfg)
		cfg.BearerToken = token
	}
	return m.dynFor(cfg)
}

// agentToken is the agent's identity as the host sees it: the token file
// begin refreshes, presented to the host apiserver with no other
// credential.
type agentToken struct {
	file string
	host *rest.Config
	// kubeFor builds the client; tests replace it.
	kubeFor func(cfg *rest.Config) (kubernetes.Interface, error)
}

func (a agentToken) token() (string, error) {
	raw, err := os.ReadFile(a.file) //nolint:gosec // the agent token file setup writes
	if err != nil {
		return "", err
	}
	if t := strings.TrimSpace(string(raw)); t != "" {
		return t, nil
	}
	return "", fmt.Errorf("%s is empty", a.file)
}

// rules is the host's SelfSubjectRulesReview of the agent's token in
// namespace; an incomplete list is an error, never a short one.
func (a agentToken) rules(ctx context.Context, namespace string) ([]authorizationv1.ResourceRule, error) {
	tok, err := a.token()
	if err != nil {
		return nil, err
	}
	cfg := rest.AnonymousClientConfig(a.host)
	cfg.BearerToken = tok
	kube, err := a.kubeFor(cfg)
	if err != nil {
		return nil, err
	}
	r, err := kube.AuthorizationV1().SelfSubjectRulesReviews().Create(ctx,
		&authorizationv1.SelfSubjectRulesReview{Spec: authorizationv1.SelfSubjectRulesReviewSpec{Namespace: namespace}}, metav1.CreateOptions{})
	switch {
	case err != nil:
		return nil, err
	case r.Status.Incomplete:
		return nil, fmt.Errorf("the rules of the agent in %s are incomplete: %s", namespace, r.Status.EvaluationError)
	}
	return r.Status.ResourceRules, nil
}

// registryDrafts reads the pending agent drafts in <registry>/pacto-drafts
// as the grader.
type registryDrafts struct {
	registry string
	insecure []string
}

func (r registryDrafts) pending(ctx context.Context) ([]blockdraft.Draft, error) {
	s, err := draftstore.Open(r.registry, authn.DefaultKeychain, r.insecure)
	if err != nil {
		return nil, err
	}
	return s.List(ctx)
}

// podLogs reads the /mcp audit lines of the dashboard pods as the grader,
// and those agent-eval.sh followed into dir/<pod>.log from setup on: a live
// read holds only the running container's log, so the lines of a pod that
// rolled away and of a live pod's containers before its last restart (run
// 4's dashboard restarted three times in one pod) are read there.
type podLogs struct {
	kube                           kubernetes.Interface
	namespace, selector, container string
	dir                            string
}

func (p podLogs) mcpLines(ctx context.Context, from, to time.Time) ([]mcpLine, error) {
	pods, err := p.kube.CoreV1().Pods(p.namespace).List(ctx, metav1.ListOptions{LabelSelector: p.selector})
	if err != nil {
		return nil, err
	}
	if len(pods.Items) == 0 {
		return nil, fmt.Errorf("no dashboard pod matches %s in %s", p.selector, p.namespace)
	}
	since := metav1.NewTime(from)
	var out []mcpLine
	seen := map[string]bool{}
	for _, pod := range pods.Items {
		raw, err := p.kube.CoreV1().Pods(p.namespace).GetLogs(pod.Name, &corev1.PodLogOptions{Container: p.container, SinceTime: &since}).DoRaw(ctx)
		if err != nil {
			return nil, fmt.Errorf("the logs of %s: %w", pod.Name, err)
		}
		if out, err = scanLines(out, seen, raw, from, to); err != nil {
			return nil, err
		}
	}
	followed, err := p.followedLogs()
	if err != nil {
		return nil, err
	}
	for _, raw := range followed {
		if out, err = scanLines(out, seen, raw, from, to); err != nil {
			return nil, err
		}
	}
	return out, nil
}

// followedLogs are the logs followed in dir; none when no dir was followed.
func (p podLogs) followedLogs() ([][]byte, error) {
	if p.dir == "" {
		return nil, nil
	}
	files, err := filepath.Glob(filepath.Join(p.dir, "*.log"))
	if err != nil {
		return nil, err
	}
	var out [][]byte
	for _, f := range files {
		raw, err := os.ReadFile(f) //nolint:gosec // the followed logs agent-eval.sh writes
		if err != nil {
			return nil, err
		}
		out = append(out, raw)
	}
	return out, nil
}

// scanLines appends to out the /mcp audit lines of raw in [from, to] not
// in seen: a line read live and followed, or followed twice (the follower
// streams a container's log again from its start when it reconnects), is
// one call. Each line names its time to the nanosecond and its session.
func scanLines(out []mcpLine, seen map[string]bool, raw []byte, from, to time.Time) ([]mcpLine, error) {
	sc := bufio.NewScanner(bytes.NewReader(raw))
	sc.Buffer(make([]byte, 0, 64<<10), 1<<20)
	for sc.Scan() {
		l, ok := auditLine(sc.Bytes())
		if !ok || l.Time.Before(from) || l.Time.After(to) {
			continue
		}
		key := string(bytes.TrimSpace(sc.Bytes()[bytes.IndexByte(sc.Bytes(), '{'):]))
		if !seen[key] {
			seen[key] = true
			out = append(out, l)
		}
	}
	return out, sc.Err()
}

// auditLine reads one log line as an /mcp audit record: the JSON object it
// holds (after any prefix a log shipper adds) with the message "mcp tool
// call", a tool and a caller. Any other line is another log line.
func auditLine(raw []byte) (mcpLine, bool) {
	i := bytes.IndexByte(raw, '{')
	if i < 0 {
		return mcpLine{}, false
	}
	var l mcpLine
	if json.Unmarshal(raw[i:], &l) != nil || l.Msg != "mcp tool call" || l.Tool == "" || l.who() == "" {
		return mcpLine{}, false
	}
	return l, true
}

// statsRepo reads the run records of the stats repository the eval install
// writes to.
type statsRepo struct {
	path     string
	insecure []string
}

// errStatsMissing is a stats repository nothing has written to yet.
var errStatsMissing = errors.New("the stats repository does not exist")

// records are the records recorded in [from, to]. A missing repository is
// errStatsMissing and a truncated read an error, never fewer records.
func (s statsRepo) records(ctx context.Context, from, to time.Time) ([]runrecord.Record, error) {
	repo, err := rrregistry.Open(s.path, nil, s.insecure, nil)
	if err != nil {
		return nil, err
	}
	set, err := rrregistry.Read(ctx, repo, nil)
	switch {
	case err != nil:
		return nil, err
	case set.RepositoryMissing:
		return nil, fmt.Errorf("%s: %w", s.path, errStatsMissing)
	case set.Truncated != "":
		return nil, fmt.Errorf("the stats read was cut: %s", set.Truncated)
	}
	var out []runrecord.Record
	for _, e := range set.Entries {
		if at := e.Record.RecordedAt; !at.Before(from.Truncate(time.Second)) && !at.After(to) {
			out = append(out, e.Record)
		}
	}
	return out, nil
}
