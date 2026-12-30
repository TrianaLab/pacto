package contract

import (
	"slices"
	"strings"
	"unicode"
)

// This file is the one team module (RC38): every reading of a team string (its one form, its owner key, its vendor,
// whether two name one team) is a function here, and lib/team.ts is its client twin. TestNoLocalTeamTrim fails a team
// value cut, tested, case-folded or compared anywhere else, however the value is named.

// TeamName is a team reference in the one form every record is keyed by (R13-08, RC38): the one team normaliser, every team comparison and record key reads it; no package trims a team- prefix or -team suffix of its own: team-commerce, team/commerce,
// commerce-team, teams/commerce and team:commerce all read commerce.
// Spaces count as a separator (Team Bookings, payments team), and inner spaces read as hyphens.
func TeamName(s string) string {
	s = strings.ToLower(strings.TrimSpace(s))
	sep := func(r rune) bool { return r == '-' || r == '/' || r == ':' || unicode.IsSpace(r) }
	for {
		r, ok := strings.CutPrefix(s, "team")
		if ok && strings.HasPrefix(r, "s/") { // teams/ is the path form of the same prefix
			r = r[1:]
		}
		if !ok || r == "" || !sep(rune(r[0])) {
			break
		}
		s = strings.TrimLeftFunc(r, sep)
	}
	for r, ok := strings.CutSuffix(s, "team"); ok && r != "" && r[len(r)-1] != ':' && sep(rune(r[len(r)-1])); r, ok = strings.CutSuffix(s, "team") {
		s = strings.TrimRightFunc(r, func(c rune) bool { return c != ':' && sep(c) })
	}
	return strings.Join(strings.Fields(s), "-")
}

// InTeamForm reports whether s is written in TeamName's one form already (payments, not payments-team): a spelling
// question, which a hint that names the one form asks.
func InTeamForm(s string) bool { return TeamName(s) == s }

// TeamOfKey is the team an owner key names, in TeamName's one form (team:payments-team reads payments), and whether key
// is a team's owner key at all: the one reading of a team key, so no caller tests a team: prefix by hand (RC38).
func TeamOfKey(key string) (string, bool) {
	k, err := ParseOwnerKey(key)
	if err != nil || k.Kind != OwnerKindTeam {
		return "", false
	}
	return TeamName(k.Value), true
}

// SameTeam reports whether two team references name one team in any spelling (payments-team is payments): the one team
// comparison (RC38), as lib/team.ts sameTeam reads it. A reference that names no team names none other.
func SameTeam(a, b string) bool {
	return TeamName(a) != "" && TeamName(a) == TeamName(b)
}

// SameOwnerKey reports whether two owner keys name one owner: the same kind, and for a team the same TeamName (RC38: one
// comparison rule for every team key, whoever spelled it), for a DRI the same value.
func SameOwnerKey(a, b string) bool { return OwnerKeyIdentity(a) == OwnerKeyIdentity(b) }

// OwnerKeyIdentity is the owner a key names, comparable: the same kind, a team's value in TeamName's form, a DRI's
// as written, and a key that does not parse as itself (Kind empty, never equal to a parsed key's). Two keys name one
// owner exactly when their identities are equal (SameOwnerKey), so an index keyed by it finds every spelling of one.
func OwnerKeyIdentity(key string) OwnerKey {
	k, err := ParseOwnerKey(key)
	switch {
	case err != nil:
		return OwnerKey{Value: key}
	case k.Kind == OwnerKindTeam:
		k.Value = TeamName(k.Value)
	}
	return k
}

// externalOwnerPrefix marks an owner team that is an external system's vendor: owner.team external/stripe names Stripe.
const externalOwnerPrefix = "external/"

// ExternalVendorID is the external system an owner team names as its vendor, read in TeamName's one form
// (external/stripe, External/Stripe and external/stripe-team read stripe), and whether it names one: the one reading of
// that form, as lib/team.ts externalVendor reads it.
func ExternalVendorID(team string) (string, bool) {
	if id, ok := strings.CutPrefix(TeamName(team), externalOwnerPrefix); ok {
		return id, true
	}
	return "", false
}

// AppendTeam is teams with team added, unless it is empty or one of them already names it (SameTeam): a list of teams
// holds each team once, in the spelling that named it first.
func AppendTeam(teams []string, team string) []string {
	if team == "" || slices.ContainsFunc(teams, func(t string) bool { return SameTeam(t, team) }) {
		return teams
	}
	return append(teams, team)
}

// GroupNamesTeam reports whether an identity-provider group names team, both in any spelling: the group itself, or with a
// prefix only the prefix followed by the team. A Kubernetes system: group names no team, as every user carries one. The
// one group membership rule (RC38), so an approval and a team narrowing never disagree on who is on a team.
func GroupNamesTeam(group, prefix, team string) bool {
	if strings.HasPrefix(group, "system:") {
		return false
	}
	rest, ok := strings.CutPrefix(group, prefix)
	return ok && SameTeam(rest, team)
}

// TeamOfGroup is the team a session group names, in TeamName's one form, and whether it names one: a plain group name
// (payments-team reads payments); a kind-qualified group (system:authenticated) or one of Pacto's own role groups
// (pacto-admins) names no team.
func TeamOfGroup(group string) (string, bool) {
	if strings.Contains(group, ":") || strings.HasPrefix(group, "pacto-") {
		return "", false
	}
	return TeamName(group), true
}
