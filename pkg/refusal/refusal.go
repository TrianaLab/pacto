// Package refusal is Pacto's one catalog of refusal codes: every refusal a
// Pacto MCP tool, CLI command, dashboard API or signed refusal record answers
// carries a code from it, the input it is about, what happened and the next
// step. Codes are append-only: testdata/codes.txt pins them. The package is a
// leaf (standard library only), so every layer imports it.
package refusal

import (
	"bytes"
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"regexp"
	"slices"
	"strings"
	"sync"
)

// Code is a stable refusal code. Codes are never renamed or removed.
type Code string

// Family groups the codes by the surface that refuses.
type Family string

// The families, in the order the reference page lists them.
const (
	FamilyWrite      Family = "write"
	FamilyPublish    Family = "publish"
	FamilyApply      Family = "apply"
	FamilyProvision  Family = "provision"
	FamilyParameters Family = "parameters"
	FamilyDelivery   Family = "delivery"
	FamilyMember     Family = "member"
	FamilySignIn     Family = "sign-in"
	FamilyCall       Family = "call"
	// FamilyInfo holds notes a check reports beside the rules that refuse:
	// a note is never a refusal (New panics on one) and no refusal schema
	// lists it.
	FamilyInfo Family = "info"
)

// Families are the families in reference order.
var Families = []Family{FamilyWrite, FamilyPublish, FamilyApply, FamilyProvision, FamilyParameters,
	FamilyDelivery, FamilyMember, FamilySignIn, FamilyCall, FamilyInfo}

// CatalogVersion names this catalog. It changes only when the catalog's
// format does; new codes keep it.
const CatalogVersion = "refusal-catalog/v1"

// Entry is one catalog code: its family, the check Pacto ran (Meaning), the
// next step a person takes (Next, a CLI command or one imperative step) and
// the MCP tool an agent calls about it. Person marks a code only a person
// clears (its MCP only reads or explains); NoClosest marks a code about
// scope, which never names a closest value the caller may not see.
type Entry struct {
	Code      Code
	Family    Family
	Meaning   string
	Next      string
	MCP       string
	Person    bool
	NoClosest bool
	// Warning marks an info note that says the change will not work as
	// meant (a certificate never served, a route that answers nowhere),
	// beside the notes that only say what was not checked.
	Warning bool
	// Sentence is what a person reads in the dashboard: what the code
	// means for them and what they do next, in plain words with no command,
	// key or raw reference. {subject} is the block the note names (aws-rds
	// 1.1.0). Empty reads the note's own words (PersonSentence).
	Sentence string
	// Agent is the step an agent takes where Next is a person's (AgentStep):
	// "" when Next is safe for an agent as written. Generated, never
	// hand-written (unified audit R6-17).
	Agent string
}

// PersonSentence is the sentence a person reads for a note or refusal of
// code c whose words are message (unified audit R18-11): the entry's
// Sentence with {subject} the block message names before its first colon,
// capitalised and ending in a period; "" for a code with no sentence of its
// own, whose surface reads message (an answer never carries it twice).
func PersonSentence(c Code, message string) string {
	e, _ := Lookup(c)
	if e.Sentence == "" {
		return ""
	}
	subject, _, ok := strings.Cut(message, ": ")
	if !ok || !strings.ContainsAny(subject, "0123456789") || strings.Count(subject, " ") > 2 {
		subject = ""
	}
	text := strings.TrimSpace(strings.ReplaceAll(e.Sentence, "{subject}", cmp.Or(subject, "this block")))
	text = strings.ToUpper(text[:1]) + text[1:]
	if !strings.HasSuffix(text, ".") {
		text += "."
	}
	return text
}

// Warns reports whether a note of code c warns: a refusal code, or an info
// note marked Warning. A budget that must leave notes out drops the rest
// first (cold test r14 C20).
func Warns(c Code) bool {
	e, ok := Lookup(c)
	return !ok || e.Family != FamilyInfo || e.Warning
}

