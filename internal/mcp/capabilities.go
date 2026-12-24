package mcp

import (
	"context"
	"strings"
	"time"

	mcpsdk "github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/trianalab/pacto/v5/pkg/block"
	"github.com/trianalab/pacto/v5/pkg/dashboard/productview"
	"github.com/trianalab/pacto/v5/pkg/delivery"
	"github.com/trianalab/pacto/v5/pkg/door"
	"github.com/trianalab/pacto/v5/pkg/fleet"
)

const capabilitiesInstructions = "Call pacto_capabilities to learn which modes this server serves, " +
	"whether delivery is enabled for you and whether writes are exposed."

// capabilitiesAnswer is what pacto_capabilities returns. fleet, impact,
// observed and delivery mean what they mean on the dashboard's
// /api/capabilities.
type capabilitiesAnswer struct {
	Modes     []string           `json:"modes"`
	Authoring []string           `json:"authoring"`
	Fleet     bool               `json:"fleet"`
	Impact    bool               `json:"impact"`
	Observed  bool               `json:"observed"`
	Delivery  bool               `json:"delivery"`
	Caller    capabilitiesCaller `json:"caller"`
	// Writes says whether this server exposes a write tool to the caller,
	// and WritesReason which ones, or why none (flow audit B14).
	Writes       bool      `json:"writes"`
	WritesReason string    `json:"writesReason"`
	Transport    string    `json:"transport"`
	AsOf         time.Time `json:"asOf"`
	// Installation is the one answer GET /api/capabilities gives too.
	Installation fleet.Installation `json:"installation"`
	// Door is the answer to "I have nothing yet" for every Where at a 0 USD
	// budget, as pacto bootstrap and GET /api/door give it, on a server that
	// reaches no installation; DoorError says why it could not be read.
	Door      []door.Answer `json:"door,omitempty"`
	DoorError string        `json:"doorError,omitempty"`
}

// capabilitiesCaller says who calls and how Pacto knows: user is observed
// (the apiserver reviewed it) only with callerSource reviewed. class is
// inferred from the identity policy, from its defaults when policyError says
// the policy could not be read; both are present only with delivery, with
// classAsOf, when they were read (at startup over stdio, where the write
// tools also follow that class; pacto_delivery_caller reads it live).
type capabilitiesCaller struct {
	User         string               `json:"user"`
	CallerSource string               `json:"callerSource"`
	Class        *delivery.ActorClass `json:"class,omitempty"`
	PolicyError  *string              `json:"policyError,omitempty"`
	ClassAsOf    *time.Time           `json:"classAsOf,omitempty"`
	// FleetOnly is a caller whose token reads the fleet only; Hint says how
	// to get a token that also reaches the cluster.
	FleetOnly bool   `json:"fleetOnly,omitempty"`
	Hint      string `json:"hint,omitempty"`
}

// registerCapabilitiesTool adds pacto_capabilities, which reports what this
// server serves to the caller.
func registerCapabilitiesTool(server *mcpsdk.Server, a Authoring, m Modes) {
	addTool(server, &mcpsdk.Tool{
		Name:        "pacto_capabilities",
		Annotations: readOnly(false),
		Description: "Report what this server serves: its modes (fleet, delivery, bundle or publish), the contract tools it offers, " +
			"whether fleet, impact, observed edges and delivery are available, who you are to it (caller.user with callerSource " +
			"reviewed, token or local; with delivery your class, whether the identity policy was read and classAsOf, when the class was read; " +
			"fleetOnly, with a hint, when your token reads the fleet only), whether writes are " +
			"exposed (delivery propose and cancel for you, a bundle's mutating operations, pacto_publish or declaration drafts) with writesReason naming them or why there are none, the transport " +
			"and how the installation runs (profile, registry, delivery and its appliers, provisioning engine, clusters and MCP, each with source and asOf). " +
			"With no installation reachable, door answers \"I have nothing yet\" for each place to run at a 0 USD budget: the rung, the recipe, the estimate, the risks and the one primary command; a rung 1 primary only plans, and none runs a plan. " +
			"A null installation value is unknown, never a no. Read-only.",
		InputSchema: map[string]any{"type": "object"},
	}, func(ctx context.Context, req *mcpsdk.CallToolRequest, _ map[string]any) (*mcpsdk.CallToolResult, any, error) {
		out, err := capabilities(ctx, req, a, m)
		if err != nil {
			return nil, nil, err
		}
		r, err := jsonResult(out)
		return r, nil, err
	})
}

