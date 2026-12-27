package app

import (
	"cmp"

	"github.com/trianalab/pacto/v5/pkg/blockdraft"
	"github.com/trianalab/pacto/v5/pkg/refusal"
)

// Identity sources a WriteIdentity is read from.
const (
	// IdentityReviewed is a caller the apiserver reviewed (a
	// SelfSubjectReview through the kubeconfig, or the dashboard's login).
	IdentityReviewed = "reviewed"
	// IdentityToken is a caller a verified token names.
	IdentityToken = "token"
	// IdentityLocal is the local caller: the agent PACTO_AGENT names, or
	// "local", what a stdio MCP server names its caller too.
	IdentityLocal = "local"
)

// WriteIdentity is who writes or withdraws a block draft, read by one rule
// on every surface (unified audit R13-35, RC89): pacto block publish
// --draft and pacto block drafts --withdraw on the CLI, pacto_block_plan,
// pacto_block_publish and pacto_block_withdraw over MCP. User is who the
// cluster or a token names, else Local; Local is the local caller's name,
// the author every local draft records.
type WriteIdentity struct {
	User, Source, Local string
	Agent               bool
}

// LocalAuthor is the author a local draft records: the agent agentName
// names (PACTO_AGENT), else "local", as a stdio MCP server names its
// caller.
func LocalAuthor(agentName string) string { return cmp.Or(agentName, IdentityLocal) }

// CLIWriteIdentity is the CLI's caller: who the apiserver reviewed through
// the kubeconfig when it answered (user, an agent when the identity policy
// classes them so or agentName marks the run), else the local caller, an
// agent: no cluster never refuses a withdraw of the caller's own draft.
func CLIWriteIdentity(user string, agentClass bool, reviewErr error, agentName string) WriteIdentity {
	local := LocalAuthor(agentName)
	if reviewErr != nil || user == "" {
		return WriteIdentity{User: local, Source: IdentityLocal, Local: local, Agent: true}
	}
	return WriteIdentity{User: user, Source: IdentityReviewed, Local: local, Agent: agentClass || agentName != ""}
}

// MCPWriteIdentity is an MCP caller, as callerOf reads it (user, source):
// an MCP caller is an agent. Only a stdio caller (source local) is the
// local caller a local draft names; a token or reviewed caller of the
// shared /mcp is never it (sec-c SEC-C3-AGENT-02).
func MCPWriteIdentity(user, source string) WriteIdentity {
	w := WriteIdentity{User: user, Source: source, Agent: true}
	if source == IdentityLocal {
		w.Local = IdentityLocal
	}
	return w
}

// MayWithdraw is whether w withdraws draft d, the one rule of every
// surface: its author does (the caller the draft names with the same
// source, or the local caller a local draft names), and a person the cluster or a token verified withdraws any; an
// agent withdraws only its own. NotAllowed names who wrote it and that a
// person withdraws it.
func (w WriteIdentity) MayWithdraw(d blockdraft.Draft) error {
	switch {
	case d.Author == w.User && d.AuthorSource == w.Source,
		w.Local != "" && d.AuthorSource == IdentityLocal && d.Author == w.Local:
		return nil
	case !w.Agent && w.Source != IdentityLocal:
		return nil
	}
	return refusal.New(refusal.NotAllowed, "id", "an agent withdraws only its own draft, and "+d.ID+" is "+d.Author+"'s, not "+w.User+
		"'s: a person withdraws it with pacto block drafts --withdraw "+d.ID)
}
