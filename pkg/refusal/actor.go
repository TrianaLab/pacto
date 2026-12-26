package refusal

import (
	"encoding/json"
	"regexp"
	"strings"
)

// Actor is who receives a next step: the person who signs as themselves,
// or an agent that only ever writes drafts (unified audit RC18).
type Actor string

// The two actors every next step is rendered for.
const (
	ActorPerson Actor = "person"
	ActorAgent  Actor = "agent"
)

// AgentKey is where the agent's own signing key goes in its form of a
// command: a key names no person, so whatever it signs is a draft.
const AgentKey = "<agent key>"

// AgentOnBehalfOf is where the person an agent acts for goes in its form
// of a command: a draft names them on every surface (unified audit
// R13-35, RC89), as pacto_block_publish's on_behalf_of does.
const AgentOnBehalfOf = "<person>"

// AgentDraftFlags are the flags that turn a command which would open a
// person's interactive Sigstore login into one that writes a draft a
// person accepts, for the person it names, signed by the agent's own key.
const AgentDraftFlags = "--draft --on-behalf-of " + AgentOnBehalfOf + " --sign-key " + AgentKey

// HandToPerson is how every step only a person takes ends, on every
// surface: the agent's part is to hand it over (unified audit R6-17).
const HandToPerson = "hand it to a person"

// loginCommand is a command that signs with a person's login when run as
// written: pacto block publish or pacto block preview.
var loginCommand = regexp.MustCompile(`pacto block (publish|preview)\b`)

// OpensLogin reports whether cmd, run as written, opens a person's
// interactive Sigstore login: a block publish or preview that names
// neither --draft nor a signing key.
func OpensLogin(cmd string) bool {
	return loginCommand.MatchString(cmd) && !strings.Contains(cmd, "--draft") && !strings.Contains(cmd, "--sign-key")
}

// AgentStep is the step an agent takes where a person runs cmd: "" when
// cmd is safe for an agent as written, HandToPerson when only a person can
// run it (publishing a pending draft signs as that person), else cmd with
// AgentDraftFlags after each command that would open a person's login.
// Every next step of every surface (a refusal, a note, a catalog entry, a
// plan's next step) is rendered through it, so no agent is ever handed a
// command that opens a person's login.
func AgentStep(cmd string) string {
	if !OpensLogin(cmd) {
		return ""
	}
	if strings.Contains(cmd, "--pending") {
		return HandToPerson
	}
	return loginCommand.ReplaceAllString(cmd, "$0 "+AgentDraftFlags)
}

// AgentPublishCommand is PersonPublishCommand as an agent runs it: it
// writes a draft the person accepts, never a person's login.
var AgentPublishCommand = AgentStep(PersonPublishCommand)

// PersonHandoffMCP is the MCP step of every code only a person clears by
// publishing the plan: the agent's pacto_block_publish keeps the plan as a
// draft the person accepts, never a read that changes nothing.
const PersonHandoffMCP = `pacto_block_publish {"intent_digest":"<intentDigest>","on_behalf_of":"` + AskPerson + `"}, which keeps the plan as a draft for the person: ` + HandToPerson

// UnreadableNext is the one next step of a RegistryUnreadable read of
// registry (and kind, "" for every kind), the same on the CLI, over MCP
// and in the catalog (unified audit R6-17): check the address and the
// credentials first, then list what the registry holds.
func UnreadableNext(registry, kind string) (cli, mcp string) {
	const check = ", which reads the registry: check its address and your credentials, then call again"
	cli = "pacto block list --registry " + quoteUnlessPlaceholder(registry)
	args := map[string]string{"registry": registry}
	if kind != "" {
		cli += " --kind " + kind
		args["kind"] = kind
	}
	raw, _ := json.Marshal(args) // a map of strings always marshals
	return cli + check, "pacto_block_list " + strings.NewReplacer(`\u003c`, "<", `\u003e`, ">").Replace(string(raw)) + check
}

// quoteUnlessPlaceholder is s as one shell word, a placeholder as typed.
func quoteUnlessPlaceholder(s string) string {
	if strings.HasPrefix(s, "<") && strings.HasSuffix(s, ">") {
		return s
	}
	return ShellQuote(s)
}
