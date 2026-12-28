package facts

import "testing"

// TestApplies (convergence round 4, item 13): whether an operation applies to its object's state is one server answer.
func TestApplies(t *testing.T) {
	for _, c := range []struct{ op, phase, by, want string }{
		{"fleetClusterApprove", "Available", "", "The cluster is available already, so there is nothing to approve."},
		{"fleetClusterApprove", "Pending", "", ""},
		{"approve:ns/op", "Approved", "", "It is approved already, so there is nothing left to decide."},
		{"approve:ns/op", "Held", "", ""},
		{"hold:ns/op", "succeeded", "", "It is succeeded already, so there is nothing left to decide."},
		{"withdraw:ns/op", "Held", "pacto", "Pacto proposed this change itself, so there is no request of yours to withdraw."},
		{"deliveryCancel", "Cancelled", "alice", "It is cancelled already, so there is nothing left to decide."},
		{"deliveryDecide", "Held", "", ""},
		{"blockPublish", "Approved", "pacto", ""},
	} {
		if got := Applies(c.op, c.phase, c.by); got != c.want {
			t.Errorf("Applies(%q, %q, %q) = %q, want %q", c.op, c.phase, c.by, got, c.want)
		}
	}
	in := Input{Live: &Live{Caller: &Caller{Mode: "local"}}}
	rows, _, err := personMay(in, Scope{Object: "team-a|decide|approve:ns/op|Approved|"})
	if err != nil || len(rows) != 1 || rows[0] != "allowed=true&ask=&na=It+is+approved+already%2C+so+there+is+nothing+left+to+decide.&who=a&why=change" {
		t.Fatalf("person.may with a state = %v %v", rows, err)
	}
	if rows, _, _ := personMay(in, Scope{Object: "team-a|decide"}); rows[0] != "allowed=true&ask=&who=a&why=change" {
		t.Fatalf("person.may with no state = %v", rows)
	}
}
