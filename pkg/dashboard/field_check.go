package dashboard

import (
	"context"
	"net/http"
	"strings"

	"github.com/danielgtaylor/huma/v2"

	"github.com/trianalab/pacto/v5/pkg/block"
	"github.com/trianalab/pacto/v5/pkg/contract"
	"github.com/trianalab/pacto/v5/pkg/dashboard/productview"
	"github.com/trianalab/pacto/v5/pkg/delivery"
	"github.com/trianalab/pacto/v5/pkg/fleet"
	"github.com/trianalab/pacto/v5/pkg/refusal"
	"github.com/trianalab/pacto/v5/pkg/validation"
)

// fieldCheckInput is one value and the field rule that judges it.
type fieldCheckInput struct {
	Body struct {
		Rule   validation.FieldRule `json:"rule" enum:"name,reason,selector,version,ociRef,chartRepo,chartRef,label,entity,pinnedRef,runsOn,quantity,lifetime" doc:"The field rule: name (a Kubernetes name), reason (the reason a record keeps), selector (a cluster label selector, label=value), version (a release version), ociRef (an OCI reference with its registry and repository), chartRepo (where a chart is pushed, oci://<registry>/<path>), chartRef (a Helm chart a wrap starts from, <repository>/<name>:<version> or oci://<host>/<path>/<name>:<version>), label (a label a person gives what they keep), entity (a team, cluster, environment, service or offering Pacto reads), pinnedRef (an OCI reference pinned by its sha256 digest), runsOn (where an environment runs: label=value or an environment offering pinned by digest), quantity (a Kubernetes resource quantity, such as 500m or 64Gi) or lifetime (days, 1d to 9999d)"`
		What   string               `json:"what" maxLength:"200" doc:"What the value names (a cluster, an environment) or what the reason answers (why you reject it); for entity, the kind: team, cluster, environment, service or offering"`
		Value  string               `json:"value" maxLength:"4096" doc:"The value as typed"`
		Path   string               `json:"path,omitempty" maxLength:"200" doc:"The field the refusal names; value when empty"`
		Held   []string             `json:"held,omitempty" maxItems:"1000" doc:"For name and label: the names a draft the person edits holds already, refused as taken (NameTaken)"`
		New    bool                 `json:"new,omitempty" doc:"For name: the value names a new cluster, offering, golden-path or service, so a name Pacto reads for that kind (the hub's members, the declared offerings, the golden paths, the fleet's services) is refused as taken (NameTaken)"`
		Accept string               `json:"accept,omitempty" maxLength:"253" doc:"For name: the offering a found revision offers, which the offering accepting it must be named; any other name is refused as the plan refuses it (OfferingMismatch)"`
	}
}

// FieldCheck is a field rule's verdict: none when the value holds.
type FieldCheck struct {
	Refusals []refusal.Refusal `json:"refusals" doc:"The rule's refusal of the value, at the path the request names; empty when it holds"`
}

type fieldCheckOutput struct{ Body FieldCheck }

// registerFieldCheck serves the field rules (pkg/validation CheckField), the
// same rules every write applies, so a form says a refusal as the value is
// typed and never keeps a copy of the rule (R15-forms). What a rule judges
// against that only the server reads (the hub's members, the entities of a
// kind) is read here, never sent by the form.
func (s *Server) registerFieldCheck(api huma.API) {
	huma.Register(api, huma.Operation{
		OperationID: "field-check", Method: http.MethodPost, Path: "/api/field-check", Tags: []string{"Blocks"},
		Summary:     "Check one value by a field rule",
		Description: "Judges one value by the field rule every write applies to it (a name, a reason, a version, a reference): its refusal with its code, or none. An entity is judged against what Pacto reads of its kind, and answers none when Pacto cannot read them. Writes nothing.",
	}, func(ctx context.Context, in *fieldCheckInput) (*fieldCheckOutput, error) {
		b := in.Body
		path := b.Path
		if path == "" {
			path = "value"
		}
		held := b.Held
		switch {
		case b.Rule == validation.RuleName && b.New:
			held = append(held, s.heldNames(ctx, b.What)...)
		case b.Rule == validation.RuleEntity:
			known := s.entityNames(ctx, b.What)
			if known == nil { // unread: a value is never refused on a guess
				return &fieldCheckOutput{Body: FieldCheck{Refusals: []refusal.Refusal{}}}, nil
			}
			held = known
		}
		refusals := append([]refusal.Refusal{}, validation.CheckField(b.Rule, path, b.What, b.Value, held...)...)
		// a new service is never given a name the fleet holds: the refusal names who owns it, so the person opens it or
		// picks another (#706 W3; the builder and the create page ask this one rule)
		if b.Rule == validation.RuleName && b.New && b.What == "service" && len(refusals) == 0 {
			if r := s.serviceTaken(ctx, path, b.Value); r != nil {
				refusals = append(refusals, *r)
			}
		}
		// an offering accepted from a found revision is named as the revision offers it: a rename is refused here by the
		// accept planners' one rule (block.OfferingNameMismatch), with the same code and words (#706)
		if r := block.OfferingNameMismatch(path, "inferred offering", b.Accept, b.Value); b.Rule == validation.RuleName && b.Accept != "" && r != nil && len(refusals) == 0 {
			refusals = append(refusals, *r)
		}
		return &fieldCheckOutput{Body: FieldCheck{Refusals: refusals}}, nil
	})
}

