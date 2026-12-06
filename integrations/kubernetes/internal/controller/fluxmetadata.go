/*
Copyright 2026.

Licensed under the MIT License.
See LICENSE file in the project root for full license text.
*/

package controller

import (
	"context"
	"encoding/json"
	"strings"

	appsv1 "k8s.io/api/apps/v1"
	"k8s.io/client-go/openapi"
	"sigs.k8s.io/controller-runtime/pkg/client"

	"github.com/trianalab/pacto/v4/pkg/fleet"
)

// helmReleasePath is the OpenAPI v3 discovery path of the HelmRelease API Pacto applies charts through.
const helmReleasePath = "apis/helm.toolkit.fluxcd.io/v2"

// MinimumFlux is the oldest Flux release Pacto supports: the one the chart vendors and every kind
// scenario tests (files/flux/VERSION). Its HelmRelease and Kustomization both serve spec.commonMetadata,
// through which Pacto labels what a Stage applies with its environment.
const MinimumFlux = "2.10.1"

// HelmCommonMetadata says why the HelmRelease the cluster serves cannot label what a chart applies with
// its environment, "" when its schema has spec.commonMetadata (or no HelmRelease is served, so no chart
// Stage applies anything). It reads the schema through OpenAPI v3 discovery, which every authenticated
// client may read, and names the Flux it runs by the image of flux-system/helm-controller. A schema it
// cannot read is a reason too: a missing field is never assumed present.
// ponytail: read on every call, only for an unlabelled workload a chart Stage applies; cache if it costs.
func HelmCommonMetadata(oc openapi.Client, r client.Reader) func(context.Context) string {
	return func(ctx context.Context) string {
		has, err := helmReleaseHasCommonMetadata(oc)
		switch {
		case err != nil:
			return "Pacto could not read whether the cluster's HelmRelease serves spec.commonMetadata (" + err.Error() +
				"), so what a chart applies may carry no environment label; label the Pacto " + fleet.TargetEnvironmentLabel
		case has:
			return ""
		}
		return "the cluster's Flux (" + fluxVersion(ctx, r) + ") serves a HelmRelease without spec.commonMetadata, " +
			"so what a chart applies carries no environment label; upgrade Flux to " + MinimumFlux +
			" or later, or label the Pacto " + fleet.TargetEnvironmentLabel
	}
}

// helmReleaseHasCommonMetadata reports whether the served HelmRelease schema has spec.commonMetadata;
// true when no HelmRelease is served.
func helmReleaseHasCommonMetadata(oc openapi.Client) (bool, error) {
	paths, err := oc.Paths()
	if err != nil {
		return false, err
	}
	gv, ok := paths[helmReleasePath]
	if !ok {
		return true, nil
	}
	raw, err := gv.Schema("application/json")
	if err != nil {
		return false, err
	}
	type props struct {
		Properties map[string]json.RawMessage `json:"properties"`
		GVK        []struct {
			Kind string `json:"kind"`
		} `json:"x-kubernetes-group-version-kind"`
	}
	var doc struct {
		Components struct {
			Schemas map[string]props `json:"schemas"`
		} `json:"components"`
	}
	if err := json.Unmarshal(raw, &doc); err != nil {
		return false, err
	}
	for _, s := range doc.Components.Schemas {
		if len(s.GVK) == 0 || s.GVK[0].Kind != "HelmRelease" {
			continue
		}
		var spec props
		_ = json.Unmarshal(s.Properties["spec"], &spec) // an absent or unreadable spec has no commonMetadata
		_, has := spec.Properties["commonMetadata"]
		return has, nil
	}
	return false, nil
}

// fluxVersion names the Flux the cluster runs by the image of flux-system/helm-controller.
func fluxVersion(ctx context.Context, r client.Reader) string {
	d := &appsv1.Deployment{}
	if err := r.Get(ctx, client.ObjectKey{Namespace: "flux-system", Name: "helm-controller"}, d); err != nil ||
		len(d.Spec.Template.Spec.Containers) == 0 {
		return "an unknown version: flux-system/helm-controller could not be read"
	}
	image, _, _ := strings.Cut(d.Spec.Template.Spec.Containers[0].Image, "@")
	return "helm-controller " + image[strings.LastIndex(image, ":")+1:]
}
