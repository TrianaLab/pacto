// Package agentmcp is the agent the kind e2e drives: an MCP client over the
// streamable HTTP transport that carries one bearer token, calls tools and
// prompts, waits for resource updates and decodes catalog refusals. It
// records every tool call with the size of its answer against the cap the
// committed budget table gives that tool.
//
// An answer's size is the length of the CallToolResult as JSON (its text
// content plus its structured content), the measure the budget table names
// (defaults.answerBytesMeasures in pkg/fleet/budgets.json).
//
// The agent holds nothing but its token and the endpoint: no cluster client, no
// process, no other HTTP call.
package agentmcp

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"regexp"
	"slices"
	"strings"
	"time"

	mcpsdk "github.com/modelcontextprotocol/go-sdk/mcp"
)

// Session is one agent connection.
type Session struct {
	cs *mcpsdk.ClientSession
	// open initializes a new session with the same client and token.
	open    func(context.Context) (*mcpsdk.ClientSession, error)
	budgets Budgets
	// Calls is every tool call, in order.
	Calls    []Call
	readOnly map[string]bool // tool -> annotated read-only, read once from tools/list
	updates  chan *mcpsdk.ResourceUpdatedNotificationParams
}

// Answer is a tool's answer: its structured content as JSON (nil when it
// has none), its text content, whether it is an error result and the
// catalog refusal it carries.
type Answer struct {
	Structured json.RawMessage
	Text       string
	IsError    bool
	Refusal    *Refusal
}

// bearer sets the Authorization header on every request.
type bearer struct {
	token string
	next  http.RoundTripper
}

func (b bearer) RoundTrip(r *http.Request) (*http.Response, error) {
	r = r.Clone(r.Context())
	r.Header.Set("Authorization", "Bearer "+b.token)
	return b.next.RoundTrip(r)
}

// Dial connects to the MCP endpoint url with token as client, the
// implementation name the server records as the agent's client.
func Dial(ctx context.Context, url, token, client string, b Budgets) (*Session, error) {
	hc := &http.Client{Transport: bearer{token: token, next: http.DefaultTransport}}
	s, err := Connect(ctx, &mcpsdk.StreamableClientTransport{Endpoint: url, HTTPClient: hc}, client, b)
	if err != nil {
		return nil, fmt.Errorf("dialing %s: %w", url, err)
	}
	return s, nil
}

// Connect opens a session over t as client. Dial uses it over HTTP; tests
// use it over in-memory transports, so this is the one MCP client. A
// session the server ends is initialized again over t.
func Connect(ctx context.Context, t mcpsdk.Transport, client string, b Budgets) (*Session, error) {
	s := &Session{budgets: b, updates: make(chan *mcpsdk.ResourceUpdatedNotificationParams, 256)}
	c := mcpsdk.NewClient(&mcpsdk.Implementation{Name: client, Version: "e2e"}, &mcpsdk.ClientOptions{
		ResourceUpdatedHandler: func(_ context.Context, req *mcpsdk.ResourceUpdatedNotificationRequest) {
			select {
			case s.updates <- req.Params:
			default: // ponytail: a full buffer drops the update; 256 unread updates is a stuck test anyway
			}
		},
	})
	// A live Pacto server follows an agent only within a session, which the
	// 2025-11-25 protocol opens; a 2026-07-28 client discovers the server
	// statelessly and is never notified.
	s.open = func(ctx context.Context) (*mcpsdk.ClientSession, error) {
		return c.Connect(ctx, t, &mcpsdk.ClientSessionOptions{ProtocolVersion: sessionProtocol})
	}
	cs, err := s.open(ctx)
	if err != nil {
		return nil, err
	}
	s.cs = cs
	return s, nil
}

// onSession runs rpc on the session. A server ends a session when it likes
// (Pacto at a bounded lifetime, so the caller is reviewed again) and answers
// 404 before running the request; the protocol then has the client
// initialize again, so rpc runs once more on a new session. Subscriptions
// do not carry over: WaitUpdated subscribes on each call.
func onSession[T any](ctx context.Context, s *Session, rpc func(*mcpsdk.ClientSession) (T, error)) (T, error) {
	v, err := rpc(s.cs)
	if !errors.Is(err, mcpsdk.ErrSessionMissing) {
		return v, err
	}
	_ = s.cs.Close()
	cs, oerr := s.open(ctx)
	if oerr != nil {
		return v, fmt.Errorf("%w; initializing again: %w", err, oerr)
	}
	s.cs = cs
	return rpc(cs)
}