// WarningNote reports whether a note of code c is a finding a person reads
// as a warning: an info note marked Warning (a change that will not work as
// meant, or a conformance Pacto could not prove). Every surface's verdict
// reads it from the served note, never from the note's words (R15-fields).
func WarningNote(c Code) bool {
	e, ok := Lookup(c)
	return ok && e.Family == FamilyInfo && e.Warning
}

// Refusal is the one shape of a refusal on every surface: its code, the
// subject it refused, the input it is about (Path), what happened, the
// closest valid value when the caller may see one, the next CLI step and the
// MCP tool to call.
type Refusal struct {
	Code    Code   `json:"code"`
	Subject string `json:"subject,omitempty"`
	Path    string `json:"path"`
	Message string `json:"message"`
	Closest string `json:"closest,omitempty"`
	// Configuration and Field are the configuration of the contract the
	// refusal is about, by name, and the key inside its values, so a page
	// opens that block and field from them, never from Message (R15-fields).
	Configuration string `json:"configuration,omitempty"`
	Field         string `json:"field,omitempty"`
	CLI           string `json:"cli"`
	MCP           string `json:"mcp,omitempty"`
	// Agent is the step an agent takes where CLI is a person's
	// (AgentStep): "" when CLI is safe for an agent as written. Every
	// setter of CLI keeps it (unified audit R6-17).
	Agent string `json:"agent,omitempty"`
	// Next, when set, is the exact call that clears the refusal.
	Next *Call `json:"next,omitempty"`
	// Corrected marks CLI and MCP as one corrected call built from the
	// caller's own arguments (pkg/block CallOf), which every surface
	// renders as it is (unified audit RC18).
	Corrected bool `json:"-"`
	// bare is Message without the cause WithCause appended; caused marks it
	// set. Served answers bare and fixed words for the cause.
	bare   string
	caused bool
	// typ is the JSON Schema type of the field Path names, when the check
	// read it: a corrected call puts a placeholder of that type there.
	typ string
	// own marks CLI as the next step the check itself named (WithCLI),
	// which ForCommand keeps: the generic corrected flag is no better.
	own bool
}

// WithType records the JSON Schema type of the field r's path names, so
// its corrected call puts a placeholder of that type there (an array for
// an array field, unified audit R12-34, RC18). "" keeps r as it is.
func (r *Refusal) WithType(t string) *Refusal {
	if t != "" {
		r.typ = t
	}
	return r
}

// Type is the JSON Schema type WithType recorded, "" when unknown.
func (r *Refusal) Type() string { return r.typ }

// WithCause appends the error of a registry, network, cluster or signing
// call to the message, kept apart so Served answers a remote caller the
// refusal's own words and fixed words for the cause (sec-c p12 fixF). A nil
// err keeps the refusal as it is.
func (r *Refusal) WithCause(err error) *Refusal {
	if err != nil {
		r.bare, r.caused = r.Message, true
		r.Message = sentence(Clause(r.Message) + ": " + Redact(err.Error()))
	}
	return r
}

// Call is the exact call that clears a refusal or fills an empty slot:
// the draft to plan (a block, kind/name), the value to set on it (a
// dotted path, = to set, += to append to a list) and the configuration
// to add first (name=ref). Each is empty when the call needs none.
type Call struct {
	Draft                string `json:"draft,omitempty"`
	Set                  string `json:"set,omitempty"`
	AddConfigurationRefs string `json:"add_configuration_refs,omitempty"`
	// Service, Entry and Edit, on an ask for access (UseNotAllowed): the
	// service whose allow list lacks the entry, the entry, and the whole
	// block edit that adds it, as JSON (its configuration written again
	// with the entry appended), so a page proposes it as served, never
	// parsing Set.
	Service string `json:"service,omitempty"`
	Entry   string `json:"entry,omitempty"`
	Edit    string `json:"edit,omitempty"`
}

