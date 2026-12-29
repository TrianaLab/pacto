package mcp

import (
	"cmp"
	"context"
	"fmt"
	"io"
	"path/filepath"
	"slices"
	"strings"
	"time"

	mcpsdk "github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/trianalab/pacto/v5/pkg/block"
	"github.com/trianalab/pacto/v5/pkg/contract"
	"github.com/trianalab/pacto/v5/pkg/delivery"
	"github.com/trianalab/pacto/v5/pkg/fleet"
	"github.com/trianalab/pacto/v5/pkg/impact"
)

// Modes are the tool families one server serves beside the contract tools.
// Any combination may be set; a nil mode registers nothing and its
// instructions are left out.
type Modes struct {
	Fleet    *FleetMode
	Delivery *DeliveryMode
	Bundle   *BundleMode
	// Blocks serves the building-block tools over the kernel.
	Blocks *BlockMode
	// Door, when set, reads the signed recipe blocks pacto bootstrap runs:
	// a server that reaches no installation (no fleet, no delivery) answers
	// the door from them in pacto_capabilities.
	Door func(ctx context.Context) ([]block.Block, error)
	// Transport is how the server answers (stdio or http), as
	// pacto_capabilities reports it.
	Transport string
	// FleetOnlyHint, when set, is a server for callers whose token reads the
	// fleet only: pacto_capabilities says so and how to get more. Empty for
	// every server whose callers hold a credential.
	FleetOnlyHint string
	// DeliveryHidden: the host serves delivery, but not to this server's
	// callers (a fleet-only server), so installation does not read it as
	// absent.
	DeliveryHidden bool
	// DeliveryUnserved, when set, is why a server started with --delivery
	// serves no delivery tools (no cluster to read, with the kubeconfig's
	// error): pacto_capabilities answers it as deliveryReason (unified
	// audit V23).
	DeliveryUnserved string
	// State is what every server of this process shares (the snapshots
	// cursors read); nil builds one for this server alone.
	State *AgentState
	// Feedback, when set, records each pacto_feedback report as a run
	// record; nil keeps reports in the audit log only.
	Feedback *FeedbackSink
	// SessionID, when set, is the id of the one HTTP session this server
	// answers: the session guard picks it before the session opens.
	SessionID string
	// ToolGrant, when set, narrows each caller to the tools the
	// agent-access grant that names them lists (ToolNotGranted).
	ToolGrant ToolGrant
	// publish is set by NewPublishServer, the one server that serves it.
	publish bool
}

// FleetMode serves the read-only fleet tools over Src.
type FleetMode struct {
	Src  FleetQuerySource
	Opts FleetOptions
	// Live: some source reads a system that changes while the server runs
	// (Kubernetes, an Evidence Server, Mira or a registry). Only a live server
	// serves the change topics and lets an agent subscribe to them.
	Live bool
	// Refresh is how often a live server reads Src while an agent
	// subscribes; zero is 30 seconds.
	Refresh time.Duration
	// TurnedOnBy is the flag that turned the fleet on without --fleet
	// (--registry or a fleet source), "" for --fleet itself; Index is the
	// organization index it reads, "" for none. pacto_capabilities says
	// both (cold test r15 M21).
	TurnedOnBy, Index string
}

// DeliveryMode serves the delivery tools for one caller. Writes registers
// propose and cancel; Caller is who the apiserver said the caller is and how
// the identity policy classified them.
type DeliveryMode struct {
	API    DeliveryAPI
	Writes bool
	Caller delivery.Caller
	// Reads, when set, serves the delivery read tools (caller, inbox,
	// environments, autonomy, published and refusals) to readers and agents
	// alike.
	Reads DeliveryReads
	// CallerAt is when Caller was read: once at startup over stdio, per
	// request remotely.
	CallerAt time.Time
	// Installed, when set, asks whether the cluster serves the delivery API,
	// as the dashboard's /api/capabilities does; nil counts as served.
	Installed func(context.Context) (bool, error)
	// InstalledAt, when set, is when Installed last asked the cluster (it
	// caches its answer).
	InstalledAt func() time.Time
	// Refs, when set, lets the record tools read a record by its registry
	// reference. Only the local (stdio) server sets it: it reads with this
	// machine's registry credentials, which a remote caller must never
	// borrow.
	Refs RecordReader
}

// RecordReader reads one delivery record by its registry reference.
type RecordReader interface {
	RecordAt(ctx context.Context, ref string) (*delivery.RecordAt, error)
}