// sessionProtocol is the protocol version Dial speaks.
const sessionProtocol = "2025-11-25"

// Close ends the session.
func (s *Session) Close() error { return s.cs.Close() }

// Tools lists the names of the tools the server serves, and keeps which
// of them it annotates read-only.
func (s *Session) Tools(ctx context.Context) ([]string, error) {
	defs, err := s.ToolDefs(ctx)
	if err != nil {
		return nil, err
	}
	names := make([]string, len(defs))
	for i, t := range defs {
		names[i] = t.Name
	}
	return names, nil
}

// ToolDefs lists the tools the server serves as tools/list returns them
// (name, description, input schema), every page, and keeps which of them it
// annotates read-only. A stub for a tool another server serves (its _meta
// holds notServedKey, as internal/mcp registerUnserved lists it) is left out.
func (s *Session) ToolDefs(ctx context.Context) ([]*mcpsdk.Tool, error) {
	var defs []*mcpsdk.Tool
	ro := map[string]bool{}
	_, err := onSession(ctx, s, func(cs *mcpsdk.ClientSession) (struct{}, error) {
		defs, ro = nil, map[string]bool{}
		for t, err := range cs.Tools(ctx, nil) {
			if err != nil {
				return struct{}{}, err
			}
			if _, stub := t.Meta[notServedKey]; stub {
				continue
			}
			defs = append(defs, t)
			ro[t.Name] = t.Annotations != nil && t.Annotations.ReadOnlyHint
		}
		return struct{}{}, nil
	})
	if err != nil {
		return nil, err
	}
	s.readOnly = ro
	return defs, nil
}

// notServedKey marks a listed stub in a tool's _meta (internal/mcp).
const notServedKey = "pacto/notServed"

// Instructions is what the server told the client at initialize, the text
// a real client shows its model.
func (s *Session) Instructions() string {
	if r := s.cs.InitializeResult(); r != nil {
		return r.Instructions
	}
	return ""
}

// CallRaw calls tool with args, records it as Call does and returns the
// result unchanged: text content, structured content and isError.
func (s *Session) CallRaw(ctx context.Context, tool string, args any) (*mcpsdk.CallToolResult, error) {
	if s.readOnly == nil {
		if _, err := s.ToolDefs(ctx); err != nil {
			return nil, err
		}
	}
	res, err := onSession(ctx, s, func(cs *mcpsdk.ClientSession) (*mcpsdk.CallToolResult, error) {
		return cs.CallTool(ctx, &mcpsdk.CallToolParams{Name: tool, Arguments: args})
	})
	if err != nil {
		return nil, fmt.Errorf("%s: %w", tool, err)
	}
	whole, err := json.Marshal(res)
	if err != nil {
		return nil, fmt.Errorf("%s: %w", tool, err)
	}
	budget := s.budgets.capFor(tool, isFull(args))
	s.Calls = append(s.Calls, Call{Tool: tool, Bytes: len(whole), Budget: budget, Over: budget > 0 && len(whole) > budget,
		Unbudgeted: budget == 0 && s.readOnly[tool]})
	return res, nil
}

// Call calls tool with args and records it. A tool error result is an
// answer, never an error: its refusal is in Answer.Refusal.
func (s *Session) Call(ctx context.Context, tool string, args any) (Answer, error) {
	res, err := s.CallRaw(ctx, tool, args)
	if err != nil {
		return Answer{}, err
	}
	a := Answer{IsError: res.IsError}
	var texts []string
	for _, c := range res.Content {
		if t, ok := c.(*mcpsdk.TextContent); ok {
			texts = append(texts, t.Text)
		}
	}
	a.Text = strings.Join(texts, "\n")
	if res.StructuredContent != nil {
		if a.Structured, err = json.Marshal(res.StructuredContent); err != nil {
			return a, fmt.Errorf("%s: %w", tool, err)
		}
		var sc struct {
			Refusal *Refusal `json:"refusal"`
		}
		if json.Unmarshal(a.Structured, &sc) == nil {
			a.Refusal = sc.Refusal
		}
	}
	return a, nil
}