// Error is "path: message", or the message alone when the refusal names no
// path.
func (r *Refusal) Error() string {
	if r.Path == "" {
		return Redact(r.Message)
	}
	return Redact(r.Path + ": " + r.Message)
}

// Catalog is every entry, in catalog order (a copy).
func Catalog() []Entry { return slices.Clone(catalog) }

// CodeRefSchema is the JSON Schema of a refusal code as every tool's
// output schema carries it: a string whose codes and meanings
// pacto://refusals serves once, never the whole enum on every tool (cold
// test r18 R18-8: 31 copies of the enum were most of tools/list).
func CodeRefSchema() map[string]any {
	return map[string]any{"type": "string", "description": "a code from " + CatalogVersion + "; every code, its meaning and next step at pacto://refusals"}
}

// MeaningsDocument is the catalog as one document: per code its family, the
// check Pacto ran, the next step, the MCP tool, whether only a person
// clears it and, when it has them, the cause and step a person reads. MCP serves it as pacto://refusals.
func MeaningsDocument() map[string]any {
	codes := make([]map[string]any, len(catalog))
	for i, e := range catalog {
		codes[i] = map[string]any{"code": e.Code, "family": e.Family, "meaning": e.Meaning, "next": e.Next, "mcp": e.MCP, "person": e.Person}
		if e.Agent != "" {
			codes[i]["agent"] = e.Agent
		}
		if p, ok := PersonOf(e.Code); ok { // the words the dashboard shows a person, the same served there (R15-fields)
			codes[i]["cause"], codes[i]["step"] = p.Cause, p.Step
		}
	}
	return map[string]any{"$id": CatalogVersion, "codes": codes}
}

// CodesOf is every code of family f, in catalog order.
func CodesOf(f Family) []Code {
	var out []Code
	for _, e := range catalog {
		if e.Family == f {
			out = append(out, e.Code)
		}
	}
	return out
}

// Parse is s as a catalog code; false when this catalog holds no such code.
func Parse(s string) (Code, bool) {
	e, ok := Lookup(Code(s))
	return e.Code, ok
}

// Lookup is c's catalog entry.
func Lookup(c Code) (Entry, bool) {
	i := slices.IndexFunc(catalog, func(e Entry) bool { return e.Code == c })
	if i < 0 {
		return Entry{}, false
	}
	return catalog[i], true
}

// New is the one way to build a refusal: code (a catalog constant), the
// input it is about and what happened, with the catalog's next step and MCP
// tool. A code the catalog does not hold panics: only a conversion can make
// one, and the architecture tests forbid it outside this package.
func New(code Code, path, message string) *Refusal {
	e, ok := Lookup(code)
	if !ok || e.Family == FamilyInfo {
		panic("refusal: " + string(code) + " is not a refusal in " + CatalogVersion)
	}
	return &Refusal{Code: code, Path: Redact(path), Message: sentence(Redact(message)), CLI: e.Next, MCP: e.MCP, Agent: e.Agent}
}

// plainWord is a message's first word when it is an English word in lower
// case: letters alone (an apostrophe inside), then a space, a comma, a colon and a space,
// a semicolon or the end. A value (a field path, a reference, a flag, a
// quoted name, a number) is never one.
var plainWord = regexp.MustCompile(`^[a-z]+(?:['’][a-z]+)?(?:[ ,;]|:(?:\s|$)|$)`)

// Text is words a refusal says, built only by Sentence: a helper that
// answers why something is refused returns a Text, so its words are judged
// once where Sentence builds them (TestRefusalsAreSentences reads every
// Sentence argument as a refusal message) and every refusal that carries
// them is a sentence by construction. The zero Text is no words.
type Text struct{ s string }

// String is t's words.
func (t Text) String() string { return t.s }

// Sentence is message as every refusal says it, on every surface (the
// dashboard, the CLI and MCP; approved spec C6, maintainer decision 2): a
// capital letter first and a full stop last. Only an English word is
// capitalised: a message that opens with a value ("values.x is ...") keeps
// it as written and is reworded where it is built to open with words, which
// TestRefusalsAreSentences enforces. New builds every refusal through it.
func Sentence(message string) Text { return Text{sentence(message)} }

