package cli

import (
	"context"
	"net/http"

	"github.com/trianalab/pacto/v4/internal/app"
	"github.com/trianalab/pacto/v4/internal/authn"
	"github.com/trianalab/pacto/v4/pkg/dashboard"
	"github.com/trianalab/pacto/v4/pkg/delivery"
	"github.com/trianalab/pacto/v4/pkg/refusal"
)

// adoptionResources is the resource each declaring kind is listed as.
var adoptionResources = map[string]authn.ResourceAttributes{
	delivery.KindApplication:   {Group: "argoproj.io", Resource: "applications"},
	delivery.KindKustomization: {Group: "kustomize.toolkit.fluxcd.io", Resource: "kustomizations"},
	delivery.KindHelmRelease:   {Group: "helm.toolkit.fluxcd.io", Resource: "helmreleases"},
}

// adoptions lists the declared adoptions of namespace as r's reader may list
// them: in local mode with the kubeconfig user's own client; shared, with
// the dashboard's client and a review of the reader (signed in, else the
// anonymous user, as the fleet views) per kind and namespace.
func (id *dashboardIdentity) adoptions(r *http.Request, namespace string) (*delivery.AdoptionList, error) {
	dyn, err := id.newClient(id.cluster)
	if err != nil {
		return nil, err
	}
	q := app.AdoptionsQuery{Namespace: namespace}
	if !id.auth.Local() {
		if id.viewer == nil {
			return nil, dashboard.Refuse(http.StatusForbidden, refusal.LoginNotConfigured, "this shared dashboard reviews nobody's access, so it lists no adoptions")
		}
		p := authn.Anonymous
		if st := id.state(r.Context()); st.SignedIn {
			p = st.Person
		}
		q.May = func(ctx context.Context, kind, ns string) (bool, error) {
			return id.viewer.MayList(ctx, p, "", ns, adoptionResources[kind], "list")
		}
	}
	return (&app.Delivery{Dynamic: dyn, Now: id.now}).Adoptions(r.Context(), q)
}