// BundleMode serves one bundle's generated operations and pacto_skill.
type BundleMode struct {
	Bundle *contract.Bundle
	Opts   CapabilityOptions
	Stderr io.Writer
}

// New builds one server: the contract tools a allows, then each active mode
// in m and pacto_capabilities. Pacto's own tools register before the bundle's,
// and the bundle cannot take a pacto_ name, so it never shadows one.
//
// A live fleet mode also serves the change topics and the subscribe
// handlers; any other server declares no subscription.
func New(version string, a Authoring, m Modes) (*mcpsdk.Server, error) {
	state := m.State
	if state == nil {
		state = NewAgentState()
	}
	opts := mcpsdk.ServerOptions{Instructions: instructionsFor(a, m)}
	if m.SessionID != "" {
		opts.GetSessionID = func() string { return m.SessionID }
	}
	var server *mcpsdk.Server
	var src FleetQuerySource
	live := m.Fleet != nil && m.Fleet.Live
	if m.Fleet != nil {
		src = pinnedSource(m.Fleet.Src, state.pinned, time.Now)
	}
	// A live server with delivery follows what its own agent proposed and
	// the refusals it may read, with its own credential.
	var dw *deliveryWatch
	if live && m.Delivery != nil {
		dw = newDeliveryWatch(m.Delivery.API, m.Delivery.Reads)
	}
	if live {
		state.hub.use(src, m.Fleet.Refresh)
		opts.SubscribeHandler, opts.UnsubscribeHandler = state.hub.subscribeHandlers(&server, m.Fleet.Opts.View, dw)
	}
	server = newBareServer(version, opts)
	serveRemote(server, m.Transport, m.ToolGrant)
	registerTools(server, a, editOptions(a, m))
	if m.Fleet != nil {
		registerFleetTools(server, src, fleetOptions(m), servedBy(a, m))
	}
	if live {
		topicResources(server, state.hub, src, m.Fleet.Opts.View, dw)
	}
	if m.Blocks != nil {
		registerBlockTools(server, m.Blocks.withInstallation(m.Fleet), state.blocks)
	}
	registerAgentFlows(server, src, m)
	if m.Delivery != nil {
		registerDelivery(server, m.Delivery.API, m.Delivery.Writes, m.Delivery.Refs, m.Delivery.Reads, dw)
		if m.Delivery.Reads != nil {
			registerDeliveryReads(server, m.Delivery.Reads)
		}
	}
	if m.Bundle != nil {
		if err := RegisterCapabilities(server, m.Bundle.Bundle, m.Bundle.Opts, m.Bundle.Stderr); err != nil {
			return nil, err
		}
	}
	registerFeedback(server, version, state.feedback, m.Feedback)
	registerCapabilitiesTool(server, a, m)
	server.AddReceivingMiddleware(unservedHints)
	return server, nil
}

// agentContextSentence points every server's agent at its agent context
// and the flow prompts, at when to call pacto_impact (block.RuleImpact;
// unservedHints says where it runs when this server does not serve it)
// and at pacto_feedback.
func agentContextSentence() string {
	prompts := make([]string, len(flowPrompts))
	for i, p := range flowPrompts {
		prompts[i] = p.prompt.Name + " (" + strings.ToLower(p.prompt.Title[:1]) + p.prompt.Title[1:] + ")"
	}
	return "Read " + agentContextURI + " for the model, the tools, the refusal codes and the safe flows. " +
		"Before a change of more than one step, read the prompt that matches it and follow its steps in order: " +
		strings.Join(prompts[:len(prompts)-1], ", ") + " and " + prompts[len(prompts)-1] + ". " +
		block.RuleImpact + " When a tool's answer did not help you, report it with pacto_feedback."
}

// registerAgentFlows adds what leads an agent through the common flows: the
// flow resources over src and m's delivery reads, the prompts and the agent
// context.
func registerAgentFlows(server *mcpsdk.Server, src FleetQuerySource, m Modes) {
	var view FleetView
	if m.Fleet != nil {
		view = m.Fleet.Opts.View
	}
	var reads DeliveryReads
	if m.Delivery != nil {
		reads = m.Delivery.Reads
	}
	registerFlows(server, src, view, reads)
	registerPrompts(server)
	registerAgentContext(server)
}