// isFull reports whether args ask for detail full, the larger cap.
func isFull(args any) bool {
	raw, _ := json.Marshal(args) //nolint:errchkjson // tool arguments are JSON by construction
	var m struct {
		Detail string `json:"detail"`
	}
	_ = json.Unmarshal(raw, &m)
	return m.Detail == "full"
}

// toolName is a Pacto tool name in a prompt's text; a name right after
// "does not serve " is one the prompt says this server lacks.
var toolName = regexp.MustCompile(`(does not serve )?\bpacto_[a-z_]+[a-z]`)

// Prompt reads the prompt name with args and returns the tools its
// messages name, in order and once each, leaving out the ones it says this
// server does not serve.
func (s *Session) Prompt(ctx context.Context, name string, args map[string]string) ([]string, error) {
	res, err := s.GetPrompt(ctx, name, args)
	if err != nil {
		return nil, err
	}
	return namedTools(PromptText(res)), nil
}

// RequiredTools are the tools the prompt name requires with args, in its
// steps' order: the calls of its pacto/steps metadata that are required and
// carry no condition (a call with a when is the agent's choice).
func (s *Session) RequiredTools(ctx context.Context, name string, args map[string]string) ([]string, error) {
	res, err := s.GetPrompt(ctx, name, args)
	if err != nil {
		return nil, err
	}
	return RequiredToolsOf(res.Meta["pacto/steps"])
}

// RequiredToolsOf reads the required, unconditioned tools of steps, a prompt's
// pacto/steps metadata.
func RequiredToolsOf(steps any) ([]string, error) {
	b, err := json.Marshal(steps)
	if err != nil {
		return nil, err
	}
	var calls []struct {
		Tool     string `json:"tool"`
		Required bool   `json:"required"`
		When     string `json:"when"`
	}
	if err := json.Unmarshal(b, &calls); err != nil {
		return nil, fmt.Errorf("the prompt's pacto/steps does not read: %w", err)
	}
	var out []string
	for _, c := range calls {
		if c.Tool != "" && c.Required && c.When == "" && !slices.Contains(out, c.Tool) {
			out = append(out, c.Tool)
		}
	}
	return out, nil
}

// GetPrompt reads the prompt name with args as prompts/get returns it.
func (s *Session) GetPrompt(ctx context.Context, name string, args map[string]string) (*mcpsdk.GetPromptResult, error) {
	res, err := onSession(ctx, s, func(cs *mcpsdk.ClientSession) (*mcpsdk.GetPromptResult, error) {
		return cs.GetPrompt(ctx, &mcpsdk.GetPromptParams{Name: name, Arguments: args})
	})
	if err != nil {
		return nil, fmt.Errorf("prompt %s: %w", name, err)
	}
	return res, nil
}

// Prompts lists the prompts the server serves, every page.
func (s *Session) Prompts(ctx context.Context) ([]*mcpsdk.Prompt, error) {
	return onSession(ctx, s, func(cs *mcpsdk.ClientSession) ([]*mcpsdk.Prompt, error) {
		var out []*mcpsdk.Prompt
		for p, err := range cs.Prompts(ctx, nil) {
			if err != nil {
				return nil, err
			}
			out = append(out, p)
		}
		return out, nil
	})
}

// ReadResource reads the resource uri and returns the text of its
// contents, one per line.
func (s *Session) ReadResource(ctx context.Context, uri string) (string, error) {
	res, err := onSession(ctx, s, func(cs *mcpsdk.ClientSession) (*mcpsdk.ReadResourceResult, error) {
		return cs.ReadResource(ctx, &mcpsdk.ReadResourceParams{URI: uri})
	})
	if err != nil {
		return "", fmt.Errorf("reading %s: %w", uri, err)
	}
	texts := make([]string, 0, len(res.Contents))
	for _, c := range res.Contents {
		texts = append(texts, c.Text)
	}
	return strings.Join(texts, "\n"), nil
}

