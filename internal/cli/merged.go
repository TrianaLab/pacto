package cli

import (
	"cmp"
	"context"
	"fmt"
	"strings"

	"github.com/spf13/cobra"
	"github.com/spf13/pflag"

	"github.com/trianalab/pacto/v5/pkg/tasks"
)

// mergeCommands folds every tasks.Merges row into the tree (decision D10):
// the old command stays at its old path, hidden, and says its new name when
// it runs; the new command gains the row's flags, which run the old
// command's behaviour with the old command's flags. pacto <old> <args> and
// pacto <new> <Flags> <args> run one implementation.
// ponytail: the old command object holds the implementation for the one
// release the alias lives; when the alias goes, its constructor moves behind
// the new command's flag.
func mergeCommands(root *cobra.Command) {
	choices := map[*pflag.Flag][]string{}
	for _, m := range tasks.Merges {
		old, nw := mustFind(root, m.Old), mustFind(root, m.New)
		absorb(nw, old, m, choices)
		hideMerged(old, m)
	}
	for f, values := range choices {
		f.Usage = "what to show instead of the default: " + joinOr(values)
	}
	normalizeMergedFlags(root)
}

// normalizeMergedFlags makes each tasks.FlagMerges old flag name a hidden
// alias of its new one on every command.
func normalizeMergedFlags(root *cobra.Command) {
	root.SetGlobalNormalizationFunc(func(_ *pflag.FlagSet, name string) pflag.NormalizedName {
		if n, ok := tasks.FlagMerges[name]; ok {
			return pflag.NormalizedName(n)
		}
		return pflag.NormalizedName(name)
	})
}

func mustFind(root *cobra.Command, path string) *cobra.Command {
	c, rest, err := root.Find(strings.Fields(path))
	if err != nil || len(rest) > 0 || c.CommandPath() != "pacto "+path {
		panic("tasks.Merges names no command pacto " + path)
	}
	return c
}

// mergeCall is how a merged command reads on its new path.
func mergeCall(m tasks.Merge) string {
	return strings.Join(append([]string{"pacto", m.New}, m.Flags...), " ")
}

// mergedFlagAnnotation marks a flag a command has because a merged command
// folded into it: the parameter is the merged command's, under its old
// path.
const mergedFlagAnnotation = "pacto.merged"

// viaMergeKey marks a run of the old command that its new path started, so
// the old name's note is not printed.
type viaMergeKey struct{}

// hideMerged hides the old command and makes it say its new name.
func hideMerged(old *cobra.Command, m tasks.Merge) {
	old.Hidden = true
	note := "pacto " + m.Old + " is now " + mergeCall(m) + "; the old name is removed in the next release"
	old.Long = note + ".\n\n" + cmp.Or(old.Long, old.Short)
	pre := old.PreRunE
	old.PreRunE = func(cmd *cobra.Command, args []string) error {
		if cmd.Context() == nil || cmd.Context().Value(viaMergeKey{}) == nil {
			_, _ = fmt.Fprintln(cmd.ErrOrStderr(), note)
		}
		if pre != nil {
			return pre(cmd, args)
		}
		return nil
	}
}

// absorb gives nw the flag that selects old's behaviour and old's own
// flags, and runs old when that flag is set.
func absorb(nw, old *cobra.Command, m tasks.Merge, choices map[*pflag.Flag][]string) {
	if old.RunE == nil {
		panic("pacto " + m.Old + " has no RunE to merge")
	}
	name := strings.TrimPrefix(m.Flags[0], "--")
	own := old.LocalFlags().Lookup(name) != nil
	switch {
	case own:
	case len(m.Flags) == 1:
		if nw.Flags().Lookup(name) == nil {
			nw.Flags().Bool(name, false, lowerFirst(old.Short))
			_ = nw.Flags().SetAnnotation(name, mergedFlagAnnotation, []string{m.Old})
		}
	default:
		if nw.Flags().Lookup(name) == nil {
			nw.Flags().String(name, "", "")
			_ = nw.Flags().SetAnnotation(name, mergedFlagAnnotation, []string{m.Old})
		}
		f := nw.Flags().Lookup(name)
		choices[f] = append(choices[f], m.Flags[1])
	}
	active := func() bool { return selected(nw, old, m) }
	when := "with " + strings.Join(m.Flags, " ")
	if own { // old's own flag selects it at any value: the value in Flags is only the alias's
		when = "with " + m.Flags[0]
	}
	old.LocalFlags().VisitAll(func(f *pflag.Flag) {
		if f.Name == "help" || nw.Flags().Lookup(f.Name) != nil {
			return
		}
		c := *f // shares f.Value, so old reads what nw parsed
		// old checks its own required flags when it runs
		c.Annotations = map[string][]string{mergedFlagAnnotation: {m.Old}}
		if c.Shorthand != "" && nw.Flags().ShorthandLookup(c.Shorthand) != nil {
			c.Shorthand = ""
		}
		if c.Name != name {
			c.Usage = f.Usage + " (" + when + ")"
		}
		nw.Flags().AddFlag(&c)
	})
	args, run := nw.Args, nw.RunE
	keepRunSite(nw)
	required := requiredFlags(nw)
	nw.Args = func(cmd *cobra.Command, a []string) error {
		// nw's required flags hold only on nw's own behaviour; old's are
		// checked when old runs
		for _, f := range required {
			if active() {
				delete(f.Annotations, cobra.BashCompOneRequiredFlag)
			} else {
				_ = cmd.MarkFlagRequired(f.Name)
			}
		}
		if active() {
			return old.ValidateArgs(a)
		}
		if args == nil {
			return nil
		}
		return args(cmd, a)
	}
	nw.RunE = func(cmd *cobra.Command, a []string) error {
		if !active() {
			return run(cmd, a)
		}
		return runMerged(cmd, old, name, own, when, a)
	}
}

