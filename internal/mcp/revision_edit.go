package mcp

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/trianalab/pacto/v5/internal/app"
	"github.com/trianalab/pacto/v5/pkg/contract"
	"github.com/trianalab/pacto/v5/pkg/diff"
	"github.com/trianalab/pacto/v5/pkg/fleet"
	"github.com/trianalab/pacto/v5/pkg/impact"
	"github.com/trianalab/pacto/v5/pkg/producer"
	"github.com/trianalab/pacto/v5/pkg/refusal"
	"github.com/trianalab/pacto/v5/pkg/tasks"
)

// RevisionEdit is what an edit of a published revision answers as its
// plan's detail: the changes, warnings and impact a local pacto_edit
// answers, why the impact is unknown when it is, and who acts on the
// published revision.
type RevisionEdit struct {
	Changes  []string    `json:"changes"`
	Warnings []string    `json:"warnings,omitempty"`
	Impact   *EditImpact `json:"impact,omitempty"`
	// ImpactUnknown says why Impact is absent: who the edit affects is
	// unknown, never none.
	ImpactUnknown string `json:"impactUnknown,omitempty"`
	// ImpactNext is the command and the tool call that answer an unknown
	// impact, built from the registry the edit names (unified audit V21).
	ImpactNext *ImpactNext `json:"impactNext,omitempty"`
	Executor   string      `json:"executor,omitempty"`
}

// ImpactNext answers an unknown impact: CLI reads the organization index
// the impact needs (and says why it does not read), MCP the server that
// reads it.
type ImpactNext struct {
	CLI string `json:"cli"`
	MCP string `json:"mcp"`
}

// AtRegistry is r with the step that answers its unknown impact for an
// edit published to registry; r itself when the impact is known.
func (r RevisionEdit) AtRegistry(registry string) any {
	if r.ImpactUnknown != "" && registry != "" {
		r.ImpactNext = &ImpactNext{CLI: "pacto block list --registry " + registry + " --kind service",
			MCP: "ask the person to restart this server as pacto mcp --fleet --index " + tasks.IndexOf(registry) + " --registry " + registry + ", then plan again"}
	}
	return r
}

// ImpactFunc analyses req over the fleet snapshot snap.
type ImpactFunc func(ctx context.Context, snap *fleet.FleetSnapshot, req ImpactRequest) (*impact.Result, error)

// RevisionEditor is pacto_edit's engine as the block kernel's service
// planner edits a published revision with (app.ContractEditor): the edit
// set names decodes into pacto_edit's input, gets every check pacto_edit
// runs (validate is the check pacto_check runs) and is written into the
// revision's folder, the planner's own. Its impact is analysed by
// analyse over the snapshot the planner passes; with neither it is
// unknown. A reference to a local contract is refused ExecuteNeedsStdio:
// a published revision has no folder beside it to read.
func RevisionEditor(validate Validator, analyse ImpactFunc) app.ContractEditor {
	return func(ctx context.Context, dir string, set map[string]any, snap *fleet.FleetSnapshot) (any, error) {
		input, err := revisionEditInput(set)
		if err != nil {
			return nil, err
		}
		input.Path = dir
		var opts EditOptions
		var impactErr error
		if snap != nil && analyse != nil {
			opts.Impact = func(ctx context.Context, service, oldDir, newDir string) (*impact.Result, error) {
				var domain string
				if v, err := fleet.NewQuery(snap).GetService(service); err == nil {
					domain = v.Service.Domain
				}
				var res *impact.Result
				atEditVersion(ctx, oldDir, newDir, set["version"])
				res, impactErr = analyse(ctx, snap, ImpactRequest{OldRef: oldDir, NewRef: newDir, Domain: domain, NewDirName: filepath.Base(dir)})
				return res, impactErr
			}
		}
		res, err := Edit(ctx, validate, opts, input)
		if err != nil {
			return nil, asServicePlan(err)
		}
		out := RevisionEdit{Changes: res.Changes, Warnings: res.Warnings, Impact: res.Impact, Executor: res.Executor}
		switch {
		case out.Impact != nil:
		case impactErr != nil:
			out.ImpactUnknown = fmt.Sprintf("impact could not be computed (%v), so who this edit affects is not known", impactErr)
		default:
			out.ImpactUnknown = noSnapshot
		}
		return out, nil
	}
}

// asServicePlan is err with a pacto_edit next step (tasks.ParseCall) made
// the pacto_block_plan call that makes the same edit of the published
// revision: its folder is this edit's own stage, which no caller can name.
func asServicePlan(err error) error {
	r, ok := refusal.As(err)
	if !ok {
		return err
	}
	calls, perr := tasks.ParseCall(r.MCP)
	if perr != nil || len(calls) != 1 || calls[0].Tool != "pacto_edit" {
		return err
	}
	edit := map[string]any{}
	for k, v := range calls[0].Args {
		if k == "path" {
			continue
		}
		edit[k] = v
		if s, ok := v.(string); ok {
			var typed any
			if json.Unmarshal([]byte(s), &typed) == nil {
				edit[k] = typed // the block plan takes each edit argument as typed JSON
			}
		}
	}
	c := *r
	c.MCP = refusal.MCPCall("pacto_block_plan", map[string]any{"kind": "service", "name": "<service>", "edit": edit, "registry": refusal.RegistryPlaceholder})
	return &c
}

