package dashboard

import (
	"context"
	"errors"
	"net/http"
	"strings"

	"github.com/danielgtaylor/huma/v2"

	"github.com/trianalab/pacto/v5/pkg/delivery"
	"github.com/trianalab/pacto/v5/pkg/refusal"
)

// registerClusterOperations registers the member cluster list when this
// host reads join requests from a registry.
func (s *Server) registerClusterOperations(api huma.API) {
	if s.opts.ClusterJoins == nil {
		return
	}
	huma.Register(api, huma.Operation{
		OperationID: "get-fleet-clusters",
		Method:      http.MethodGet,
		Path:        "/api/fleet/clusters",
		Summary:     "List the member clusters of this hub",
		Description: "The clusters that publish to this hub's registry and where each stands: approved members, pending clusters " +
			"with why they are pending and removed members, as pacto cluster list and pacto_fleet_clusters answer. A signed-in reader " +
			"who may not approve clusterjoins sees the approved members only; the rest are counted in hidden, and the candidate clusters " +
			"the hub's GitOps and cluster managers know in hiddenCandidates. A candidate is matched to a member only by a UID it states. Approving is a " +
			"person's signed decision with pacto cluster approve.",
		Tags:   []string{"Fleet"},
		Errors: []int{http.StatusBadGateway},
	}, s.getClusters)
	huma.Register(api, huma.Operation{
		OperationID: "fleet-cluster-approve", Method: http.MethodPost, Path: "/api/fleet/clusters/{uid}/approval",
		DefaultStatus: http.StatusCreated, Summary: "Approve a pending member cluster",
		Description: "Records the signed-in person's approval of the pending member uid under exactly the key they checked, signed as them, " +
			"as pacto cluster approve does. Never served in local mode or to agents; a snapshot that names another key by then is refused " +
			"with PlanStale, and a host without a person's signing refuses with PersonSigningUnavailable and the command that signs it.",
		Tags: []string{"Fleet"}, Errors: []int{http.StatusForbidden, http.StatusNotFound, http.StatusConflict, http.StatusNotImplemented, http.StatusBadGateway},
	}, s.approveCluster)
	if s.opts.ClusterInstall == nil {
		return
	}
	huma.Register(api, huma.Operation{
		OperationID: "get-fleet-clusters-install",
		Method:      http.MethodGet,
		Path:        "/api/fleet/clusters/install",
		Summary:     "Download the install of the Pacto chart on every member",
		Description: "The Argo CD ApplicationSet (from=argocd) or Flux HelmReleases (from=flux) that install the Pacto chart on every " +
			"cluster the engine reaches, or the helm install a person runs against one member (from=helm), all three from one record " +
			"pinned to the same chart version, as pacto cluster install prints them. The values are only registry: set hub.url with " +
			"pacto cluster install --hub-url. Pacto writes nothing to Git and applies nothing; deleting the files never uninstalls " +
			"Pacto from a member. Only for a reader who may approve clusterjoins.",
		Tags:   []string{"Fleet"},
		Errors: []int{http.StatusForbidden, http.StatusUnprocessableEntity, http.StatusBadGateway},
		Responses: map[string]*huma.Response{"200": {Description: "The install as YAML, an attachment",
			Content: map[string]*huma.MediaType{"application/yaml": {Schema: &huma.Schema{Type: huma.TypeString}}}}},
	}, s.getClusterInstall)
}

type clusterInstallInput struct {
	From string `query:"from" required:"true" enum:"argocd,flux,helm" doc:"the engine that applies the install, or helm for the command a person runs against one member, pinned to the same chart version"`
}

type clusterInstallOutput struct {
	ContentType        string `header:"Content-Type"`
	ContentDisposition string `header:"Content-Disposition"`
	Body               []byte
}

// getClusterInstall answers the install for in.From to a reader the
// member list lets approve clusterjoins.
func (s *Server) getClusterInstall(ctx context.Context, in *clusterInstallInput) (*clusterInstallOutput, error) {
	l, err := s.opts.ClusterJoins(ctx)
	switch {
	case err != nil:
		return nil, huma.Error502BadGateway("the member clusters could not be read from the registry: " + refusal.Cause(ctx, err))
	case !l.CanApprove:
		return nil, huma.Error403Forbidden("the member install is for those who may approve clusterjoins")
	}
	b, err := s.opts.ClusterInstall(ctx, in.From)
	switch {
	case errors.As(err, new(HubReadError)):
		return nil, huma.Error502BadGateway("the hub could not be read for the member install: " + refusal.Cause(ctx, err))
	case errors.Is(err, delivery.ErrNoChartVersion):
		return nil, huma.Error422UnprocessableEntity("the hub's operator advertises no chart version: run pacto cluster install --from " + in.From + " --chart-version <version>")
	case err != nil:
		return nil, huma.Error422UnprocessableEntity("the member install could not be generated: " + err.Error())
	}
	return &clusterInstallOutput{ContentType: "application/yaml",
		ContentDisposition: `attachment; filename="pacto-members-` + in.From + `.yaml"`, Body: b}, nil
}