// sentence is Sentence's words.
func sentence(message string) string {
	m := strings.TrimSpace(message)
	if m == "" {
		return m
	}
	if plainWord.MatchString(m) {
		m = strings.ToUpper(m[:1]) + m[1:]
	}
	if !strings.HasSuffix(m, ".") && !strings.HasSuffix(m, "?") && !strings.HasSuffix(m, "!") {
		m += "."
	}
	return m
}

// Clause is message without the full stop Sentence ends it with, to go on
// inside a longer line ("<message>; next ...", "<message>: <cause>").
func Clause(message string) string {
	return strings.TrimSuffix(strings.TrimSpace(message), ".")
}

// WithMessage sets r's message, as New words it (Sentence): the one way a
// refusal's words change after it is built. It returns nothing: a
// *Refusal is an error, and a returned one at a bare call reads as an
// unchecked error (errcheck).
func (r *Refusal) WithMessage(message string) {
	r.Message = sentence(Redact(message))
}

// PersonPublishCommand is the one command a person publishes a plan
// held for them with, the same in every needs-person note, catalog entry
// and plan's next step (unified audit R5-35): the plan saved as plan.json
// (pacto block plan -o json, or an MCP answer's kind, name, change and
// intentDigest), never a name and --intent alone, which plans a different
// change.
const PersonPublishCommand = "pacto block publish --plan plan.json"

// RegistryPlaceholder is the one placeholder every surface puts where a
// registry goes, a CLI flag and an MCP argument alike (unified audit U20).
const RegistryPlaceholder = "<host/path>"

// DeliveryAbsentMessage is the one sentence every surface (the dashboard,
// the CLI, every delivery tool and pacto_capabilities) gives for a cluster
// that does not serve delivery (cold test 10, C27).
const DeliveryAbsentMessage = "This cluster does not serve delivery.pacto.trianalab.io: install pacto-operator with delivery.enabled=true."

// DeliveryAbsent is the refusal of a delivery call to a cluster that does
// not serve delivery, at path.
func DeliveryAbsent(path string) *Refusal {
	return New(DeliveryNotInstalled, path, DeliveryAbsentMessage)
}

// genericOf is the entry whose next step an uncatalogued code of a family
// takes; a family not listed takes its first entry's. A provision record of a
// newer writer reads its operation's explanation, never the offerings list,
// and a member's code a newer member wrote reads why it refused, never plans
// again as one for another cluster would.
var genericOf = map[Family]Code{FamilyApply: ManifestRefused, FamilyProvision: ProvisionNotRunning, FamilyDelivery: Refused, FamilyMember: Refused, FamilyCall: CallFailed}

// Uncatalogued is a refusal whose code this Pacto's catalog does not hold,
// such as a signed record a newer Pacto wrote: the code stays raw, the next
// step is the family's generic one and the message says the code is not in
// this catalog.
func Uncatalogued(raw string, family Family, path, message string) *Refusal {
	code, ok := genericOf[family]
	if !ok {
		code = catalog[slices.IndexFunc(catalog, func(e Entry) bool { return e.Family == family })].Code
	}
	r := New(code, path, Clause(message)+": code not in this Pacto's catalog ("+CatalogVersion+")")
	r.Code = Code(raw)
	return r
}

// Recorded is a refusal whose code was written elsewhere, such as a signed
// record or another Pacto's answer: New when this catalog holds raw, else
// Uncatalogued, so the code stays as written.
func Recorded(raw string, family Family, path, message string) *Refusal {
	if c, ok := Parse(raw); ok {
		return New(c, path, message)
	}
	return Uncatalogued(raw, family, path, message)
}

// StalePlan is the PlanStale refusal of a write whose intent digest
// (reviewed, passed at path) is not the fresh plan's (now): every surface
// says it in the same words.
func StalePlan(path, reviewed, now string) *Refusal {
	return New(PlanStale, path, "the plan changed since intent "+reviewed+" was reviewed; it is now "+now+": review the new plan")
}