// instructionsFor opens with the agent context sentence, so a client that
// shows only the start of the instructions still points its agent at the
// flow prompts, pacto_impact and pacto_feedback, then joins the texts of the
// contract tools and of every active mode, in registration order.
func instructionsFor(a Authoring, m Modes) string {
	parts := []string{agentContextSentence(), baseFor(a)}
	if m.Blocks != nil {
		parts = append(parts, blockSentence(m.Blocks), block.TaskIndexMCP())
	}
	if m.Fleet != nil {
		parts = append(parts, fleetInstructions)
		if m.Fleet.Opts.Stats != nil {
			parts = append(parts, statsInstructions)
		}
		if m.Fleet.Opts.Audit != nil {
			parts = append(parts, auditInstructions)
		}
		if m.Fleet.Opts.Clusters != nil {
			parts = append(parts, clustersInstructions)
		}
	}
	if m.Delivery != nil {
		parts = append(parts, deliveryInstructions)
		if m.Delivery.Writes {
			parts = append(parts, deliveryWritesInstructions)
		}
		if m.Delivery.Reads != nil {
			parts = append(parts, deliveryReadsInstructions)
		}
	}
	if m.Bundle != nil {
		parts = append(parts, capabilityInstructions(m.Bundle.Bundle, m.Bundle.Opts))
	}
	if m.Fleet != nil && m.Fleet.Live {
		parts = append(parts, "Subscribe to "+strings.Join(topicURIs(), ", ")+" to be notified of what changes.")
	}
	return strings.Join(append(parts, capabilitiesInstructions), "\n\n")
}

// editOptions is what pacto_edit adds on a server with modes
// m: the edit's impact over the fleet snapshot (narrowed to the caller's view,
// as pacto_impact is) when m serves pacto_impact, and the tools a and m
// register. pacto_edit registers only over stdio, so the view has no token to
// read.
func editOptions(a Authoring, m Modes) EditOptions {
	opts := EditOptions{Served: servedBy(a, m)}
	if f := m.Fleet; f != nil && f.Opts.Impact != nil {
		opts.Impact = func(ctx context.Context, service, oldDir, newDir string) (*impact.Result, error) {
			q, err := viewQuery(ctx, nil, f.Src, f.Opts.View)
			if err != nil {
				return nil, err
			}
			// A local directory names no registry: the edit keys the service
			// the snapshot holds under that name, so its consumers are found
			// where a registry or cluster source put them.
			view, err := q.GetService(service)
			if err != nil {
				return nil, fmt.Errorf("the fleet snapshot cannot place %s: %w", service, err)
			}
			abs, _ := filepath.Abs(oldDir) //nolint:errcheck // fails only without a working directory
			res, err := f.Opts.Impact(ctx, q.SnapshotForSerialization(), ImpactRequest{OldRef: oldDir, NewRef: newDir, Domain: view.Service.Domain,
				NewDirName: filepath.Base(cmp.Or(abs, oldDir))})
			if err != nil || heldVersion(view, res.OldVersion) {
				return res, err
			}
			return unverified(res, "BASELINE_UNPUBLISHED", "the edit is compared with the contract on disk at "+res.OldVersion+
				", a version the fleet holds no revision of, so consumers may run another revision"), nil
		}
	}
	return opts
}

// heldVersion reports whether the fleet holds a revision of view's service at
// version. ponytail: a version match, since a registry digest and a working
// copy's content hash are never comparable; an edited copy that keeps a
// published version still reads as held.
func heldVersion(view *fleet.ServiceView, version string) bool {
	return slices.ContainsFunc(view.Revisions, func(r *fleet.ContractRevision) bool { return r.Version == version })
}

// fleetOptions are m's fleet options, finding Stages through its delivery
// API when it serves delivery.
func fleetOptions(m Modes) FleetOptions {
	fo := m.Fleet.Opts
	if m.Delivery != nil {
		fo.Stages = deliveryStages(m.Delivery.API)
	}
	return fo
}

// servedBy reports whether a server with contract tools a and modes m
// registers one of the tools an edit's chain or a next action names. A
// next action's pacto_block_plan declares, claims or accepts, which a
// server that plans only new contracts (Plans without Writes) refuses, so
// only a block server that writes counts for it.
func servedBy(a Authoring, m Modes) func(string) bool {
	authoring := authoringNames(a)
	return func(tool string) bool {
		switch tool {
		case "pacto_block_plan":
			return m.Blocks != nil && m.Blocks.Writes
		case "pacto_publish_plan", "pacto_publish":
			return m.publish
		case "pacto_delivery_operation_plan":
			return m.Delivery != nil
		case "pacto_impact":
			return m.Fleet != nil && m.Fleet.Opts.Impact != nil
		}
		return slices.Contains(authoring, tool) || slices.Contains(blockToolNames(m.Blocks), tool)
	}
}