func capabilities(ctx context.Context, req *mcpsdk.CallToolRequest, a Authoring, m Modes) (capabilitiesAnswer, error) {
	out := capabilitiesAnswer{Modes: []string{}, Authoring: append(authoringNames(a), blockToolNames(m.Blocks)...), Transport: m.Transport, AsOf: time.Now().UTC()}
	out.Caller.User, out.Caller.CallerSource = callerOf(ctx, req)
	out.Caller.FleetOnly, out.Caller.Hint = m.FleetOnlyHint != "", m.FleetOnlyHint
	if out.Caller.CallerSource == "token" {
		// A token subject is not a name the apiserver confirmed.
		out.Caller.User = "unknown"
	}
	in := fleet.InstallationInput{MCPServed: true, MCPSource: "this MCP server, over " + m.Transport, DeliveryHidden: m.DeliveryHidden, Now: time.Now().UTC()}
	var q *fleet.Query
	if f := m.Fleet; f != nil {
		var err error
		if q, err = viewQuery(ctx, req, f.Src, f.Opts.View); err != nil {
			return out, err
		}
		out.Modes = append(out.Modes, "fleet")
		out.Fleet, out.Impact, out.Observed = true, f.Opts.Impact != nil, q.HasObserved()
		fleetInstallation(ctx, f.Opts, &in)
	}
	var writes []string
	if d := m.Delivery; d != nil {
		out.Modes = append(out.Modes, "delivery")
		out.Delivery = true
		if d.Writes {
			writes = append(writes, "delivery propose and cancel for you")
		}
		in.DeliveryWired, in.DeliveryProbed = true, d.Installed != nil
		if d.Installed != nil {
			// As the dashboard: a probe that fails is not proof of absence.
			// installation keeps the raw answer.
			in.DeliveryInstalled, in.DeliveryErr = d.Installed(ctx)
			if d.InstalledAt != nil {
				in.DeliveryAsOf = d.InstalledAt().UTC()
			}
			out.Delivery = in.DeliveryInstalled || in.DeliveryErr != nil
		}
		at := d.CallerAt.UTC()
		out.Caller.Class, out.Caller.PolicyError, out.Caller.ClassAsOf = &d.Caller.Class, &d.Caller.PolicyErr, &at
	}
	if b := m.Bundle; b != nil {
		out.Modes = append(out.Modes, "bundle")
		if b.Opts.AllowWrites {
			writes = append(writes, "the bundle's mutating operations")
		}
	}
	if m.publish {
		out.Modes = append(out.Modes, "publish")
		writes = append(writes, "pacto_publish, which pushes to the registry")
	}
	if localWrites(m) {
		writes = append(writes, "the block tools, whose every write is a draft a person accepts")
	}
	out.Writes, out.WritesReason = len(writes) > 0, "this server exposes no write tool to you"
	if out.Writes {
		out.WritesReason = "you may write with " + strings.Join(writes, ", ")
	}
	out.Installation = q.Installation(in)
	out.Door, out.DoorError = capabilitiesDoor(ctx, m)
	return out, nil
}

// capabilitiesDoor is the door of a server that reaches no installation (no
// fleet, no delivery): every Where at a 0 USD budget, or why it could not
// be read.
func capabilitiesDoor(ctx context.Context, m Modes) ([]door.Answer, string) {
	if m.Door == nil || m.Fleet != nil || m.Delivery != nil {
		return nil, ""
	}
	out, err := door.Answers("", 0, door.Currency, func() ([]block.Block, error) { return m.Door(ctx) }, time.Now())
	if err != nil {
		return nil, err.Error()
	}
	return out, ""
}

// localWrites reports the writes that need no fleet or delivery: the block
// tools write when allowed.
func localWrites(m Modes) bool {
	return m.Blocks != nil && m.Blocks.Writes
}

// fleetInstallation is what a fleet server adds to in: what the operator
// was configured with and the pending member clusters the caller may see.
func fleetInstallation(ctx context.Context, opts FleetOptions, in *fleet.InstallationInput) {
	if cfg := opts.InstallationConfig; cfg != nil {
		d, st := cfg(ctx)
		in.Declared, in.DeclaredState = d, &st
	}
	if c := opts.Clusters; c != nil {
		l, err := c(ctx)
		productview.InstallationPending(ctx, in, l, err)
	}
}

// authoringNames are the contract tools registerTools adds for a.
func authoringNames(a Authoring) []string {
	if a.Remote {
		return []string{"pacto_schema"}
	}
	return []string{"pacto_edit", "pacto_check", "pacto_schema"}
}
