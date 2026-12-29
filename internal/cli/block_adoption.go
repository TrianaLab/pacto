package cli

import (
	"cmp"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"strings"

	"github.com/spf13/cobra"
	"github.com/spf13/pflag"

	"github.com/trianalab/pacto/v5/internal/app"
	"github.com/trianalab/pacto/v5/pkg/block"
	"github.com/trianalab/pacto/v5/pkg/delivery"
	"github.com/trianalab/pacto/v5/pkg/refusal"
)

// adoptArgs are the flags of pacto block plan for kinds whose plan carries a
// patch to commit (adoption): which object, which step, and where the patch
// is written.
type adoptArgs struct {
	kind, step, out string
	force           bool
}

func (a *adoptArgs) register(f *pflag.FlagSet) {
	f.StringVar(&a.kind, "kind", "", "with adoption/<name>: the kind of the object, Application, Kustomization or HelmRelease (default: any of them)")
	f.StringVar(&a.step, "step", "", "with adoption/<name>: the step to plan, gate, oci or revert (default: the next one)")
	f.StringVar(&a.out, "out", "", "write the plan as JSON to this local file, the plan.json pacto block publish --plan reads; with adoption/<name>, the annotation patch the operator applies")
	f.BoolVar(&a.force, "force", false, "with --out: overwrite the file when it exists")
}

// edit is the adoption plan's values the flags and namespace set, nil when
// they set none.
func (a *adoptArgs) edit(namespace string) *block.Edit {
	v := map[string]any{}
	for k, s := range map[string]string{"kind": a.kind, "namespace": namespace, "step": a.step} {
		if s != "" {
			v[k] = s
		}
	}
	if len(v) == 0 {
		return nil
	}
	return &block.Edit{Values: v}
}

// check refuses the patch options for a kind whose plan carries no patch.
func (a *adoptArgs) check(c block.Change, output string) error {
	if c.Kind == block.KindAdoption || output != "patch" && a.kind == "" && a.step == "" {
		return nil
	}
	return refusal.New(refusal.ArgumentInvalid, "--output", "The flags -o patch, --kind and --step plan an adoption: pacto block plan adoption/<name>")
}

// write writes to --out the patch an adoption plan p carries, or any other
// plan as the JSON pacto block publish --plan reads (unified audit R7-33: the
// footer says to save it as plan.json), refusing to overwrite a file without
// --force. Nothing is written for a refused plan.
func (a *adoptArgs) write(cmd *cobra.Command, p block.Plan, seen *app.BlockSeen, err error) error {
	if a.out == "" || err != nil {
		return err
	}
	flags := os.O_WRONLY | os.O_CREATE | os.O_EXCL
	if a.force {
		flags = os.O_WRONLY | os.O_CREATE | os.O_TRUNC
	}
	f, err := os.OpenFile(a.out, flags, 0o644)
	if errors.Is(err, fs.ErrExist) {
		return refusal.New(refusal.ArgumentInvalid, "--out", "The file "+a.out+" exists: pass --force to overwrite it")
	}
	if err != nil {
		return err
	}
	said := "the operator applies it once a person publishes the step"
	if p.Kind == block.KindAdoption {
		_, err = io.WriteString(f, adoptionPatch(p))
	} else {
		enc := json.NewEncoder(f)
		enc.SetIndent("", "  ")
		n := refusal.Next{PlanFile: a.out}
		view := app.BlockPlanView(p, seen)
		view.Next = app.FillNext(view.Next, n)
		err = enc.Encode(view)
		said = "a person publishes it with " + n.PublishCommand()
	}
	if cerr := f.Close(); err == nil {
		err = cerr
	}
	if err == nil {
		_, _ = fmt.Fprintf(cmd.ErrOrStderr(), "wrote %s: %s\n", a.out, said)
	}
	return err
}

// adoptionPatch is the annotation patch the adoption plan p carries, ""
// for any other plan.
func adoptionPatch(p block.Plan) string {
	if ap, ok := p.Detail.(*delivery.AdoptionPlan); ok {
		return ap.Patch
	}
	return ""
}

// printAdoptionPlan prints an adoption plan as text: the declaration to
// commit, the plan it produces, the applier, how to revert and what stops it.
func printAdoptionPlan(w io.Writer, p *delivery.AdoptionPlan) {
	line := func(k, v string) { _, _ = fmt.Fprintf(w, "%-14s%s\n", k, v) }
	line("declaration", p.Declaration)
	if p.Source != nil {
		line("plan", "Stage "+cmp.Or(p.Stage, "(the operator names it when it places the service)"))
		if p.Operation != "" {
			line("  operation", p.Operation)
		}
		line("  source", switchSide(p.Source.From, ""))
		_, _ = fmt.Fprintf(w, "%11s-> %s\n", "", switchSide(p.Source.To, p.Publisher))
		for k, v := range map[string]string{"  values": p.Values, "  project": p.Project} {
			if v != "" {
				line(k, v)
			}
		}
		if p.Objects != nil {
			line("  objects", p.Objects.Line())
		}
		line("  impact", p.Impact)
		line("  approval", p.Approval)
	}
	line("applier", p.Applier)
	line("revert", p.Revert)
	for _, r := range p.Refusals {
		line("refused", string(r.Code)+" "+r.Path+": "+r.Message)
		if r.CLI != "" {
			line("  next", r.CLI)
		}
	}
	if p.Commit != "" {
		_, _ = fmt.Fprintf(w, "commit instead:\n%s", p.Commit)
	}
	_, _ = fmt.Fprintf(w, "asOf %s  completeness %s\n", p.AsOf, p.Completeness)
}

// switchSide is one side of a source switch as a plan prints it: a git
// source with its URL, ref and path, an OCI one by repository and digest
// with who signed it.
func switchSide(s delivery.SourceRef, publisher string) string {
	if s.URL == "" {
		return "unknown"
	}
	out := s.Kind + " " + strings.TrimPrefix(s.URL, "oci://") + "@" + s.Revision
	if s.Kind != "oci" && s.Path != "" {
		out += " path " + s.Path
	}
	if s.Chart != "" {
		out += " chart " + s.Chart
	}
	if publisher != "" {
		out += "  (signed, publisher " + publisher + ")"
	}
	return out
}