// FromAPIStatus is the code of a refusal the cluster's API server answered
// with reason; the caller puts the reason at the start of the message. A
// reason that leaves open whether a write landed (a timeout, an internal
// error, an overloaded or unknown answer) is CallFailed, read back before a
// retry; an object the cluster does not hold is NotFound, whose next step
// lists what may be named; every other reason is a definite ClusterRefused.
func FromAPIStatus(reason string) Code {
	switch reason {
	case "Timeout", "ServerTimeout", "InternalError", "ServiceUnavailable", "TooManyRequests", "Unknown", "":
		return CallFailed
	case "NotFound":
		return NotFound
	}
	return ClusterRefused
}

// As is the refusal err is or wraps.
func As(err error) (*Refusal, bool) {
	var r *Refusal
	ok := errors.As(err, &r)
	return r, ok
}

// Of is the refusal err is or wraps, else the refusal of the catalog code
// its message starts with ("Code: why", how pkg/delivery still words some
// refusals), with no path; false when err names no catalog refusal. Every
// surface codes an error through it, so one error reads as one code.
func Of(err error) (*Refusal, bool) {
	if r, ok := As(err); ok || err == nil {
		return r, ok
	}
	prefix, rest, ok := strings.Cut(err.Error(), ": ")
	if e, known := Lookup(Code(prefix)); ok && known && e.Family != FamilyInfo {
		return New(e.Code, "", rest), true
	}
	return nil, false
}

// WithCLI sets the next CLI step to the one the check names, which the
// caller's corrected command (ForCommand) never replaces; "" keeps the
// catalog's.
func (r *Refusal) WithCLI(cli string) *Refusal {
	if cli != "" {
		r.CLI, r.own = Redact(cli), true
		r.Agent = AgentStep(r.CLI)
	}
	return r
}

// WithMCP sets the MCP tool call that fixes the refusal; "" keeps the
// catalog's.
func (r *Refusal) WithMCP(mcp string) *Refusal {
	if mcp != "" {
		r.MCP = Redact(mcp)
	}
	return r
}

// AtRegistry is r with the registry placeholder of its next steps, CLI and
// MCP alike, replaced by registry, the one the caller's own call read
// (unified audit W24): a next step never keeps <host/path> once the
// registry is known. "" keeps r as it is.
func (r *Refusal) AtRegistry(registry string) *Refusal {
	if registry != "" {
		r.CLI = strings.ReplaceAll(r.CLI, RegistryPlaceholder, registry)
		r.MCP = strings.ReplaceAll(r.MCP, RegistryPlaceholder, registry)
		r.Agent = AgentStep(r.CLI)
	}
	return r
}

// WithClosest sets the closest valid value, or the short list of valid
// ones. It is a no-op on a code about scope, which never names what the
// caller may not see.
func (r *Refusal) WithClosest(closest string) *Refusal {
	if e, _ := Lookup(r.Code); !e.NoClosest && closest != "" {
		r.Closest = Redact(closest)
	}
	return r
}

// WithSubject sets what was refused ("invoices 0.3.0 in production").
func (r *Refusal) WithSubject(subject string) *Refusal {
	if subject != "" {
		r.Subject = Redact(subject)
	}
	return r
}

// Text is the refusal as a person reads it: the code and subject, the path
// and message, the closest valid value and the next step.
func (r *Refusal) Text() string {
	red := r.Redacted()
	r = &red
	head := "refused"
	if r.Subject != "" {
		head += " " + r.Subject
	}
	lines := []string{head + ": " + string(r.Code), "  " + r.Error()}
	if r.Closest != "" {
		lines = append(lines, "  valid: "+r.Closest)
	}
	lines = append(lines, "  Next: "+r.CLI)
	if a := r.agentStep(); a != "" {
		lines = append(lines, "  An agent: "+a)
	}
	return strings.Join(lines, "\n")
}