// heldNames are the names Pacto reads for what (a cluster, an offering, a
// golden-path), which a new one of that kind is never given: the hub and its
// members, the declared offerings, the golden paths. None when it reads none.
func (s *Server) heldNames(ctx context.Context, what string) []string {
	if what == "cluster" {
		if l, ok := s.clusterJoins(ctx); ok {
			return l.Names("")
		}
		return nil
	}
	in, ok := map[string]fleetEntitiesInput{
		"offering":    {Kinds: []string{"offering"}, Limit: 500},
		"golden-path": {Kinds: []string{"service"}, Template: fleet.TemplateOnly, Limit: 500},
	}[what]
	if !ok {
		return nil
	}
	l, _ := s.fleetLabels(ctx, in)
	var out []string
	for _, e := range l {
		if what != "offering" || e.OfferingProvenance == "declared" { // an offering Pacto only observes is no one's name yet
			out = append(out, e.Label)
		}
	}
	return out
}

// serviceTaken refuses v as the name of a new service when the fleet holds
// a service of that name (SameName), naming its owner, with Next.Service the
// service that holds it (the page the refusal opens); nil when it is free or
// Pacto reads no fleet.
func (s *Server) serviceTaken(ctx context.Context, path, v string) *refusal.Refusal {
	l, _ := s.fleetLabels(ctx, fleetEntitiesInput{Kinds: []string{"service"}, Name: strings.ToLower(strings.TrimSpace(v)), Limit: 20})
	for _, e := range l {
		if validation.SameName(e.Label, v) {
			who := ""
			if e.Owner != "" {
				who = ", owned by " + e.Owner
			}
			r := refusal.New(refusal.NameTaken, path, "The service "+strings.TrimSpace(v)+" already exists"+who+": open it or pick another name.")
			r.Next = &refusal.Call{Service: e.Label}
			return r
		}
	}
	return nil
}

// entityFleetKind maps an entity field's kind to the fleet entity kind its list
// reads.
var entityFleetKind = map[string]string{"team": "owner", "service": "service", "offering": "offering"}

// entityNames are the names an entity field of kind may name, read by the
// same routes its list reads (the fleet's owners, services and offerings,
// the hub and its approved members, Delivery's environments), and the
// caller's own teams for a team; nil when Pacto could not read them.
func (s *Server) entityNames(ctx context.Context, kind string) []string {
	switch kind {
	case "cluster":
		l, ok := s.clusterJoins(ctx)
		if !ok {
			return nil
		}
		names := []string{l.Hub.Name}
		for _, c := range l.Clusters {
			if c.State == delivery.JoinApproved {
				names = append(names, c.Name)
			}
		}
		return names
	case "environment":
		if s.opts.Delivery == nil {
			return nil
		}
		out, err := s.deliveryEnvironments(ctx, &environmentsInput{})
		if err != nil {
			return nil
		}
		return append([]string{}, out.Body.EnvironmentNames...)
	}
	fk, ok := entityFleetKind[kind]
	if !ok {
		return nil
	}
	l, q := s.fleetLabels(ctx, fleetEntitiesInput{Kinds: []string{fk}, Sort: "name", Limit: 500})
	if q == nil {
		return nil
	}
	names := []string{}
	for _, e := range l {
		if fk != "owner" || e.Services > 0 { // an owner only an older revision names owns nothing now
			names = append(names, e.Label)
		}
	}
	if me, _ := s.whoIsLooking(ctx, q); fk == "owner" {
		for _, t := range me.Teams {
			names = append(names, contract.TeamName(t.OwnerKey))
		}
	}
	return names
}

// clusterJoins is the hub's member list, and whether this host reads one.
func (s *Server) clusterJoins(ctx context.Context) (delivery.ClusterJoinList, bool) {
	if s.opts.ClusterJoins == nil {
		return delivery.ClusterJoinList{}, false
	}
	l, err := s.opts.ClusterJoins(ctx)
	return l, err == nil
}

// fleetLabels are the entities in lists, as the caller's fleet query
// answers it, and that query; a nil query when this host reads no fleet or
// cannot read it.
func (s *Server) fleetLabels(ctx context.Context, in fleetEntitiesInput) ([]productview.ProductRef, *fleet.Query) {
	if s.opts.Fleet == nil {
		return nil, nil
	}
	q, err := s.fleetQuery(ctx)
	var l *ProductEntityList
	if err == nil {
		l, err = s.fleetEntities(ctx, q, &in)
	}
	if err != nil {
		return nil, nil
	}
	return l.Entities, q
}