// atEditVersion sets the version of the edited contract staged in newDir
// to the one the plan publishes (app.EditVersion over the revision in
// oldDir), so the impact names the version the plan declares, never the
// unraised one (unified audit V21). A contract that does not read stays as
// staged: the impact then says what it read.
func atEditVersion(ctx context.Context, oldDir, newDir string, set any) {
	oldRaw, err1 := os.ReadFile(filepath.Join(oldDir, "pacto.yaml"))
	newRaw, err2 := os.ReadFile(filepath.Join(newDir, "pacto.yaml"))
	if err1 != nil || err2 != nil {
		return
	}
	from, err1 := contract.Parse(bytes.NewReader(oldRaw))
	to, err2 := contract.Parse(bytes.NewReader(newRaw))
	if err1 != nil || err2 != nil {
		return
	}
	v, err := app.EditVersion(diff.Compare(ctx, from, to, os.DirFS(oldDir), os.DirFS(newDir)), from.Service.Version, set)
	if err != nil || v == to.Service.Version {
		return
	}
	if raw, err := producer.SetYAML(newRaw, []string{"service", "version"}, v); err == nil {
		_ = os.WriteFile(filepath.Join(newDir, "pacto.yaml"), raw, 0o600) // the stage is this edit's own temporary folder
	}
}

// revisionEditInput is the pacto_edit input set names, each key one of
// pacto_edit's arguments with its typed JSON value; a value of another
// type is ArgumentInvalid at its key, and a local contract reference
// ExecuteNeedsStdio.
func revisionEditInput(set map[string]any) (EditInput, error) {
	var in EditInput
	raw, _ := json.Marshal(set) //nolint:errchkjson // decoded JSON always re-encodes
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&in); err != nil {
		at := "edit"
		var typed *json.UnmarshalTypeError
		if errors.As(err, &typed) {
			at += "." + typed.Field
		}
		return in, refusal.New(refusal.ArgumentInvalid, at, "the edit takes pacto_edit's arguments, each as typed JSON (an array or an object, never a JSON string): "+err.Error())
	}
	return in, localRef(in)
}

// addedRef is one contract reference an edit adds, at the input path it
// came from.
type addedRef struct{ at, ref string }

// addedRefs are the contract references in adds: configurations,
// dependencies, policies and environment offerings.
func addedRefs(in EditInput) []addedRef {
	var refs []addedRef
	add := func(key string, i int, ref string) {
		refs = append(refs, addedRef{fmt.Sprintf("edit.%s[%d].ref", key, i), ref})
	}
	for i, r := range in.AddConfigurationRefs {
		add("add_configuration_refs", i, r.Ref)
	}
	for i, r := range in.AddDependencies {
		add("add_dependencies", i, r.Ref) // a dependency by name, or an external one, has none
	}
	for i, r := range in.AddPolicyRefs {
		add("add_policy_refs", i, r.Ref)
	}
	for i, e := range in.AddEnvironments {
		if e.Offering != nil {
			refs = append(refs, addedRef{fmt.Sprintf("edit.add_environments[%d].offering.ref", i), e.Offering.Ref})
		}
	}
	return refs
}

// offeringRefNext is the listing a reference that is no offering
// reference is fixed with (cold test r12 C25).
const offeringRefNext = `pacto_block_list {"kind":"offering"}`

// missingLocalRef refuses the first reference in that is neither an
// oci:// reference nor a folder beside dir, the service's folder (cold test
// r12 C25): a bare offering name is never read as a path, and the refusal
// names no folder Pacto staged the edit in.
func missingLocalRef(dir string, in EditInput) error {
	for _, r := range addedRefs(in) {
		// a dependency may name a service that is not published yet
		if r.ref == "" || strings.Contains(r.ref, "://") || strings.HasPrefix(r.at, "edit.add_dependencies") {
			continue
		}
		if _, err := os.Stat(filepath.Join(dir, r.ref)); err != nil {
			return refusal.New(refusal.ArgumentInvalid, strings.TrimPrefix(r.at, "edit."), r.ref+" is no offering reference and no folder beside the service: "+
				"name the offering by the oci:// reference pacto_block_list {kind: offering} lists, or a folder that holds a pacto.yaml").
				WithCLI("pacto block list --registry <registry> --kind offering").WithMCP(offeringRefNext)
		}
	}
	return nil
}

// localRef refuses the first contract in reached by a local reference
// rather than oci://: an edit of a published revision reads no folder.
func localRef(in EditInput) error {
	refs := addedRefs(in)
	for _, r := range refs {
		if r.ref != "" && !strings.HasPrefix(r.ref, contract.OCIScheme) { // an empty one fails validation
			return refusal.New(refusal.ExecuteNeedsStdio, r.at, r.ref+" is a local contract, read from a folder, and a published revision has none beside it: "+
				"reference the published contract by oci://, or edit the service's folder beside it: pacto block plan service/./<dir> on the CLI, or pacto_edit over pacto mcp --transport stdio").
				WithCLI("pacto block plan service/./<dir>")
		}
	}
	return nil
}
