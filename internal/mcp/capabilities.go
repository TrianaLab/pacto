package mcp

import (
	"cmp"
	"context"
	"strings"
	"time"

	mcpsdk "github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/trianalab/pacto/v5/pkg/block"
	"github.com/trianalab/pacto/v5/pkg/dashboard/productview"
	"github.com/trianalab/pacto/v5/pkg/delivery"
	"github.com/trianalab/pacto/v5/pkg/door"
	"github.com/trianalab/pacto/v5/pkg/fleet"
	"github.com/trianalab/pacto/v5/pkg/refusal"
)

const capabilitiesInstructions = "Call pacto_capabilities to learn which modes this server serves, " +
	"whether delivery is enabled for you and whether writes are exposed."

// capabilitiesAnswer is what pacto_capabilities returns. fleet, impact,
// observed and delivery mean what they mean on the dashboard's
// /api/capabilities.
type capabilitiesAnswer struct {
	Modes     []string `json:"modes"`
	Authoring []string `json:"authoring"`
	Fleet     bool     `json:"fleet"`
	// FleetSource says how the fleet was turned on and what it reads, so a
	// fleet the person never passed --fleet for is no surprise (cold test
	// r15 M21).
	FleetSource string             `json:"fleetSource,omitempty"`
	Impact      bool               `json:"impact"`
	Observed    bool               `json:"observed"`
	Delivery    bool               `json:"delivery"`
	Caller      capabilitiesCaller `json:"caller"`
	// Writes says whether this server exposes a write tool to the caller,
	// and WritesReason which ones, or why none (flow audit B14);
	// Caller.ProposesDelivery is whether the caller may propose and cancel
	// delivery operations (cold test 5, C22).
	Writes       bool      `json:"writes"`
	WritesReason string    `json:"writesReason"`
	Transport    string    `json:"transport"`
	AsOf         time.Time `json:"asOf"`
	// Installation is the one answer GET /api/capabilities gives too.
	Installation fleet.Installation `json:"installation"`
	// Registry is the registry the block tools read when a call names
	// none; nil when this server knows none, and RegistrySource then says
	// to ask the person (cold test r2 B7).
	Registry       *string `json:"registry"`
	RegistrySource string  `json:"registrySource"`
	// WritesSummary says in one sentence what writes,
	// caller.proposesDelivery and registry mean together for the caller (cold test r3 C14).
	WritesSummary string `json:"writesSummary"`
	// RestartAs, on a server that lacks the fleet or delivery, is the one
	// command to ask the person for (cold test r3 B6).
	RestartAs string `json:"restartAs,omitempty"`
	// DeliveryReason says why delivery is false on a server that serves the
	// delivery tools (cold test 9, M19): the mode is on, the cluster has none.
	DeliveryReason string `json:"deliveryReason,omitempty"`
	// Door is the answer to "I have nothing yet" for every Where at a 0 USD
	// budget, as pacto bootstrap and GET /api/door give it, on a server that
	// reaches no installation; DoorError says why it could not be read.
	Door      []door.Answer `json:"door,omitempty"`
	DoorError string        `json:"doorError,omitempty"`
	// Tasks is every task the builder does with the tool that does it and
	// whether this server serves that tool, and ToolFamilies every tool
	// family with the pacto mcp flag that serves it (cold test 9, B7).
	Tasks        []capabilityTask `json:"tasks"`
	ToolFamilies string           `json:"toolFamilies"`
}

// capabilityTask is one builder task as pacto_capabilities answers it.
type capabilityTask struct {
	block.Task
	Served bool `json:"servedHere"`
}

// deliveryAbsent is what deliveryReason says when the delivery tools are
// served and the cluster has no Pacto delivery.
// It is the sentence every delivery tool refuses with (refusal.DeliveryAbsent).
const deliveryAbsent = "this server serves the delivery tools, but " + refusal.DeliveryAbsentMessage +
	", so every delivery tool that reads the cluster refuses " + string(refusal.DeliveryNotInstalled)

// registryUnknown is what pacto_capabilities says of a registry this
// server does not know.
const registryUnknown = "unknown here: ask the person for the registry their services are published to (host/path, such as ghcr.io/acme) and pass it as registry, " +
	"or ask them to restart this server with --registry <host/path>, or with --fleet --detected k8s:<namespace>/<release>-detected to read the installation's"

// registryOf is the registry the block tools of a server with modes m
// default to and where it comes from: --registry, else the registry the
// installation inst declares, else none.
func registryOf(m Modes, inst fleet.Installation) (*string, string) {
	if m.Blocks != nil && m.Blocks.Registry != "" {
		r := m.Blocks.Registry
		return &r, "this server's --registry"
	}
	if v := inst.Registry.Value; v != nil && *v != "" {
		return v, inst.Registry.Source
	}
	return nil, registryUnknown
}

