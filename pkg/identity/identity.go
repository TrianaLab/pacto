// Package identity is the one identity record (R17-20, RC38): every spelling an event, a draft or a signature names a
// person, an agent or a system by resolves to one ID here, so a list of who did what shows one row per identity. A
// person is their login, whatever its case and whether the OIDC prefix is written (oidc:alice@example.com and
// alice@example.com are Alice once); an agent is agent:<name>, whether it acted under its Kubernetes service account
// (system:serviceaccount:<namespace>:<name>) or on behalf of a person (agent:claude on behalf of ana@acme.io acts as
// agent:claude); a CI identity keeps its repository and ref.
package identity

import "strings"

// Kinds of identity.
const (
	Person = "person"
	Agent  = "agent"
	CI     = "ci"
	Other  = "other"
)

// Identity is one person, agent or system: its ID and its kind.
type Identity struct {
	ID   string
	Kind string
}

// Actor is how a record names user acting on behalf of behalf: "agent:claude on behalf of ana@acme.io", the spelling Of
// reads back; user alone when behalf is "" or user itself. Every writer of an actor annotation names an agent's person
// through it, so no record of an agent acting for a person drops who it acted for.
func Actor(user, behalf string) string {
	if behalf == "" || behalf == user {
		return user
	}
	return user + " on behalf of " + behalf
}

// Of is the identity actor names.
func Of(actor string) Identity {
	a := strings.TrimSpace(actor)
	if who, _, ok := strings.Cut(a, " on behalf of "); ok {
		a = strings.TrimSpace(who)
	}
	switch {
	case strings.HasPrefix(a, "system:serviceaccount:"):
		return Identity{ID: "agent:" + a[strings.LastIndex(a, ":")+1:], Kind: Agent}
	case strings.HasPrefix(a, "agent:"):
		return Identity{ID: a, Kind: Agent}
	case strings.HasPrefix(a, "repo:") || strings.HasPrefix(a, "project_path:"):
		return Identity{ID: a, Kind: CI}
	}
	if p := strings.TrimPrefix(strings.ToLower(a), "oidc:"); strings.Contains(p, "@") {
		return Identity{ID: p, Kind: Person}
	}
	return Identity{ID: a, Kind: Other}
}