// selected is whether nw's flags select merge m's old behaviour: old's own
// flag set at any value, the bool flag on, or the flag at m's value.
func selected(nw, old *cobra.Command, m tasks.Merge) bool {
	name := strings.TrimPrefix(m.Flags[0], "--")
	switch {
	case old.LocalFlags().Lookup(name) != nil:
		return nw.Flags().Changed(name)
	case len(m.Flags) == 1:
		on, _ := nw.Flags().GetBool(name)
		return on
	}
	v, _ := nw.Flags().GetString(name)
	return v == m.Flags[1]
}

// mergedOld is the merged command cmd runs because its flags select one
// (tasks.Merges), with the call that selects it; nil when they select none.
// What cmd reads is then old's (requireSource).
func mergedOld(cmd *cobra.Command) (*cobra.Command, tasks.Merge) {
	for _, m := range tasks.Merges {
		if cmd.CommandPath() != "pacto "+m.New {
			continue
		}
		if old, rest, err := cmd.Root().Find(strings.Fields(m.Old)); err == nil && len(rest) == 0 && selected(cmd, old, m) {
			return old, m
		}
	}
	return nil, tasks.Merge{}
}

// runMerged runs old with the flags its new path set.
func runMerged(cmd, old *cobra.Command, mode string, own bool, when string, args []string) error {
	var err error
	old.InheritedFlags() // shares the parents' flags, already parsed
	cmd.LocalFlags().VisitAll(func(f *pflag.Flag) {
		if err != nil || !f.Changed || (f.Name == mode && !own) {
			return
		}
		dst := old.LocalFlags().Lookup(f.Name)
		if dst == nil {
			err = fmt.Errorf("--%s does not apply %s", f.Name, when)
			return
		}
		if dst.Value != f.Value {
			err = copyFlag(dst, f)
		}
		dst.Changed = true
	})
	if err != nil {
		return err
	}
	if err := old.ValidateRequiredFlags(); err != nil {
		return err
	}
	if err := old.ValidateFlagGroups(); err != nil {
		return err
	}
	old.SetContext(context.WithValue(cmd.Context(), viaMergeKey{}, true))
	if old.PreRunE != nil {
		if err := old.PreRunE(old, args); err != nil {
			return err
		}
	}
	return old.RunE(old, args)
}

// requiredFlags are cmd's flags marked required.
func requiredFlags(cmd *cobra.Command) []*pflag.Flag {
	var out []*pflag.Flag
	cmd.LocalFlags().VisitAll(func(f *pflag.Flag) {
		if len(f.Annotations[cobra.BashCompOneRequiredFlag]) > 0 {
			out = append(out, f)
		}
	})
	return out
}

func copyFlag(dst, src *pflag.Flag) error {
	if s, ok := src.Value.(pflag.SliceValue); ok {
		if d, ok := dst.Value.(pflag.SliceValue); ok {
			return d.Replace(s.GetSlice())
		}
	}
	return dst.Value.Set(src.Value.String())
}

func lowerFirst(s string) string {
	if s == "" {
		return s
	}
	return strings.ToLower(s[:1]) + s[1:]
}

// joinOr joins values as "a, b or c".
func joinOr(values []string) string {
	if len(values) < 2 {
		return strings.Join(values, "")
	}
	return strings.Join(values[:len(values)-1], ", ") + " or " + values[len(values)-1]
}