// capabilitiesCaller says who calls and how Pacto knows: user is observed
// (the apiserver reviewed it) only with callerSource reviewed. class is
// inferred from the identity policy, from its defaults when policyError says
// the policy could not be read; both are present only with delivery, with
// classAsOf, when they were read (at startup over stdio, where the write
// tools also follow that class; pacto_delivery_caller reads it live).
type capabilitiesCaller struct {
	User             string               `json:"user"`
	CallerSource     string               `json:"callerSource"`
	Class            *delivery.ActorClass `json:"class,omitempty"`
	PolicyError      *string              `json:"policyError,omitempty"`
	ClassAsOf        *time.Time           `json:"classAsOf,omitempty"`
	ProposesDelivery bool                 `json:"proposesDelivery"`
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
			"fleetOnly, with a hint, when your token reads the fleet only), writes (whether this server exposes any write: block drafts, " +
			"pacto_publish, a bundle's mutating operations or delivery) with writesReason naming them or why there are none, " +
			"caller.proposesDelivery (whether you may propose and cancel delivery operations, from your class; false without delivery), the transport " +
			"and how the installation runs (profile, registry, delivery and its appliers, provisioning engine, clusters and MCP, each with source and asOf). " +
			"With no installation reachable, door answers \"I have nothing yet\" for each place to run at a 0 USD budget: the rung, the recipe, the estimate, the risks and the one primary command; a rung 1 primary only plans, and none runs a plan. " +
			"registry is the registry pacto_block_list, pacto_block_get and pacto_block_plan read when a call names none, with registrySource; " +
			"null when this server knows none, and then ask the person for it. writesSummary says what you may and may not write; restartAs, on a server with no fleet " +
			"or no delivery, is the command to ask the person for. A null installation value is unknown, never a no. Read-only.",
		InputSchema: map[string]any{"type": "object"},
	}, func(ctx context.Context, req *mcpsdk.CallToolRequest, _ map[string]any) (*mcpsdk.CallToolResult, any, error) {
		out, err := capabilities(ctx, req, a, m)
		// servedHere reads what this server lists, the one record tools/list,
		// the instructions and the agent context read (unified audit R5-38)
		out.Tasks = tasksServed(servedNames(ctx, server))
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
		out.FleetSource = fleetSource(f)
		fleetInstallation(ctx, f.Opts, &in)
	}
	var writes []string
	if d := m.Delivery; d != nil {
		writes = deliveryCapabilities(ctx, d, &out, &in)
	} else if m.DeliveryUnserved != "" {
		out.DeliveryReason = m.DeliveryUnserved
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
	out.Installation = q.Installation(in)
	unreachable := settleWrites(ctx, m, &out, writes)
	whatToAsk(&out, m, unreachable)
	out.ToolFamilies = ToolFamilyModes()
	out.Door, out.DoorError = capabilitiesDoor(ctx, m)
	return out, nil
}

// settleWrites sets whether out may write, and why, from writes and the
// block tools' registry, and returns why that registry did not answer ("" when
// it answered or none was read).
func settleWrites(ctx context.Context, m Modes, out *capabilitiesAnswer, writes []string) string {
	// the block tools write only at a registry: writes reads the registry
	// this answer names, never true beside registry null (unified audit R6-38)
	reg, _ := registryOf(m, out.Installation)
	// writes and completeness come from a live read of that registry, never
	// from a flag alone (unified audit R13-36, RC19): one that does not
	// answer takes no write
	unreachable := ""
	if localWrites(m) && reg != nil {
		unreachable = registryUnreachable(ctx, m.Blocks.Kernel, *reg)
	}
	if localWrites(m) && reg != nil && unreachable == "" {
		writes = append(writes, "the block tools, whose every write is a draft a person accepts")
	}
	out.Writes, out.WritesReason = len(writes) > 0, "this server exposes no write tool to you"
	switch {
	case out.Writes:
		out.WritesReason = "you may write with " + strings.Join(writes, ", ")
	case unreachable != "":
		out.WritesReason = "the block tools write drafts at " + *reg + ", which did not answer (" + unreachable + "): ask the person to check its address and credentials"
	case localWrites(m):
		out.WritesReason = "the block tools write drafts a person accepts only at a registry, and this server knows none: pass registry on each call"
	}
	return unreachable
}

// fleetSource is how the fleet f was turned on and the index it reads.
func fleetSource(f *FleetMode) string {
	s := "--fleet"
	if f.TurnedOnBy != "" {
		s = f.TurnedOnBy + ", which turns on the fleet reads without --fleet"
	}
	if f.Index != "" {
		s += "; it reads every service the organization index " + f.Index + " lists"
	}
	return s
}