// PromptText is the text of res's messages, one per line.
func PromptText(res *mcpsdk.GetPromptResult) string {
	var texts []string
	for _, m := range res.Messages {
		if t, ok := m.Content.(*mcpsdk.TextContent); ok {
			texts = append(texts, t.Text)
		}
	}
	return strings.Join(texts, "\n")
}

// StepsMeta is the _meta key of a prompt result's structured steps: a list
// of {"tool": name, "required": bool, "when": condition} in order. A
// required step is one every run of the flow calls; a conditional one (a
// refusal's next step, a drill out only some items have, a step after a
// person publishes a draft) is not required and when says why. Pattern share
// counts the required steps alone, as an ordered subsequence of the run.
const StepsMeta = "pacto/steps"

// Steps are a prompt's required tools and Stop, the required tools up to
// and including the first call whose stopWhen ends the flow there: a run that stopped at that call (its plan refused, its
// draft waiting for a person) took no later step. Stop is nil when no
// structured step can stop the flow.
type Steps struct {
	Required []string `json:"required,omitempty"`
	Stop     []string `json:"stop,omitempty"`
}

// FlowSteps reads the prompt name and returns its Steps. Required is the
// tools every run of its flow calls, in order: the prompt's structured steps
// (StepsMeta) when the server gives them, else the tools its text names
// outside a conditional sentence (one that says when, if or where), leaving
// out the ones it says this server does not serve.
func (s *Session) FlowSteps(ctx context.Context, name string, args map[string]string) (Steps, error) {
	res, err := s.GetPrompt(ctx, name, args)
	if err != nil {
		return Steps{}, err
	}
	if steps, ok := metaSteps(res.Meta); ok {
		return steps, nil
	}
	text := PromptText(res)
	// The sentence saying a tool is not served may follow the one naming it.
	served := namedTools(text)
	var tools []string
	for _, sentence := range sentenceEnd.Split(text, -1) {
		for _, t := range namedTools(sentence) {
			if !conditional.MatchString(sentence) && slices.Contains(served, t) && !slices.Contains(tools, t) {
				tools = append(tools, t)
			}
		}
	}
	return Steps{Required: tools}, nil
}

// metaSteps reads the Steps of meta's StepsMeta; false when meta holds
// none.
func metaSteps(meta mcpsdk.Meta) (Steps, bool) {
	raw, ok := meta[StepsMeta]
	if !ok {
		return Steps{}, false
	}
	b, err := json.Marshal(raw)
	var steps []struct {
		Tool     string `json:"tool"`
		Required bool   `json:"required"`
		StopWhen string `json:"stopWhen"`
	}
	if err != nil || json.Unmarshal(b, &steps) != nil {
		return Steps{}, false
	}
	var out Steps
	for _, st := range steps {
		if st.Required && st.Tool != "" {
			out.Required = append(out.Required, st.Tool)
		}
		if st.StopWhen != "" && out.Stop == nil {
			out.Stop = slices.Clone(out.Required)
		}
	}
	return out, true
}

var (
	// sentenceEnd splits a prompt's text into its sentences and steps.
	sentenceEnd = regexp.MustCompile(`[.!?](\s+|$)|\n`)
	// conditional is a sentence whose tool runs only in some runs.
	conditional = regexp.MustCompile(`(?i)\b(when|if|where)\b`)
)

// namedTools are the tools text names, in order and once each, leaving out
// the ones it says this server does not serve.
func namedTools(text string) []string {
	var tools, absent []string
	for _, hit := range toolName.FindAllStringSubmatch(text, -1) {
		tool := strings.TrimPrefix(hit[0], hit[1])
		if hit[1] != "" {
			absent = append(absent, tool)
		} else if !slices.Contains(tools, tool) {
			tools = append(tools, tool)
		}
	}
	return slices.DeleteFunc(tools, func(t string) bool { return slices.Contains(absent, t) })
}

// errNoUpdate is a wait that ended with no matching update.
var errNoUpdate = errors.New("no matching resource update")

// probeEvery is how often a wait checks that the session it subscribed on
// still holds.
var probeEvery = 30 * time.Second

