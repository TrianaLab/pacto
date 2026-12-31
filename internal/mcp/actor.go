package mcp

import (
	"context"
	"strings"
	"unicode"

	mcpsdk "github.com/modelcontextprotocol/go-sdk/mcp"
)

// Actor kinds, the delivery vocabulary (pkg/delivery ActorClass). Only the
// dashboard labels human "person".
const (
	ActorAgent   = "agent"
	ActorHuman   = "human"
	ActorUnknown = "unknown"
)

// AgentUserAgentPrefix starts the User-Agent of an HTTP request an agent
// sends: agent-<tool>.
const AgentUserAgentPrefix = "agent-"

// maxActorLabel bounds a client name or version on an audit line.
const maxActorLabel = 64

// actorKindOf says who drives the call and how that was told: an agent
// when the MCP client named itself (clientInfo in initialize, or in the
// request metadata of the stateless protocol) or the HTTP request carries
// User-Agent: agent-<tool>; else the class the apiserver review gave the
// caller (WithCallerClass), such as agent for a service account, with the
// User-Agent as the client name, since the stateless protocol keeps no
// session's clientInfo; unknown otherwise. It labels the audit line and the
// write logs, and only ever narrows: any kind but human is an agent to the
// budget rule (block.WithAgent), which never lets an agent confirm. It never
// grants anything.
func actorKindOf(ctx context.Context, req *mcpsdk.CallToolRequest) (kind, client, version, classifiedBy string) {
	if name, ver, ok := clientInfoOf(req); ok {
		return ActorAgent, actorLabel(name), actorLabel(ver), "client-info"
	}
	var ua string
	if req != nil && req.Extra != nil {
		ua = req.Extra.Header.Get("User-Agent")
	}
	if tool, ok := strings.CutPrefix(ua, AgentUserAgentPrefix); ok {
		return ActorAgent, actorLabel(tool), "", "user-agent"
	}
	if c, ok := ctx.Value(callerClassKey{}).(callerClass); ok {
		return c.class, actorLabel(ua), "", c.by
	}
	return ActorUnknown, "", "", ""
}

type callerClassKey struct{}

// callerClass is the class the apiserver review gave the caller and how
// it was decided.
type callerClass struct{ class, by string }

// WithCallerClass returns ctx saying the class the apiserver review gave
// the caller (pkg/delivery ActorClass) and how it was decided (its
// ClassSource, such as service-account): the actor kind of a call whose
// client did not name itself. An empty class says nothing.
func WithCallerClass(ctx context.Context, class, classifiedBy string) context.Context {
	if class == "" {
		return ctx
	}
	return context.WithValue(ctx, callerClassKey{}, callerClass{class, classifiedBy})
}

// clientInfoOf is the name and version the client sent, from the session's
// initialize or, on the stateless protocol, the request's metadata.
func clientInfoOf(req *mcpsdk.CallToolRequest) (name, version string, ok bool) {
	if req == nil {
		return "", "", false
	}
	if req.Session != nil {
		if p := req.Session.InitializeParams(); p != nil && p.ClientInfo != nil {
			return p.ClientInfo.Name, p.ClientInfo.Version, true
		}
	}
	if req.Params == nil {
		return "", "", false
	}
	info, ok := req.Params.Meta[mcpsdk.MetaKeyClientInfo].(map[string]any)
	if !ok {
		return "", "", false
	}
	name, _ = info["name"].(string)
	version, _ = info["version"].(string)
	return name, version, true
}

// actorLabel is s without control characters, at most maxActorLabel bytes
// and never cut inside a rune: what an untrusted client says about itself
// can never break or flood a log line.
func actorLabel(s string) string {
	var b strings.Builder
	for _, r := range s {
		if unicode.IsControl(r) || r == unicode.ReplacementChar {
			continue
		}
		if b.Len()+len(string(r)) > maxActorLabel {
			break
		}
		b.WriteRune(r)
	}
	return b.String()
}

type actorKindKey struct{}

// WithActorKind returns ctx saying who drives the request, for the write logs
// of the code it reaches.
func WithActorKind(ctx context.Context, kind string) context.Context {
	return context.WithValue(ctx, actorKindKey{}, kind)
}

// ActorKindFrom is the actor kind WithActorKind stored, unknown when none:
// never a person by default.
func ActorKindFrom(ctx context.Context) string {
	if k, _ := ctx.Value(actorKindKey{}).(string); k != "" {
		return k
	}
	return ActorUnknown
}

// CallerClassFrom is the class the apiserver review gave the caller
// (WithCallerClass), empty when nothing classified it.
func CallerClassFrom(ctx context.Context) string {
	c, _ := ctx.Value(callerClassKey{}).(callerClass)
	return c.class
}