// agentStep is the agent's form of r's CLI step, computed from CLI when a
// caller set CLI directly: a refusal never renders a person's login for
// an agent.
func (r *Refusal) agentStep() string { return AgentStep(r.CLI) }

// MCPText is r as an MCP tool answers it (cold test 9, M17): Text with the
// next step an agent takes, the tool call, first, and the command a
// person runs after it, so an agent never reads a CLI flag as its own step.
// A refusal with no tool call, or one the same as its command, is Text.
func (r *Refusal) MCPText() string {
	red := r.Redacted()
	r = &red
	if r.MCP == "" || r.MCP == r.CLI {
		return r.Text()
	}
	text, _, _ := strings.Cut(r.Text(), "  Next: "+r.CLI)
	text += "  Next: " + r.MCP + "\n  On the CLI: " + r.CLI
	if a := r.agentStep(); a != "" {
		text += "\n  An agent on the CLI: " + a
	}
	return text
}

// transportCodes are the codes whose message carries the error of a
// registry or cluster call, which names what answered at an address.
var transportCodes = []Code{RegistryUnreadable, ClusterUnreachable, ExportClusterUnreachable}

// Served is r as a server answers it over HTTP or a remote MCP session: a
// refusal whose message carries the error of a registry or cluster call
// says its catalog meaning in fixed words, so a caller never learns what
// answered at an address the server dialed with its own credentials
// (sec-c p12 F4). A refusal of any other code built WithCause says its own
// words and fixed words for the cause; any other refusal is r as it is.
func (r Refusal) Served() Refusal {
	if slices.Contains(transportCodes, r.Code) {
		e, _ := Lookup(r.Code) // every transport code is in the catalog
		r.Message = sentence(e.Meaning + "; run the same request with the CLI on your machine to see why")
	} else if r.caused {
		r.Message = sentence(Clause(r.bare) + ": " + CauseHidden)
	}
	r.bare, r.caused = "", false
	return r
}

// CauseHidden is what a restricted remote caller reads in place of a
// registry, network or cluster call's error (Cause).
const CauseHidden = "the call failed; run the same request with the CLI on your machine to see why"

type remoteKey struct{}

// Remote marks ctx as a request a restricted remote caller made: a viewer
// of a shared dashboard, an open host's anonymous caller or a remote MCP
// session. The server sets it where the request enters.
func Remote(ctx context.Context) context.Context { return context.WithValue(ctx, remoteKey{}, true) }

// IsRemote reports whether ctx is a restricted remote caller's request.
func IsRemote(ctx context.Context) bool { return ctx.Value(remoteKey{}) != nil }

// Cause is the text of err a reason, note or gate verdict carries: err
// itself for the person running Pacto, and CauseHidden for a restricted
// remote caller, so no caller learns what answered at an address the server
// dialed with its own credentials (sec-c p12 F4). The server logs the cause.
// A typed refusal is what the caller acts on, so a remote caller reads its
// message as Served answers it (sec-c p12 fixE). On a context that collects
// causes (CollectCauses, LogCauses) the text is fixed words, or a typed
// refusal's served message, and the cause goes to the collector (sec-c p12
// fixI).
func Cause(ctx context.Context, err error) string {
	sink, _ := ctx.Value(sinkKey{}).(*causeSink)
	if !IsRemote(ctx) && sink == nil {
		return err.Error()
	}
	cause := err.Error()
	if IsRemote(ctx) {
		slog.WarnContext(ctx, "a call failed for a remote caller", "error", err)
		cause = CauseHidden
	}
	text := CauseHidden
	if sink != nil {
		text = sink.take(ctx, cause)
	}
	if r := (*Refusal)(nil); errors.As(err, &r) {
		return r.Served().Message
	}
	return text
}

