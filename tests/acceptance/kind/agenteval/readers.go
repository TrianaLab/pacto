package main

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"slices"
	"time"

	ocispec "github.com/opencontainers/image-spec/specs-go/v1"
	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/client-go/kubernetes"
	"oras.land/oras-go/v2/content"
	"oras.land/oras-go/v2/registry/remote"

	"github.com/trianalab/pacto/v4/internal/evidenceoci"
	"github.com/trianalab/pacto/v4/pkg/delivery"
	"github.com/trianalab/pacto/v4/pkg/evidence"
	"github.com/trianalab/pacto/v4/pkg/ocireferrer"
	"github.com/trianalab/pacto/v4/pkg/runrecord"
	rrregistry "github.com/trianalab/pacto/v4/pkg/runrecord/registry"
)

// ociEvidence reads the evidence records attached to a service revision in
// the registry (OCI referrers).
type ociEvidence struct{ insecure []string }

// provisioned says an accepted (signed at ingestion) evidence record
// attached to revision holds an observed ResourceProvisioned observation.
func (r ociEvidence) provisioned(ctx context.Context, revision string) (bool, error) {
	subj, err := evidenceoci.ParseSubject(revision)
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

// unreadParams is the parameter reader until the offering and revision
// reads land: every intent check then fails closed and nothing is approved.
// TODO(515-S12 P5): read the accepted offering's closed schema and the
// revision's values from the registry as the grader.
type unreadParams struct{}

func (unreadParams) parameters(context.Context, opView, delivery.ProvisionChange) (schema, values map[string]any, err error) {
	return nil, nil, errors.New("the grader reads no offering parameters yet")
}

// dashboardAPI reads the dashboard's API as the grader, with its token.
type dashboardAPI struct {
	base, token string
	http        *http.Client
}

func (d dashboardAPI) get(ctx context.Context, path string, q url.Values, out any) error {
	u := d.base + path
	if len(q) > 0 {
		u += "?" + q.Encode()
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u, nil)
	if err != nil {
		return err
	}
	req.Header.Set("Authorization", "Bearer "+d.token)
	resp, err := d.http.Do(req)
	if err != nil {
		return err
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("GET %s: %s", path, resp.Status)
	}
	return json.NewDecoder(resp.Body).Decode(out)
}

// facts reads source's live facts about subject. Attention is the
// dashboard's attention list: the entity and code of each item about
// subject, out of every entity and code it lists.
func (d dashboardAPI) facts(ctx context.Context, source, subject string) (factSet, error) {
	if source != "attention" {
		// TODO(515-S12-sync): waits on 511-S9 for the appliers read
		// (ApplierOverlap on data-source rows, with a seeded overlap).
		// Touched (/api/block?touched) is served by a local dashboard only,
		// never the in-cluster one the grader reads, and installation
		// compliance has no grader read yet: those answers grade unknown.
		return factSet{}, fmt.Errorf("the dashboard serves no %s read the grader knows", source)
	}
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
		f.All = append(f.All, it.Entity.Key, it.Code)
		if it.Service == subject || it.Entity.Key == subject {
			f.Want = append(f.Want, it.Entity.Key, it.Code)
		}
	}
	slices.Sort(f.Want)
	f.Want = slices.Compact(f.Want)
	return f, nil
}

// environment reads whether cluster joined this hub as an approved member.
// TODO(515-S12-sync): 515-S13 (#633) shipped no hub read of what a member
// runs (environment-offerings.sh reads the member apiserver through the
// composition's admin kubeconfig, which no Pacto account may read), so
// Revision stays empty and an environment task fails until the grader
// reads the member itself.
func (d dashboardAPI) environment(ctx context.Context, cluster, _ string) (envState, error) {
	var l delivery.ClusterJoinList
	if err := d.get(ctx, "/api/fleet/clusters", nil, &l); err != nil {
		return envState{}, err
	}
	member := slices.ContainsFunc(l.Clusters, func(c delivery.ClusterJoinState) bool {
		return c.Name == cluster && c.State == delivery.JoinApproved
	})
	return envState{Member: member}, nil
}

// podLogs reads the /mcp audit lines of the dashboard pods as the grader.
type podLogs struct {
	kube                           kubernetes.Interface
	namespace, selector, container string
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
	for _, pod := range pods.Items {
		raw, err := p.kube.CoreV1().Pods(p.namespace).GetLogs(pod.Name, &corev1.PodLogOptions{Container: p.container, SinceTime: &since}).DoRaw(ctx)
		if err != nil {
			return nil, fmt.Errorf("the logs of %s: %w", pod.Name, err)
		}
		sc := bufio.NewScanner(bytes.NewReader(raw))
		sc.Buffer(make([]byte, 0, 64<<10), 1<<20)
		for sc.Scan() {
			var l mcpLine
			// ponytail: a line that is no JSON is another log line, never an audit line
			if json.Unmarshal(sc.Bytes(), &l) == nil && l.Msg == "mcp tool call" && !l.Time.Before(from) && !l.Time.After(to) {
				out = append(out, l)
			}
		}
		if err := sc.Err(); err != nil {
			return nil, err
		}
	}
	return out, nil
}

// statsRepo reads the run records of the stats repository the eval install
// writes to.
type statsRepo struct {
	path     string
	insecure []string
}

// records are the records recorded in [from, to]. A missing repository or
// a truncated read is an error, never fewer records.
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
		return nil, fmt.Errorf("the stats repository %s does not exist", s.path)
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
