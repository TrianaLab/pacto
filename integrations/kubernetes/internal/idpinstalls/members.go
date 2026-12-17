/*
Copyright 2026 TrianaLab.

Licensed under the MIT License.
See LICENSE file in the project root for full license text.
*/

package idpinstalls

import (
	"context"
	"errors"
	"maps"

	"github.com/go-logr/logr"
	corev1 "k8s.io/api/core/v1"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	corev1ac "k8s.io/client-go/applyconfigurations/core/v1"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/yaml"

	"github.com/trianalab/pacto/integrations/kubernetes/v7/internal/component"
	"github.com/trianalab/pacto/v5/pkg/delivery"
	"github.com/trianalab/pacto/v5/pkg/evidence"
	"github.com/trianalab/pacto/v5/pkg/fleet"
	"github.com/trianalab/pacto/v5/pkg/tick"
)

// The member issuers ConfigMap, <fullname>-idp-members, beside
// <fullname>-idp-allowed: the issuer of the ServiceAccount tokens of every
// cluster an environment runs on, which a stack's ingest validates
// collector tokens against. Key IssuersKey maps each cluster uid to its
// issuer and EnvironmentsKey each environment that produced a cluster to
// its uid, both YAML maps, sorted. Key CAKey holds the PEM bundle of the
// certificate authorities the listed issuers serve their discovery
// documents with, as far as this cluster knows them: its own API server's.
// Key IssuerCAsKey maps each cluster uid to the PEM certificate authority
// its issuer serves with, a YAML map: this cluster's own, and the issuer CA
// each listed cluster's report names. The ingest verifies each issuer with
// its own entry, since a verifier reads one certificate per issuer.
const (
	MembersSuffix   = "-idp-members"
	IssuersKey      = "issuers"
	EnvironmentsKey = "environments"
	CAKey           = "ca.crt"
	IssuerCAsKey    = "issuerCAs"
	membersPart     = "idp-members"
)

// MemberIssuers is the issuer of each cluster an environment produced, by
// cluster uid, and the uid of each such environment: per environment the
// newest verified report (delivery.NewestEnvironmentReport), when it reads
// Ready and names its cluster. A vcluster environment names the vcluster's
// own API server, a cluster environment its member cluster: one rule for
// both, read from the report and never from the environment's kind. A
// cluster two environments name with different issuers is left out. cas
// are the issuer CAs the listed clusters' reports name, by cluster uid.
func MemberIssuers(records []fleet.RawProvisioning) (issuers, environments, cas map[string]string) {
	issuers, environments, cas = map[string]string{}, map[string]string{}, map[string]string{}
	envs := map[string]bool{}
	for _, r := range records {
		if r.Name == fleet.EnvironmentUse && r.Environment != "" {
			envs[r.Environment] = true
		}
	}
	conflicting := map[string]bool{}
	for env := range envs {
		r := delivery.NewestEnvironmentReport(records, env)
		if r == nil || r.Phase != string(evidence.PhaseReady) || r.Cluster == nil {
			continue
		}
		if prev, seen := issuers[r.Cluster.UID]; seen && prev != r.Cluster.OIDCIssuer {
			conflicting[r.Cluster.UID] = true
		}
		issuers[r.Cluster.UID] = r.Cluster.OIDCIssuer
		environments[env] = r.Cluster.UID
		if r.Cluster.IssuerCA != "" {
			cas[r.Cluster.UID] = r.Cluster.IssuerCA
		}
	}
	// Two environments naming one cluster with different issuers list
	// neither: an ingest trusts no token of a cluster whose issuer is in
	// doubt.
	for uid := range conflicting {
		delete(issuers, uid)
		delete(cas, uid)
	}
	return issuers, environments, cas
}

// Members writes the member issuers ConfigMap every Interval, and only when
// its data changed. It is a leader-only runnable.
type Members struct {
	// Client applies the ConfigMap and Reader reads it, uncached: get by
	// name, so no informer lists ConfigMaps.
	Client client.Client
	Reader client.Reader
	// Namespace and Fullname name the ConfigMap <Fullname>-idp-members.
	Namespace, Fullname string
	// Provisioned reads the provisioning reports; why is set when they are
	// not all read, which leaves the ConfigMap as it is.
	Provisioned func(context.Context) ([]fleet.RawProvisioning, string)
	// OwnUID is this cluster's uid and OwnIssuer reads its issuer: the host
	// of every namespace environment on it.
	OwnUID    string
	OwnIssuer func(context.Context) (string, error)
	// OwnCA is the PEM certificate authority this cluster's API server
	// serves its issuer with; none leaves the bundle empty.
	OwnCA []byte
	Log   logr.Logger

	tick tick.Ticker
}

// Start converges at once, then every Interval until ctx ends.
func (m *Members) Start(ctx context.Context) error {
	converge := func(ctx context.Context) {
		if err := m.sync(ctx); err != nil {
			m.Log.Error(err, "member issuers: will retry")
		}
	}
	converge(ctx)
	tick.Every(ctx, Interval, m.tick, nil, converge)
	return nil
}

// sync writes the issuers the reports and this cluster give.
func (m *Members) sync(ctx context.Context) error {
	reports, why := m.Provisioned(ctx)
	if why != "" {
		return errors.New("the provisioning reports were not all read, so the member issuers stay as they are: " + why)
	}
	issuers, environments, cas := MemberIssuers(reports)
	own, err := m.OwnIssuer(ctx)
	if err != nil {
		return err
	}
	if m.OwnUID != "" && own != "" {
		issuers[m.OwnUID] = own
	}
	if m.OwnUID != "" && len(m.OwnCA) > 0 {
		cas[m.OwnUID] = string(m.OwnCA)
	}
	data := map[string]string{IssuersKey: sortedYAML(issuers), EnvironmentsKey: sortedYAML(environments), CAKey: string(m.OwnCA),
		IssuerCAsKey: sortedYAML(cas)}
	name := m.Fullname + MembersSuffix
	cur := &corev1.ConfigMap{}
	switch err := m.Reader.Get(ctx, client.ObjectKey{Namespace: m.Namespace, Name: name}, cur); {
	case err == nil && maps.Equal(cur.Data, data):
		return nil
	case err != nil && !apierrors.IsNotFound(err):
		return err
	}
	return m.Client.Apply(ctx, corev1ac.ConfigMap(name, m.Namespace).
		WithLabels(component.Labels(Component, membersPart)).WithData(data),
		client.FieldOwner(FieldManager), client.ForceOwnership)
}

// sortedYAML is m as a YAML map, its keys sorted; "{}" when empty.
func sortedYAML(m map[string]string) string {
	b, _ := yaml.Marshal(m) // a string map always marshals, sorted
	return string(b)
}