// deliveryCapabilities fills in what the delivery mode d adds to out and in,
// and returns the writes it exposes to the caller.
func deliveryCapabilities(ctx context.Context, d *DeliveryMode, out *capabilitiesAnswer, in *fleet.InstallationInput) []string {
	var writes []string
	out.Modes = append(out.Modes, "delivery")
	out.Delivery, out.Caller.ProposesDelivery = true, d.Writes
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
		if !out.Delivery {
			out.DeliveryReason = deliveryAbsent
		}
	}
	at := d.CallerAt.UTC()
	out.Caller.Class, out.Caller.PolicyError, out.Caller.ClassAsOf = &d.Caller.Class, &d.Caller.PolicyErr, &at
	return writes
}

// whatToAsk fills in what out tells the caller to ask the person for: the
// registry the block tools read, the one sentence of what it may write and,
// on a server with no fleet or no delivery, the command to restart it as.
func whatToAsk(out *capabilitiesAnswer, m Modes, unreachable string) {
	out.Registry, out.RegistrySource = registryOf(m, out.Installation)
	if out.Installation.Registry.Value == nil && out.Registry != nil {
		// one registry on the answer: installation.registry is the same
		// value as registry, never null beside it (unified audit R5-38)
		at := out.AsOf
		out.Installation.Registry = fleet.InstallationRegistry{Value: out.Registry, Source: out.RegistrySource, AsOf: &at,
			Provenance: fleet.InstallationProvenanceHost, Completeness: fleet.InstallationComplete}
	}
	if unreachable != "" {
		out.Installation.Registry.Completeness = fleet.InstallationPartial // named, and read: it did not answer
	}
	out.WritesSummary = writesSummary(m, *out, unreachable)
	if m.Fleet == nil || m.Delivery == nil {
		out.RestartAs = RestartCommand(cmp.Or(deref(out.Registry), "<registry>"))
	}
}

// tasksServed is every builder task with whether s serves its tool.
func tasksServed(s func(string) bool) []capabilityTask {
	tasks := block.Tasks()
	out := make([]capabilityTask, len(tasks))
	for i, t := range tasks {
		out[i] = capabilityTask{Task: t, Served: s(t.Tool)}
	}
	return out
}

// deref is *p, "" for nil.
func deref(p *string) string {
	if p == nil {
		return ""
	}
	return *p
}

// writesSummary is the one sentence of what the caller may and may not
// write on a server with modes m that answered out.
func writesSummary(m Modes, out capabilitiesAnswer, unreachable string) string {
	var may []string
	switch {
	case localWrites(m) && out.Registry != nil && unreachable == "":
		may = append(may, "block drafts a person accepts")
	case localWrites(m) && out.Registry == nil:
		// no registry of its own is no "write nothing" (unified audit
		// R16-13): writes stays false until a call names one
		may = append(may, "block drafts a person accepts, once a call names the registry they go to")
	}
	if m.publish {
		may = append(may, "contract versions with pacto_publish")
	}
	if m.Bundle != nil && m.Bundle.Opts.AllowWrites {
		may = append(may, "the bundle's mutating operations")
	}
	s := "You may write nothing"
	if len(may) > 0 {
		s = "You may write " + strings.Join(may, ", ")
	}
	s += deliveryWritesClause(m, out)
	if localWrites(m) && out.Registry != nil && unreachable != "" {
		s += "; block plans and drafts need the registry " + *out.Registry + ", which did not answer, so ask the person to check its address and credentials"
	}
	if localWrites(m) && out.Registry == nil {
		s += "; this server knows no registry, so pass registry on each pacto_block_plan, pacto_block_list and pacto_block_get call (pacto_block_publish takes none)"
	}
	return s + "."
}

// deliveryWritesClause is the clause of the writes summary about proposing
// and cancelling delivery operations.
func deliveryWritesClause(m Modes, out capabilitiesAnswer) string {
	switch {
	case out.Caller.ProposesDelivery:
		return "; you may propose and cancel delivery operations, and a person approves them"
	case m.Delivery == nil:
		return "; you may not propose or cancel delivery operations, since this server serves no delivery"
	}
	return "; you may not propose or cancel delivery operations, since your class is not agent"
}

// registryUnreachable is why registry does not answer a one-row listing
// of its organization index through k, "" when it answers: the live probe
// writes and completeness read.
func registryUnreachable(ctx context.Context, k *block.Kernel, registry string) string {
	if k == nil {
		return ""
	}
	if _, err := k.List(ctx, block.ListQuery{Registry: registry, Limit: 1}); err != nil {
		if r, ok := refusal.As(err); ok && r.Code != refusal.RegistryUnreadable {
			return "" // a refusal about the listing, never about reaching the registry
		}
		return refusal.Cause(ctx, err)
	}
	return ""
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
