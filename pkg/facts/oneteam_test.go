package facts

import (
	"testing"

	"github.com/trianalab/pacto/v5/pkg/contract"
)

// TestOneTeamComparison (RC38, property): the scope of the caller's own teams (callersTeams, which lists the ladder and
// the previews in their To do) and the permission (MayOf) read the caller's teams by one rule, over every spelling of a
// team the fleet and the client use: for every caller spelling and scope spelling, a scope is the caller's own exactly
// when MayOf lets the caller edit what each of its teams owns.
func TestOneTeamComparison(t *testing.T) {
	spell := func(n string) []string {
		return []string{contract.Owner{Team: n}.KeyString(), contract.Owner{Team: n + "-team"}.KeyString(), contract.Owner{Team: "team-" + n}.KeyString(), contract.Owner{Team: "Team/" + n}.KeyString(), n, n + "-team"}
	}
	for _, mine := range spell("commerce") {
		c := Caller{Mode: "shared", Teams: []string{mine}, User: "ana"}
		for _, n := range []string{"commerce", "billing"} {
			for _, scope := range spell(n) {
				if _, ok := contract.TeamOfKey(scope); !ok {
					continue // a scope names owner keys
				}
				own, may := callersTeams(&c, scope), MayOf(c, scope, "edit").Allowed
				if own != may {
					t.Errorf("caller on %s, scope %s: callersTeams %t, MayOf %t", mine, scope, own, may)
				}
				if c.OnTeam(scope) != (n == "commerce") {
					t.Errorf("caller on %s: OnTeam(%s) = %t", mine, scope, c.OnTeam(scope))
				}
			}
		}
	}
}
