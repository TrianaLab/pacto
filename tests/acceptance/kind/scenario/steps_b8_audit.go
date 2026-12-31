package main

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/trianalab/pacto/v5/pkg/words"
)

// auditStep reads the control plane's audit log (a cluster created from
// fixtures/observe/kind-audit.yaml) for the writes by the ServiceAccounts
// of Namespace.
//
// Without Resource it is lib.sh assert_no_foreign_writes: at least one write
// (create, update, patch, delete, deletecollection) was examined, and none
// has its object in another namespace or cluster-scoped, reviews aside (a
// review is a create the API server stores nowhere).
//
// With Resource it counts the creates, updates and patches on Resource
// staged after Since (RFC 3339) and holds when the count is within Min and
// Max.
//
//	auditWrites: {cluster: NAME, namespace: NS}
//	auditWrites: {cluster: NAME, namespace: NS, resource: pactos, since: "${T1}", min: 1}
type auditStep struct {
	Cluster   string `yaml:"cluster"`
	Namespace string `yaml:"namespace"`
	Resource  string `yaml:"resource,omitempty"`
	Since     string `yaml:"since,omitempty"`
	Min       *int   `yaml:"min,omitempty"`
	Max       *int   `yaml:"max,omitempty"`
}

func init() { register("auditWrites", func() Typed { return &auditStep{} }) }

// auditReviews are the requests that write nothing (lib.sh
// AUDIT_REVIEW_RESOURCES): each is named, so a new kind of write is a
// violation until someone names it here on purpose.
var auditReviews = []string{"selfsubjectaccessreviews", "subjectaccessreviews", "localsubjectaccessreviews", "selfsubjectreviews", "tokenreviews"}

type auditEvent struct {
	Verb  string `json:"verb"`
	Stage string `json:"stageTimestamp"`
	User  struct {
		Username string `json:"username"`
	} `json:"user"`
	Object struct {
		Resource  string `json:"resource"`
		Namespace string `json:"namespace"`
		Name      string `json:"name"`
	} `json:"objectRef"`
}

func (st *auditStep) Validate() []error {
	var errs []error
	if st.Cluster == "" || st.Namespace == "" {
		errs = append(errs, errors.New("auditWrites needs the cluster and the namespace"))
	}
	if (st.Resource == "") != (st.Min == nil && st.Max == nil) {
		errs = append(errs, errors.New("auditWrites counts with min or max only the writes on a resource"))
	}
	return errs
}

func (st *auditStep) Run(ctx context.Context, r *Runner, s *scope, _ Action) error {
	f, err := s.expandAll([]string{st.Cluster, st.Namespace, st.Resource, st.Since})
	if err != nil {
		return err
	}
	cluster, ns := f[0], f[1]
	res := r.runIn(ctx, s, "", nil, "", "docker", "exec", cluster+"-control-plane", "cat", "/var/log/kubernetes/kube-apiserver-audit.log")
	if !res.ok() {
		return fail("the control plane of %s holds an audit log (create the cluster from fixtures/observe/kind-audit.yaml)", res.combined(), cluster)
	}
	events := auditOf(res.Stdout, "system:serviceaccount:"+ns+":")
	if f[2] != "" {
		return st.count(r, events, ns, f[2], f[3])
	}
	var violations []string
	for _, e := range events {
		if !contains(auditReviews, e.Object.Resource) && e.Object.Namespace != ns {
			violations = append(violations, fmt.Sprintf("%s %s %s %s/%s", e.User.Username, e.Verb, e.Object.Resource, e.Object.Namespace, e.Object.Name))
		}
	}
	switch {
	case len(events) == 0:
		return fail("the audit log holds a write by a ServiceAccount of %s (else the policy or the log path is wrong)", "none", ns)
	case len(violations) > 0:
		return fail("no ServiceAccount of %s writes outside %s", strings.Join(violations, "\n"), ns, ns)
	}
	r.printf("  PASS: audit log: %s by ServiceAccounts of %s examined, 0 outside %s (reviews excluded: %s)\n", words.Count(len(events), "write", "writes"), ns, ns, strings.Join(auditReviews, " "))
	return nil
}

func (st *auditStep) count(r *Runner, events []auditEvent, ns, resource, since string) error {
	var after time.Time
	if since != "" {
		t, err := time.Parse(time.RFC3339, since)
		if err != nil {
			return fmt.Errorf("since %q: %w", since, err)
		}
		after = t
	}
	n := 0
	for _, e := range events {
		t, err := time.Parse(time.RFC3339Nano, e.Stage)
		if e.Object.Resource == resource && contains([]string{"create", "update", "patch"}, e.Verb) && err == nil && t.After(after) {
			n++
		}
	}
	if (st.Min != nil && n < *st.Min) || (st.Max != nil && n > *st.Max) {
		return fail("the ServiceAccounts of %s wrote %s after %s within [%s, %s] times", fmt.Sprint(n), ns, resource, orDefault(since, "the start"), bound(st.Min), bound(st.Max))
	}
	r.printf("  audit log: %s on %s by ServiceAccounts of %s after %s\n", words.Count(n, "write", "writes"), resource, ns, orDefault(since, "the start"))
	return nil
}

func bound(p *int) string {
	if p == nil {
		return "any"
	}
	return fmt.Sprint(*p)
}

// auditOf are the write events of the users whose name starts with prefix.
func auditOf(log, prefix string) []auditEvent {
	var out []auditEvent
	sc := bufio.NewScanner(strings.NewReader(log))
	sc.Buffer(make([]byte, 1<<20), 16<<20)
	for sc.Scan() {
		var e auditEvent
		if json.Unmarshal(sc.Bytes(), &e) != nil || !strings.HasPrefix(e.User.Username, prefix) {
			continue
		}
		if contains([]string{"create", "update", "patch", "delete", "deletecollection"}, e.Verb) {
			out = append(out, e)
		}
	}
	return out
}