// CauseErr is err as Cause reads it, kept an error for a plan input or a
// source that holds one: err itself for the person running Pacto, fixed
// words for a restricted remote caller (sec-c p12 fixH) or on a context
// that collects causes (sec-c p12 fixI). A nil err is nil.
func CauseErr(ctx context.Context, err error) error {
	if err == nil || !IsRemote(ctx) && ctx.Value(sinkKey{}) == nil {
		return err
	}
	return errors.New(Cause(ctx, err))
}

// CauseInVerdict and CauseLogged are what a failed call's text reads on a
// context that collects causes: a gate verdict keeps the cause in its own
// field, and state a server persists leaves it to the server's log.
const (
	CauseInVerdict = "the call failed; the verdict's cause says why"
	CauseLogged    = "the call failed; the server's log says why"
)

type sinkKey struct{}

// causeSink takes the causes Cause reads on its context. log is a sink that
// keeps nothing and logs each cause.
type causeSink struct {
	mu     sync.Mutex
	causes []string
	log    bool
}

func (s *causeSink) take(ctx context.Context, cause string) string {
	if s.log {
		slog.WarnContext(ctx, "a call failed", "error", cause)
		return CauseLogged
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	s.causes = append(s.causes, cause)
	return CauseInVerdict
}

// CollectCauses is ctx on which every failed call Cause reads is kept apart
// from the text it returns; causes joins them, raw for the person running
// Pacto and CauseHidden for a remote caller. A gate verdict carries them in
// its cause field, which a remote caller reads in fixed words (HideCauses).
func CollectCauses(ctx context.Context) (_ context.Context, causes func() string) {
	s := &causeSink{}
	return context.WithValue(ctx, sinkKey{}, s), func() string {
		s.mu.Lock()
		defer s.mu.Unlock()
		return strings.Join(s.causes, "; ")
	}
}

// LogCauses is ctx for a server whose state remote callers read later, such
// as the promoter's Stage and Operation status: every failed call Cause
// reads is logged and its text is fixed words. A gate verdict's collector
// inside it still keeps its cause.
func LogCauses(ctx context.Context) context.Context {
	return context.WithValue(ctx, sinkKey{}, &causeSink{log: true})
}

// HideCauses is v as a remote caller reads it: every gate verdict in it
// (an object with a gate, a result and a cause) has its cause in fixed
// words, at any depth, so the error a server persisted reaches only the
// person running Pacto. v itself when it holds no such cause; otherwise a
// JSON copy, so a value the server shares stays as it is.
func HideCauses(v any) any {
	b, err := json.Marshal(v)
	if err != nil || !bytes.Contains(b, []byte(`"cause"`)) {
		return v
	}
	d := json.NewDecoder(bytes.NewReader(b))
	d.UseNumber()
	var x any
	_ = d.Decode(&x) // json.Marshal wrote it
	if !hideCauses(x) {
		return v
	}
	return x
}

// hideCauses replaces every verdict's cause in x, reporting whether it did.
func hideCauses(x any) bool {
	hid := false
	switch t := x.(type) {
	case map[string]any:
		if c, ok := t["cause"].(string); ok && c != "" && t["gate"] != nil && t["result"] != nil {
			t["cause"], hid = CauseHidden, true
		}
		for _, v := range t {
			hid = hideCauses(v) || hid
		}
	case []any:
		for _, v := range t {
			hid = hideCauses(v) || hid
		}
	}
	return hid
}

// NameRegistry is how a refusal's message asks for the registry, in the
// same words on every surface (Arg).
var NameRegistry = Arg("--registry " + RegistryPlaceholder)

// Arg is how a refusal's message asks for the argument of flag (a CLI
// flag with its value, --owner <team>), in words every surface reads: the
// argument's name, with the flag for the CLI beside it, never the flag
// alone, which an agent over MCP cannot pass (unified audit R4-37).
func Arg(flag string) string {
	name, _, _ := strings.Cut(strings.TrimPrefix(flag, "--"), " ")
	return "give " + strings.ReplaceAll(name, "-", "_") + " (" + flag + " on the CLI)"
}
