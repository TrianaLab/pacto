/*
Copyright 2026 TrianaLab.

Licensed under the MIT License.
See LICENSE file in the project root for full license text.
*/

package crossplaneadapter

import (
	"strings"

	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"

	"github.com/trianalab/pacto/v5/pkg/delivery"
	"github.com/trianalab/pacto/v5/pkg/envoffering"
	"github.com/trianalab/pacto/v5/pkg/evidence"
)

// An environment change (Produces cluster) renders like any other: in its
// Pacto-managed namespace (delivery.EnvironmentNamespace, which the plan
// names) with LabelEnvironment set to the environment. Two things differ:
// a Claim names its connection Secret after the environment, and once Ready
// the report carries the identity of the cluster it produced.

// produces reports whether c is the change of an environment whose offering
// produces a cluster.
func produces(c delivery.ProvisionChange) bool { return c.Produces == envoffering.ProducesCluster }

// connectionSecret is the connection Secret a Claim for c names: for an
// environment <environment>-kubeconfig, the name the composition gives it
// from the environment label, else the resource's own name.
func connectionSecret(c delivery.ProvisionChange, svc delivery.ServiceRef, env string) string {
	if produces(c) {
		return env + "-" + envoffering.InterfaceV1.ConnectionKey
	}
	return delivery.ResourceName(svc.Domain, svc.Name, c.Configuration, env)
}

// clusterOf is the identity of the cluster xr, the Ready composite of
// environment env in namespace, produced: the InterfaceV1 status fields and
// the Secret holding its kubeconfig. missing lists the status paths that are
// not set; the cluster is nil then, so nothing joins it until they are.
func clusterOf(xr *unstructured.Unstructured, namespace, env string) (cluster *evidence.ProducedCluster, missing []string) {
	read := func(path string) string {
		v, _, _ := unstructured.NestedString(xr.Object, strings.Split(path, ".")...)
		if v == "" {
			missing = append(missing, path)
		}
		return v
	}
	c := evidence.ProducedCluster{UID: read(envoffering.InterfaceV1.UID), OIDCIssuer: read(envoffering.InterfaceV1.Issuer),
		MemberKeyID: read(envoffering.InterfaceV1.MemberKey), KubeconfigSecret: namespace + "/" + env + "-" + envoffering.InterfaceV1.ConnectionKey}
	if len(missing) > 0 {
		return nil, missing
	}
	// ponytail: optional, so it is read past missing.
	c.IssuerCA, _, _ = unstructured.NestedString(xr.Object, strings.Split(envoffering.InterfaceV1.IssuerCA, ".")...)
	return &c, nil
}

// observeCluster adds to o, the outcome of environment change c whose
// composite obj is Ready, the cluster it produced, or each missing status
// path as a mismatch. A cluster that fails the report's rules is reported as
// a mismatch on its status too: the report stays Ready with no cluster.
func observeCluster(o *outcome, c delivery.ProvisionIntentChange, obj *unstructured.Unstructured, env string) {
	if !produces(c.ProvisionChange) || o.phase != evidence.PhaseReady {
		return
	}
	cluster, missing := clusterOf(obj, c.Namespace, env)
	if cluster != nil && cluster.Validate() != nil {
		cluster, missing = nil, []string{"status.cluster"}
	}
	o.cluster = cluster
	o.mismatches = append(o.mismatches, missing...)
	o.mismatches = o.mismatches[:min(len(o.mismatches), evidence.MaxProvisionMismatches)]
}
