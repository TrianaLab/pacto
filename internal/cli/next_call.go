package cli

import (
	"strings"

	"github.com/spf13/cobra"
	"github.com/spf13/pflag"

	"github.com/trianalab/pacto/v5/pkg/block"
	"github.com/trianalab/pacto/v5/pkg/refusal"
)

// forCaller is r with its next step built from the caller's own call
// (unified audit R16-13, RC18), the one place a CLI refusal meets the
// parsed command that produced it: the registry the caller passed fills
// the registry placeholder, the block the caller named fills <ref>, and
// every flag the caller set that says where or how the command runs, not
// what it does (carried), is put on the next step when that command takes
// it and does not set it, so following a next step never loses what the
// caller typed. The flags that say what the command does (--set, --detail)
// are the next step's own, set or dropped on purpose, and the flag the
// refusal is about is never carried.
func forCaller(cmd *cobra.Command, r *refusal.Refusal) {
	r.CLI = callerStep(cmd, r.CLI, refusal.FlagOf(refusal.ArgOf(r.Path)))
	if f := cmd.Flags().Lookup("registry"); f != nil && f.Changed && f.Value.String() != "" {
		r.MCP = strings.ReplaceAll(r.MCP, refusal.RegistryPlaceholder, f.Value.String())
	}
	r.MCP = refusal.BlockFilled(r.MCP, blockRefArg(cmd))
	r.Agent = refusal.AgentStep(r.CLI)
}

// callerStep is next, a CLI step, built from the caller's call: its
// registry at the registry placeholder, its block at <ref>, its flags
// carried (skip excepted) and its plan file at plan.json.
func callerStep(cmd *cobra.Command, next, skip string) string {
	if f := cmd.Flags().Lookup("registry"); f != nil && f.Changed && f.Value.String() != "" {
		next = strings.ReplaceAll(next, refusal.RegistryPlaceholder, f.Value.String())
	}
	next = refusal.BlockFilled(next, blockRefArg(cmd))
	return planFile(cmd).Fill(carryCall(cmd, next, skip))
}

// planFile is the caller's state a next step names: the file its --out
// saved the plan to, so a step never says plan.json for plan4.json.
func planFile(cmd *cobra.Command) refusal.Next {
	if f := cmd.Flags().Lookup("out"); f != nil && f.Changed {
		return refusal.Next{PlanFile: f.Value.String()}
	}
	return refusal.Next{}
}

// noteForCaller is n, a plan note, with its command built from the caller's
// call as forCaller builds a refusal's.
func noteForCaller(cmd *cobra.Command, n *block.Note) {
	n.Command, n.Next = callerStep(cmd, n.Command, ""), planFile(cmd).Fill(n.Next)
	if n.Agent != "" {
		n.Agent = refusal.AgentStep(n.Command)
	}
}

// carryCall is next, a pacto command line, with each flag the caller set
// carried onto it when
// the next command takes it and does not set it; skip is the flag the
// refusal is about. A next step that is no pacto command is next as it is.
func carryCall(cmd *cobra.Command, next, skip string) string {
	words := refusal.ShellWords(next)
	if len(words) < 2 || words[0] != "pacto" {
		return next
	}
	target, rest, err := cmd.Root().Find(words[1:])
	if err != nil || target == cmd.Root() {
		return next
	}
	set, args := flagsSet(target, rest)
	if args > 1 {
		return next // a command with prose after it ("pacto block get x, then ..."): nothing is appended to prose
	}
	// the plan file and the output belong to the block the caller planned:
	// a step that plans another block (an adapter that must follow) never
	// overwrites the caller's plan
	sameBlock := target == cmd && len(rest) > 0 && rest[0] == blockRefArg(cmd)
	var add []string
	cmd.Flags().Visit(func(f *pflag.Flag) {
		if !carries(cmd, f.Name, sameBlock) || lookupFlag(target, f.Name) == nil || set[f.Name] || f.Name == skip {
			return
		}
		add = append(add, flagWords(f)...)
	})
	if len(add) == 0 {
		return next
	}
	return next + " " + strings.Join(add, " ")
}

// carries reports whether the flag name cmd's caller set is carried onto a
// next step: always, only onto the same block (sameBlock), or as a root
// flag.
func carries(cmd *cobra.Command, name string, sameBlock bool) bool {
	return carried[name] == carryAlways || carried[name] == carrySame && sameBlock || cmd.Root().PersistentFlags().Lookup(name) != nil
}

// How a flag the caller set is carried onto a next step: onto any command
// that takes it, or only onto the caller's own command on the same block
// (where the plan is saved: another block's plan is saved apart).
const (
	carryAlways = iota + 1
	carrySame
)

// carried are the flags that say where or how a command runs: the
// registry, the trust and signing inputs, the cluster scope, and for the
// same command on the same block the file the plan is saved to. How the
// output prints is the reader's, never carried: a read prints in its own
// formats, and the step reads the same on every surface. Every root
// flag (--output-format, --config) is carried too.
var carried = map[string]int{
	"registry": carryAlways, "trust-file": carryAlways, "sign-key": carryAlways, "on-behalf-of": carryAlways,
	"rekor-url": carryAlways, "namespace": carryAlways, "no-cluster": carryAlways,
	"out": carrySame,
}

// flagWords is f, a flag the caller set, as the words that set it again:
// one --name value per value of a repeated flag, --name alone for a true
// bool.
func flagWords(f *pflag.Flag) []string {
	if f.Value.Type() == "bool" {
		if f.Value.String() == "true" {
			return []string{"--" + f.Name}
		}
		return []string{"--" + f.Name + "=" + f.Value.String()}
	}
	values := []string{f.Value.String()}
	if s, ok := f.Value.(pflag.SliceValue); ok {
		values = s.GetSlice()
	}
	var out []string
	for _, v := range values {
		out = append(out, "--"+f.Name, refusal.ShellQuote(v))
	}
	return out
}

// blockRefArg is the block a pacto block command names, its first argument
// (kind/name or an oci:// reference), "" for any other command.
func blockRefArg(cmd *cobra.Command) string {
	args := cmd.Flags().Args()
	if cmd.Parent() == nil || cmd.Parent().Name() != "block" || len(args) == 0 {
		return ""
	}
	return args[0]
}

// flagsSet is the names of the flags of target that words set and how
// many positional words they hold, read without parsing them into target,
// which may be the caller's own command.
func flagsSet(target *cobra.Command, words []string) (map[string]bool, int) {
	set, args := map[string]bool{}, 0
	for i := 0; i < len(words); i++ {
		name, _, inline := strings.Cut(words[i], "=")
		var f *pflag.Flag
		switch {
		case strings.HasPrefix(name, "--"):
			f = lookupFlag(target, name[2:])
		case strings.HasPrefix(name, "-") && len(name) == 2:
			if f = target.Flags().ShorthandLookup(name[1:]); f == nil {
				f = target.InheritedFlags().ShorthandLookup(name[1:])
			}
		default:
			args++
			continue
		}
		if f != nil {
			set[f.Name] = true
		}
		if !inline && (f == nil || f.NoOptDefVal == "") && i+1 < len(words) && !strings.HasPrefix(words[i+1], "-") {
			i++ // its value is the next word (an unknown flag's too: never counted as prose)
		}
	}
	return set, args
}

// lookupFlag is c's flag name, its own or one it inherits from a parent.
func lookupFlag(c *cobra.Command, name string) *pflag.Flag {
	if f := c.Flags().Lookup(name); f != nil {
		return f
	}
	return c.InheritedFlags().Lookup(name)
}
