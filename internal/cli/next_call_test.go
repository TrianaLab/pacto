package cli

import (
	"testing"

	"github.com/spf13/cobra"

	"github.com/trianalab/pacto/v5/pkg/block"
	"github.com/trianalab/pacto/v5/pkg/refusal"
)

// nextCallRoot is a root with the flags a next step carries: block plan
// and block get as pacto has them, and a root flag.
func nextCallRoot(t *testing.T) (root, plan, get *cobra.Command) {
	t.Helper()
	root = &cobra.Command{Use: "pacto"}
	root.PersistentFlags().BoolP("verbose", "v", false, "")
	blk := &cobra.Command{Use: "block"}
	plan = &cobra.Command{Use: "plan", RunE: func(*cobra.Command, []string) error { return nil }}
	plan.Flags().String("registry", "", "")
	plan.Flags().String("out", "", "")
	plan.Flags().StringP("output", "o", "text", "")
	plan.Flags().StringArray("set", nil, "")
	plan.Flags().StringArray("trust-file", nil, "")
	plan.Flags().Bool("no-cluster", false, "")
	get = &cobra.Command{Use: "get", RunE: func(*cobra.Command, []string) error { return nil }}
	get.Flags().String("registry", "", "")
	get.Flags().String("detail", "", "")
	get.Flags().StringArray("trust-file", nil, "")
	get.Flags().Bool("no-cluster", false, "")
	blk.AddCommand(plan, get)
	root.AddCommand(blk)
	return root, plan, get
}

// TestForCallerCarriesTheCall (unified audit R16-13, RC18): a next step
// carries the registry, the block and every flag that says where the call
// runs that its command takes and does not set; the plan file only onto a
// plan of the same block, the output and the flags that say what the call
// does never, nor the flag the refusal is about; a next step that is no
// command or names no command of pacto stays as it is.
func TestForCallerCarriesTheCall(t *testing.T) {
	root, plan, _ := nextCallRoot(t)
	root.SetArgs([]string{"block", "plan", "policy/p1", "--registry", "reg.io/acme", "--out", "p4.json", "-o", "json", "--set", "a=1",
		"--trust-file", "t1.yaml", "--trust-file", "t 2.yaml", "--no-cluster", "-v"})
	if err := root.Execute(); err != nil {
		t.Fatal(err)
	}
	for _, c := range []struct{ path, next, want string }{
		{"edit.a", "pacto block plan policy/p1 --values-json '{}' --registry <host/path>",
			"pacto block plan policy/p1 --values-json '{}' --registry reg.io/acme --no-cluster --out p4.json --trust-file t1.yaml --trust-file 't 2.yaml' --verbose"},
		{"schema", "pacto block get <ref> --detail input_schema -v --trust-file x.yaml",
			"pacto block get policy/p1 --detail input_schema -v --trust-file x.yaml --no-cluster --registry reg.io/acme"},
		{"--trust-file", "pacto block plan adapter/a",
			"pacto block plan adapter/a --no-cluster --registry reg.io/acme --verbose"},
		{"x", "publish it first: pacto block publish --plan plan.json", "publish it first: pacto block publish --plan p4.json"},
		{"x", "pacto nosuch thing", "pacto nosuch thing"},
		{"x", "pacto block get <ref>, then move or retire what uses it", "pacto block get policy/p1, then move or retire what uses it"},
	} {
		r := &refusal.Refusal{Path: c.path, CLI: c.next}
		forCaller(plan, r)
		if r.CLI != c.want {
			t.Errorf("%s:\n got %s\nwant %s", c.next, r.CLI, c.want)
		}
	}
	n := &block.Note{Command: "pacto block get <ref> --detail schema", Next: "pacto block publish --plan plan.json", Agent: "x"}
	noteForCaller(plan, n)
	if n.Command != "pacto block get policy/p1 --detail schema --no-cluster --registry reg.io/acme --trust-file t1.yaml --trust-file 't 2.yaml' --verbose" ||
		n.Next != "pacto block publish --plan p4.json" || n.Agent != refusal.AgentStep(n.Command) {
		t.Errorf("%+v", n)
	}
	if blockRefArg(root) != "" || flagWords(plan.Flags().Lookup("no-cluster"))[0] != "--no-cluster" {
		t.Error("the root names no block")
	}
	_ = plan.Flags().Set("no-cluster", "false")
	if got := flagWords(plan.Flags().Lookup("no-cluster")); len(got) != 1 || got[0] != "--no-cluster=false" {
		t.Errorf("%v", got)
	}
}

// TestFlagsSetReadsAnInheritedShorthand: a parent's persistent shorthand
// (-v) is read as its flag on a command no flag was looked up on yet.
func TestFlagsSetReadsAnInheritedShorthand(t *testing.T) {
	_, _, get := nextCallRoot(t)
	if set, args := flagsSet(get, []string{"-v", "policy/p1"}); !set["verbose"] || args != 1 {
		t.Fatalf("flagsSet = %v %d, want verbose set and one positional word", set, args)
	}
}