// HubReadError is a ClusterInstall failure to read the hub (its API server,
// detection or candidates), which the request could not have avoided.
type HubReadError struct{ Err error }

func (e HubReadError) Error() string { return e.Err.Error() }
func (e HubReadError) Unwrap() error { return e.Err }

// ClusterApprover is a DeliveryAPI that records a person's approval of the
// pending member uid under the key keyID, signed as them, with the display
// name name ("" keeps the member's), and answers the record it wrote. A host
// with no person's signing does not implement it: the person runs
// pacto cluster approve instead.
type ClusterApprover interface {
	ApproveCluster(ctx context.Context, uid, keyID, name string) (record string, err error)
}

type clusterApproveInput struct {
	UID  string `path:"uid" maxLength:"128" doc:"The pending member's cluster UID"`
	Body struct {
		KeyID string `json:"keyID" pattern:"^sha256:[0-9a-f]{64}$" doc:"The key the person checked against the member's own snapshotKeyID"`
		Name  string `json:"name,omitempty" pattern:"^[a-z0-9]([-a-z0-9]{0,61}[a-z0-9])?$" doc:"The display name to approve it as; empty keeps the member's"`
	}
}

type clusterApproveOutput struct {
	Body struct {
		Record string `json:"record" doc:"The signed join approval the approval was written as"`
	}
}

// approveCluster signs a person's approval of a pending member: the same
// session rule as a decision, never an agent, only a reader the hub lets
// approve clusterjoins, and only under the key the member's snapshot names.
func (s *Server) approveCluster(ctx context.Context, in *clusterApproveInput) (*clusterApproveOutput, error) {
	l, err := s.opts.ClusterJoins(ctx)
	if err != nil {
		return nil, huma.Error502BadGateway("the member clusters could not be read from the registry: " + err.Error())
	}
	var m *delivery.ClusterJoinState
	for i := range l.Clusters {
		if l.Clusters[i].UID == in.UID {
			m = &l.Clusters[i]
		}
	}
	cmd := clusterApproveCommand(in, l.Repository)
	if err := s.decisionSession(ctx, cmd); err != nil {
		return nil, err
	}
	switch {
	case !l.CanApprove:
		return nil, Refuse(http.StatusForbidden, refusal.NotPermitted, "the hub does not allow you to approve clusterjoins")
	case m == nil:
		return nil, huma.Error404NotFound("the hub reads no cluster " + in.UID)
	case m.State != delivery.JoinPending:
		return nil, Refuse(http.StatusConflict, refusal.PlanStale, "cluster "+in.UID+" is "+string(m.State)+", not pending: read it again")
	case "sha256:"+m.KeyID != in.Body.KeyID:
		return nil, Refuse(http.StatusConflict, refusal.PlanStale, "the member's snapshot names another key than the one you checked: read it again")
	}
	if r := l.NameTaken("name", in.UID, in.Body.Name); r != nil {
		return nil, Refuse(http.StatusConflict, r.Code, r.Message)
	}
	api, err := s.deliveryFor(ctx)
	if err != nil {
		return nil, err
	}
	caller, err := api.WhoAmI(ctx)
	if err != nil {
		return nil, err
	}
	if !caller.Policy.IsHuman(caller.Identity) {
		return nil, Refuse(http.StatusForbidden, refusal.AgentsMayNotApprove, "agents cannot approve a member cluster: the apiserver says "+caller.User+" is an agent")
	}
	a, ok := deliveryAs[ClusterApprover](api)
	if !ok {
		return nil, Refuse(http.StatusNotImplemented, refusal.PersonSigningUnavailable, "this dashboard signs no join approval as you: run "+cmd)
	}
	rec, err := a.ApproveCluster(ctx, in.UID, in.Body.KeyID, in.Body.Name)
	if err != nil {
		return nil, err
	}
	out := &clusterApproveOutput{}
	out.Body.Record = rec
	return out, nil
}

// clusterApproveCommand is the pacto cluster approve command that signs the
// same approval from a terminal.
func clusterApproveCommand(in *clusterApproveInput, repository string) string {
	cmd := "pacto cluster approve " + in.UID + " --key " + in.Body.KeyID
	if in.Body.Name != "" {
		cmd += " --name " + in.Body.Name
	}
	if repository != "" {
		cmd += " --registry " + strings.TrimSuffix(repository, "/"+delivery.TargetSnapshotRepository)
	}
	return cmd
}

type clustersOutput struct {
	Body delivery.ClusterJoinList
}

func (s *Server) getClusters(ctx context.Context, _ *struct{}) (*clustersOutput, error) {
	l, err := s.opts.ClusterJoins(ctx)
	if err != nil {
		return nil, huma.Error502BadGateway("the member clusters could not be read from the registry: " + refusal.Cause(ctx, err))
	}
	return &clustersOutput{Body: l}, nil
}