// WaitUpdated subscribes to uri and waits up to timeout for an update whose
// changes name match, as their operation or their correlation id, and
// returns that update's _meta. Updates naming anything else are dropped.
//
// A wait may outlive its session: Pacto ends one at a bounded lifetime and
// sends nothing more on it. Every probeEvery the wait pings; when the
// session is no longer the one it subscribed on, it subscribes on the new
// one and reads the topic since the wait began, so a change notified while
// no session subscribed is still seen.
func (s *Session) WaitUpdated(ctx context.Context, uri, match string, timeout time.Duration) (json.RawMessage, error) {
	since := time.Now()
	subscribed, err := s.subscribe(ctx, uri)
	if err != nil {
		return nil, err
	}
	deadline := time.NewTimer(timeout)
	defer deadline.Stop()
	probe := time.NewTicker(probeEvery)
	defer probe.Stop()
	for {
		select {
		case <-ctx.Done():
			return nil, ctx.Err()
		case <-deadline.C:
			return nil, fmt.Errorf("%w on %s for %s within %s", errNoUpdate, uri, match, timeout)
		case <-probe.C:
			if _, err := onSession(ctx, s, func(cs *mcpsdk.ClientSession) (struct{}, error) {
				return struct{}{}, cs.Ping(ctx, nil)
			}); err != nil {
				return nil, err
			}
			if s.cs.ID() == subscribed {
				continue
			}
			if subscribed, err = s.subscribe(ctx, uri); err != nil {
				return nil, err
			}
			if raw, err := s.missed(ctx, uri, match, since); err != nil || raw != nil {
				return raw, err
			}
		case u := <-s.updates:
			if u.URI != uri {
				continue
			}
			raw, err := json.Marshal(u.Meta)
			if err != nil {
				return nil, err
			}
			if names(raw, match) {
				return raw, nil
			}
		}
	}
}

// subscribe subscribes to uri and returns the session it subscribed on.
func (s *Session) subscribe(ctx context.Context, uri string) (string, error) {
	if _, err := onSession(ctx, s, func(cs *mcpsdk.ClientSession) (struct{}, error) {
		return struct{}{}, cs.Subscribe(ctx, &mcpsdk.SubscribeParams{URI: uri})
	}); err != nil {
		return "", fmt.Errorf("subscribing to %s: %w", uri, err)
	}
	return s.cs.ID(), nil
}

// missed reads the changes of topic uri after since (?since=, which the
// topic resources serve for a reconnect) and returns the first that names
// match as the _meta of an update; nil when none does.
func (s *Session) missed(ctx context.Context, uri, match string, since time.Time) (json.RawMessage, error) {
	read := uri + "?since=" + url.QueryEscape(since.UTC().Format(time.RFC3339))
	res, err := onSession(ctx, s, func(cs *mcpsdk.ClientSession) (*mcpsdk.ReadResourceResult, error) {
		return cs.ReadResource(ctx, &mcpsdk.ReadResourceParams{URI: read})
	})
	if err != nil {
		return nil, fmt.Errorf("reading %s: %w", read, err)
	}
	for _, c := range res.Contents {
		var answer struct {
			Changes []json.RawMessage `json:"changes"`
		}
		if err := json.Unmarshal([]byte(c.Text), &answer); err != nil {
			return nil, fmt.Errorf("reading %s: %w", read, err)
		}
		for _, ch := range answer.Changes {
			var n notice
			if json.Unmarshal(ch, &n) == nil && (n.Operation == match || n.CorrelationID == match) {
				return json.Marshal(map[string]any{"pacto/changes": map[string]any{"changes": []json.RawMessage{ch}}})
			}
		}
	}
	return nil, nil
}

// notice is one change an update's _meta lists.
type notice struct {
	Operation     string `json:"operation"`
	CorrelationID string `json:"correlationId"`
}

// names reports whether an update's _meta names match among its changes.
func names(meta json.RawMessage, match string) bool {
	var m struct {
		Changes struct {
			Changes []notice `json:"changes"`
		} `json:"pacto/changes"`
	}
	_ = json.Unmarshal(meta, &m)
	return slices.ContainsFunc(m.Changes.Changes, func(c notice) bool { return c.Operation == match || c.CorrelationID == match })
}
