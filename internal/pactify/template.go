package pactify

import (
	"bytes"
	"cmp"
	"context"
	"errors"
	"fmt"
	"io/fs"
	"maps"
	"os"
	"path"
	"path/filepath"
	"slices"
	"strings"
	"testing/fstest"
	"time"

	"gopkg.in/yaml.v3"

	"github.com/trianalab/pacto/v5/pkg/block"
	"github.com/trianalab/pacto/v5/pkg/contract"
	"github.com/trianalab/pacto/v5/pkg/fleet"
	"github.com/trianalab/pacto/v5/pkg/ignore"
	"github.com/trianalab/pacto/v5/pkg/override"
	"github.com/trianalab/pacto/v5/pkg/refusal"
	"github.com/trianalab/pacto/v5/pkg/validation"
	"github.com/trianalab/pacto/v5/pkg/words"
)

// dropped are the golden path's own values a created service does not carry
// over, as dot paths.
var dropped = []string{"service.summary", "service.lifecycle", "service.offering", "service.domain", "metadata.repo", "metadata.summary"}

// notCopied are the path files a created service does not get: its contract is
// created, its lock pins the path's references, a bundle never holds its
// .pactoignore, its variables are rendered into the files they bind, and
// the inferred record publishing added describes the path's folder (its
// skeletons), never the service.
var notCopied = []string{"pacto.yaml", "pacto.lock", ignore.IgnoreFileName, block.VariablesFile, contract.InferredRecordFile}

// Copied reports whether a service created from a golden path gets the
// path's file name.
func Copied(name string) bool {
	return !slices.ContainsFunc(notCopied, func(n string) bool { return strings.EqualFold(n, name) })
}

// TemplateOptions refuses what creating from a golden path cannot do, and
// delivery options that do not go together.
func TemplateOptions(opts Options) error {
	switch {
	case opts.Template == nil:
		return nil
	case opts.Owner == "":
		return errors.New("a service created from a golden path needs the team that owns it: pass --owner")
	case len(opts.FleetRoots) > 0:
		return errors.New("creating from a golden path reads no other services' contracts: drop --fleet")
	case len(opts.Inferred) > 0 || opts.Cluster != nil:
		return errors.New("creating from a golden path reads no running workload: drop --cluster")
	}
	return checkDeliveryOptions(opts) // the delivery options, checked before the path is read
}

// signKey is where a service created from a golden path keeps its own
// signing key: the path's signer is never carried over.
const signKey = "cosign.key"

// fromTemplate plans pacto.yaml and the path's files from the golden path:
// identity reset, publish rewritten, the caller's values applied, the template
// marker removed, the fixed inputs and origin set, then the whole folder
// validated before anything is planned.
func (p *planner) fromTemplate(ctx context.Context) error {
	t := p.opts.Template
	if _, err := os.Stat(p.r.Path); err == nil {
		return fmt.Errorf("%s already exists: a service is created from a golden path only in a folder with no contract", p.r.Path)
	}
	raw, err := fs.ReadFile(t.FS, "pacto.yaml")
	if err != nil {
		return fmt.Errorf("reading the golden path %s: %w", t.Ref, err)
	}
	path, err := contract.Parse(bytes.NewReader(raw))
	if err != nil {
		return fmt.Errorf("reading the golden path %s: %w", t.Ref, err)
	}
	if err := p.readPath(path); err != nil {
		return err
	}
	var m map[string]any
	_ = contract.DecodeYAML(raw, &m) // ponytail: Parse just read the same bytes
	if err := p.reset(path, m); err != nil {
		return err
	}
	registry := strings.Trim(strings.TrimPrefix(p.opts.Registry, "oci://"), "/")
	for _, f := range rewritePublish(m, path.Service.Name, p.r.Service, registry, p.opts.DescribeOnly) {
		p.found("%s", f)
	}
	m, err = p.applyValues(m)
	if err != nil {
		return err
	}
	text := MarshalContract(m)
	p.file("pacto.yaml", text)
	if err := p.copyTemplate(); err != nil {
		return err
	}
	c, err := contract.Parse(strings.NewReader(text))
	if err != nil {
		return fmt.Errorf("the contract created from %s is not valid: %w", t.Ref, err)
	}
	planned, err := p.overlay()
	if err != nil {
		return err
	}
	steps, err := p.plugins(ctx, path.Service.Template.Plugins, c, planned)
	if err != nil {
		return err
	}
	p.templateLines(path, c, m, registry)
	p.creationSteps(c, steps)
	return nil
}

// reset starts the created contract m from the golden path's: version
// 0.1.0, what the caller leaves out removed, what never carries over dropped
// and the readiness the path requires, not done.
func (p *planner) reset(path *contract.Contract, m map[string]any) error {
	m["service"].(map[string]any)["version"] = "0.1.0"
	if err := p.leaveOut(m); err != nil {
		return err
	}
	for _, k := range dropped {
		deletePath(m, k)
	}
	if r := requiredReadiness(path, cmp.Or(p.opts.Template.Now, time.Now())); r != nil {
		m["readiness"] = r
		p.next("readiness: %s required by %s %s, not done: add evidence for each", words.Count(len(path.Readiness.Claims), "check", "checks"), path.Service.Name, path.Service.Version)
	}
	if md, ok := m["metadata"].(map[string]any); ok && len(md) == 0 {
		delete(m, "metadata")
	}
	return nil
}

// overlay is what the folder will hold: every file planned, with the bytes
// on disk for the files it keeps and appends to.
func (p *planner) overlay() (fstest.MapFS, error) {
	overlay := fstest.MapFS{}
	for _, f := range p.r.Files {
		data := []byte(f.Content)
		if f.Action != Add {
			old, err := os.ReadFile(filepath.Join(p.r.Dir, f.Path))
			if err != nil {
				return nil, fmt.Errorf("reading %s, which the folder already holds: %w", f.Path, err)
			}
			if data = old; f.Action == Append {
				if len(old) > 0 && old[len(old)-1] != '\n' {
					data = append(data, '\n')
				}
				data = append(data, f.Content...)
			}
		}
		overlay[f.Path] = &fstest.MapFile{Data: data}
	}
	return overlay, nil
}

// applyValues applies the caller's values while service.template is still
// there, so a value under it reaches real keys, drops every null, then removes
// the marker and sets what the caller fixed: name, owner, domain and origin.
func (p *planner) applyValues(m map[string]any) (map[string]any, error) {
	t := p.opts.Template
	p.dropEnvironmentExpiryAndOwner(m)
	data, _ := yaml.Marshal(m) // ponytail: a map DecodeYAML filled always encodes
	data, err := override.Apply(data, t.Overrides)
	if err != nil {
		return nil, fmt.Errorf("applying the values to the golden path %s: %w", t.Ref, err)
	}
	m = nil
	_ = contract.DecodeYAML(data, &m) // ponytail: Apply's output is yaml.Marshal's
	pruneNulls(m)
	svc, ok := m["service"].(map[string]any)
	if !ok {
		return nil, fmt.Errorf("the values given for the golden path %s leave no service object", t.Ref)
	}
	delete(svc, "template")
	svc["name"] = p.r.Service
	svc["owner"] = map[string]any{"team": p.opts.Owner}
	if p.opts.Domain != "" {
		svc["domain"] = p.opts.Domain
	}
	origin := map[string]any{"ref": t.Ref, "digest": t.Digest}
	if t.Skeleton != "" {
		origin["skeleton"] = t.Skeleton
	}
	svc["origin"] = origin
	if sign, ok := pathOf(m, "publish.sign").(map[string]any); ok && p.opts.NoTransparencyLog {
		sign["transparencyLog"] = false
	}
	return m, nil
}

// dropEnvironmentExpiryAndOwner removes each environment's expires and owner,
// the path author's date and team, keeping its lifetime.
func (p *planner) dropEnvironmentExpiryAndOwner(m map[string]any) {
	var names []string
	envs, _ := m["environments"].([]any)
	for _, e := range envs {
		em, _ := e.(map[string]any)
		_, expires := em["expires"]
		_, owner := em["owner"]
		if expires || owner {
			delete(em, "expires")
			delete(em, "owner")
			names = append(names, fmt.Sprint(em["name"]))
		}
	}
	if len(names) > 0 {
		p.next("the golden path's environment expiry and owner were dropped (%s): set them for this service with pacto_edit", strings.Join(names, ", "))
	}
}

// copyTemplate plans every path file a created service gets, add-only.
func (p *planner) copyTemplate() error {
	t := p.opts.Template
	return fs.WalkDir(t.FS, ".", func(name string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() || !Copied(name) {
			return err
		}
		data, err := fs.ReadFile(t.FS, name)
		if err != nil {
			return fmt.Errorf("reading %s from the golden path %s: %w", name, t.Ref, err)
		}
		if slices.Contains(p.envFiles, name) {
			data = p.withoutLeftOut(data)
		}
		if bytes.Contains(data, []byte("PRIVATE KEY-----")) {
			return fmt.Errorf("the golden path %s ships a private key at %s: a service created from it signs with its own key, so the path is refused", t.Ref, name)
		}
		_, err = p.addFile(fromGoldenPath, name, data)
		return err
	})
}

// addFile plans a file a golden path or a plugin gives, add-only. A name
// that is not relative, climbs out or lies under .git is refused
// (block.CheckTemplatePath). A sensitive file is
// listed apart, for a person to confirm (confirmSensitive). With
// --delivery a file under delivery/ is left out, so the Pacto resource and
// Stages planned are the ones Pacto writes.
func (p *planner) addFile(from, name string, data []byte) (string, error) {
	if err := block.CheckTemplatePath(path.Clean(name)); err != nil {
		return "", fmt.Errorf("%s gives a file the creation cannot write: %w", from, err)
	}
	if p.opts.Delivery && strings.HasPrefix(strings.ToLower(name), "delivery/") {
		p.unknown("%s: %s gives this file, which was left out because --delivery writes the delivery files", name, from)
		return Keep, nil
	}
	action := p.file(name, string(data))
	if action != Keep && block.SensitiveTemplateFile(name, data) {
		p.r.Sensitive = append(p.r.Sensitive, name)
		if from != fromGoldenPath {
			p.r.pluginSensitive = append(p.r.pluginSensitive, name)
		}
	}
	return action, nil
}

// fromGoldenPath is the source addFile names for the golden path's own files.
const fromGoldenPath = "the golden path"

// validateTemplate validates the created contract over exactly what the
// bundle will hold: every file planned, the files the folder keeps as they are
// on disk, filtered by the .pactoignore planned. It runs once everything is
// planned, plugin output included, and any error refuses the creation.
func (p *planner) validateTemplate(ctx context.Context) error {
	t := p.opts.Template
	overlay, err := p.overlay()
	if err != nil {
		return err
	}
	m, _ := ignore.Load(overlay) // ponytail: a MapFS reads every file it holds
	text := overlay["pacto.yaml"].Data
	c, _ := contract.Parse(bytes.NewReader(text)) // ponytail: fromTemplate parsed the same text
	validate := t.Validate
	if validate == nil {
		validate = localStages
	}
	p.stages = validate(ctx, c, text, ignore.FS(overlay, m))
	if i := slices.IndexFunc(p.r.Steps, func(s fleet.CreationStep) bool { return s.Step == fleet.StepValidation }); i >= 0 {
		p.r.Steps[i] = validationStep(p.stages)
	}
	r := validation.Merged(p.stages)
	if r.IsValid() {
		return nil
	}
	lines := make([]string, len(r.Errors))
	for i, e := range r.Errors {
		lines[i] = e.Code + " " + e.Path + ": " + e.Message
	}
	// The refusal is the first error's catalog code, else ContractInvalid,
	// so pacto init --from codes it as pacto_block_plan and the dashboard do.
	code, path := refusal.ContractInvalid, "pacto.yaml"
	if c, ok := refusal.Parse(r.Errors[0].Code); ok {
		if e, _ := refusal.Lookup(c); e.Family != refusal.FamilyInfo {
			code, path = c, r.Errors[0].Path
		}
	}
	return refusal.New(code, path, fmt.Sprintf("the contract created from %s is not valid:\n%s", t.Ref, strings.Join(lines, "\n")))
}

// localStages validates with no resolver: references stay unchecked.
func localStages(_ context.Context, c *contract.Contract, raw []byte, fsys fs.FS) []validation.Stage {
	return validation.ValidateDocumentStages(c, contract.DecodeDocument(raw), fsys)
}

// templateLines reports what was read from the path, what did not carry over
// and what a person still has to do.
func (p *planner) templateLines(path, c *contract.Contract, m map[string]any, registry string) {
	t := p.opts.Template
	p.droppedLines(path, m)
	if hint := OwnerHint(p.opts.Owner); hint != "" {
		p.next("%s", hint)
	}
	if l := path.Service.Lifecycle; l != nil {
		next := "the golden path is deprecated since " + l.Deprecated
		if l.Successor != "" {
			next += "; successor " + l.Successor
		}
		p.next("%s", next)
	}
	if _, err := fs.Stat(t.FS, "pacto.lock"); err == nil {
		p.next("the golden path's pacto.lock pins its own references and was not copied: run pacto lock to pin the references")
	}
	p.pub = c.Publish
	if c.Publish == nil {
		return
	}
	if registry == "" && c.Publish.Bundle == "oci://registry.example/"+p.r.Service {
		p.unknown("registry: no --registry was given, so registry.example is a placeholder; pass --registry")
	}
	if s := c.Publish.Sign; s != nil && s.Key != "" {
		if _, err := os.Stat(filepath.Join(p.r.Dir, s.Key)); err != nil {
			p.next("put the signing key at %s: a cosign PEM private key, decrypted with COSIGN_PASSWORD", s.Key)
		}
	}
	p.next("run pacto publish --plan to see what publishing %s builds", p.r.Service)
}

// droppedLines names each of the path's own values the created contract does
// not hold.
func (p *planner) droppedLines(path *contract.Contract, m map[string]any) {
	for _, k := range dropped {
		if pathOf(m, k) != nil {
			continue
		}
		if v := pathOfContract(path, k); v != "" && k == "service.domain" {
			p.unknown("%s: the golden path's %s was not carried over; pass --domain", k, v)
		} else if v != "" {
			p.unknown("%s: the golden path's %s was not carried over", k, v)
		}
	}
}

// pathOfContract is what the path declared at a dropped dot path, for the
// Unknown line that names it.
func pathOfContract(c *contract.Contract, k string) string {
	switch k {
	case "service.summary":
		if c.Service.Summary != "" {
			return "summary"
		}
	case "service.lifecycle":
		if c.Service.Lifecycle != nil {
			return "lifecycle (" + c.Service.Lifecycle.String() + ")"
		}
	case "service.offering":
		if c.Service.Offering != "" {
			return "offering " + c.Service.Offering
		}
	case "service.domain":
		if c.Service.Domain != "" {
			return "domain " + c.Service.Domain
		}
	case "metadata.repo", "metadata.summary":
		if c.Metadata[strings.TrimPrefix(k, "metadata.")] != nil {
			return k
		}
	}
	return ""
}

// readinessExpiry is how long the readiness a created service starts with
// stays fresh. ponytail: a constant; a golden path value if anyone asks.
const readinessExpiry = 90 * 24 * time.Hour

// requiredReadiness is the readiness a service created from path starts with:
// the path's checks as required, none done. minScore, partialCredit and each
// claim's id, type, category, weight and description are kept; every status
// is not-done, the evidence names the path, the assessment expires 90 days
// after now and the path's history is dropped. Nil when the path declares
// no readiness.
func requiredReadiness(path *contract.Contract, now time.Time) map[string]any {
	r := path.Readiness
	if r == nil {
		return nil
	}
	out := map[string]any{"expires": now.Add(readinessExpiry).Format(time.DateOnly)}
	if r.MinScore != nil {
		out["minScore"] = *r.MinScore
	}
	if r.PartialCredit != nil {
		out["partialCredit"] = *r.PartialCredit
	}
	evidence := "required by golden path " + path.Service.Name + " " + path.Service.Version + "; add evidence"
	claims := make([]any, 0, len(r.Claims))
	for _, c := range r.Claims {
		claim := map[string]any{"id": c.ID, "type": c.Type, "status": contract.StatusNotDone, "evidence": evidence, "weight": c.Weight}
		if c.Category != "" {
			claim["category"] = c.Category
		}
		if c.Description != "" {
			claim["description"] = c.Description
		}
		claims = append(claims, claim)
	}
	out["claims"] = claims
	return out
}

// creationSteps lists how far the creation got, the plugin steps after
// validation. Only what Pacto established is done; the rest is planned,
// skipped or unknown with the reason.
func (p *planner) creationSteps(c *contract.Contract, plugins []fleet.CreationStep) {
	sig := p.opts.Template.Signature
	sig.Step = fleet.StepSignature
	if sig.Status == "" {
		sig.Status, sig.Detail = fleet.StepStatusUnknown, "signature not checked"
	}
	p.r.Steps = []fleet.CreationStep{sig,
		{Step: fleet.StepContract, Status: fleet.StepStatusPlanned, Detail: "planned at " + p.r.Path},
		{Step: fleet.StepValidation}} // validateTemplate fills it once everything is planned
	p.r.Steps = append(p.r.Steps, plugins...)
	p.r.Steps = append(p.r.Steps, []fleet.CreationStep{
		{Step: fleet.StepPublished, Status: fleet.StepStatusUnknown, Detail: "not observed at creation: publish the service with pacto publish"},
		{Step: fleet.StepFleet, Status: fleet.StepStatusUnknown, Detail: "not observed at creation: the fleet links the service to its golden path once a source reads it"},
		{Step: fleet.StepDeployed, Status: fleet.StepStatusUnknown, Detail: "not observed at creation: Pacto has seen no target that runs the service"},
		provisioningStep(c),
	}...)
}

// deliveryStep reports the Pacto resource --delivery planned for a service
// created from a golden path, before the published step: planned only when
// this run adds it, else unknown with the reason. A delivery file already on
// disk is kept, never written or checked, so it leaves the step unknown.
func (p *planner) deliveryStep() {
	if p.opts.Template == nil {
		return
	}
	var added, kept []string
	for _, f := range p.r.Files {
		switch {
		case !strings.HasPrefix(f.Path, "delivery/"):
			continue
		case f.Action == Keep:
			kept = append(kept, f.Path)
		default:
			added = append(added, f.Path)
		}
	}
	const stages = "; Pacto creates each environment's Stage once delivery is on"
	step := fleet.CreationStep{Step: fleet.StepDelivery, Status: fleet.StepStatusPlanned, Detail: "the Pacto resource: " + strings.Join(added, ", ") + stages}
	switch {
	case !p.deliveryPlanned:
		step.Status, step.Detail = fleet.StepStatusUnknown, "no Pacto resource: the golden path publishes no manifests (publish.deploy)"
	case len(kept) > 0:
		step.Status, step.Detail = fleet.StepStatusUnknown, "delivery files already exist and were kept; Pacto did not write or check them: "+strings.Join(kept, ", ")+stages
	}
	i := slices.IndexFunc(p.r.Steps, func(s fleet.CreationStep) bool { return s.Step == fleet.StepPublished })
	p.r.Steps = slices.Insert(p.r.Steps, i, step)
}

// validationStep is done only when every reference was checked.
func validationStep(stages []validation.Stage) fleet.CreationStep {
	var codes []string
	for _, st := range stages {
		for _, w := range st.Warnings {
			codes = append(codes, w.Code)
		}
		for _, e := range st.Errors {
			codes = append(codes, e.Code)
		}
	}
	codes = slices.DeleteFunc(codes, func(code string) bool {
		return !strings.HasSuffix(code, "_UNVERIFIED") && !strings.HasSuffix(code, "_NOT_ENFORCED")
	})
	if len(codes) == 0 {
		return fleet.CreationStep{Step: fleet.StepValidation, Status: fleet.StepStatusDone, Detail: "strict, references resolved"}
	}
	slices.Sort(codes)
	return fleet.CreationStep{Step: fleet.StepValidation, Status: fleet.StepStatusUnknown,
		Detail: "valid, with references left unchecked: " + strings.Join(slices.Compact(codes), ", ")}
}

// provisioningStep names what the service consumes, which nothing at
// creation reports as provisioned.
func provisioningStep(c *contract.Contract) fleet.CreationStep {
	var consumed []string
	for _, cfg := range c.Configurations {
		if cfg.Ref != "" {
			consumed = append(consumed, "configuration "+cfg.Name+" ("+cfg.Ref+")")
		}
	}
	for _, d := range c.Dependencies {
		consumed = append(consumed, "dependency "+d.Name)
	}
	if len(consumed) == 0 {
		return fleet.CreationStep{Step: fleet.StepProvisioning, Status: fleet.StepStatusNotApplicable, Detail: "the service consumes no configuration ref or dependency"}
	}
	return fleet.CreationStep{Step: fleet.StepProvisioning, Status: fleet.StepStatusUnknown,
		Detail: "no report says what the service consumes is provisioned: " + strings.Join(consumed, ", ")}
}

// rewritePublish gives the created service its own publish coordinates: its
// bundle and every artifact in the registry given, and its own signing key in
// place of the path's signer. It returns a line for each value it replaced.
// With describeOnly the publish section goes.
func rewritePublish(m map[string]any, oldName, newName, registry string, describeOnly bool) []string {
	pub, ok := m["publish"].(map[string]any)
	if !ok {
		return nil
	}
	if describeOnly {
		delete(m, "publish")
		return nil
	}
	if registry == "" {
		registry = "registry.example"
	}
	pub["bundle"] = "oci://" + registry + "/" + newName
	var found []string
	if sign, ok := pub["sign"].(map[string]any); ok && (len(sign) != 1 || sign["key"] != signKey) {
		pub["sign"] = map[string]any{"key": signKey}
		found = append(found, "publish.sign: the golden path's signer was not carried over; the service signs with its own key at "+signKey)
	}
	arts, _ := pub["artifacts"].([]any)
	for _, a := range arts {
		art, _ := a.(map[string]any)
		ref, _ := art["ref"].(string)
		i := strings.LastIndex(ref, "/")
		if i < 0 {
			continue
		}
		name := ref[i+1:]
		if name == oldName {
			name = newName
		}
		if next := "oci://" + registry + "/" + name; next != ref {
			art["ref"] = next
			found = append(found, fmt.Sprintf("publish.artifacts %v: %s becomes %s", art["name"], ref, next))
		}
	}
	return found
}

// pruneNulls removes every key whose value is null, at any depth: a null
// value removes a field.
func pruneNulls(v any) {
	switch v := v.(type) {
	case map[string]any:
		for k, x := range v {
			if x == nil {
				delete(v, k)
				continue
			}
			pruneNulls(x)
		}
	case []any:
		for _, x := range v {
			pruneNulls(x)
		}
	}
}

// pathOf is the value at a dot path of objects, nil when it is not there.
func pathOf(m map[string]any, dotted string) any {
	var v any = m
	for _, k := range strings.Split(dotted, ".") {
		obj, _ := v.(map[string]any)
		v = obj[k]
	}
	return v
}

// deletePath removes the value at a dot path of objects.
func deletePath(m map[string]any, dotted string) {
	parent, key := m, dotted
	if i := strings.LastIndex(dotted, "."); i >= 0 {
		parent, _ = pathOf(m, dotted[:i]).(map[string]any)
		key = dotted[i+1:]
	}
	delete(parent, key)
}

// MarshalContract renders m with pactoVersion and service first, and name,
// version and owner first in service, so the contract reads like one written
// by hand. Every other key follows in sorted order.
func MarshalContract(m map[string]any) string {
	var b strings.Builder
	e := yaml.NewEncoder(&b)
	e.SetIndent(2)
	_ = e.Encode(ordered(m, "pactoVersion", "service")) // ponytail: a node of encoded values always encodes
	_ = e.Close()
	return b.String()
}

// ordered is m as a YAML mapping with the keys in first leading.
func ordered(m map[string]any, first ...string) *yaml.Node {
	rank := func(k string) int {
		if i := slices.Index(first, k); i >= 0 {
			return i
		}
		return len(first)
	}
	keys := slices.Sorted(maps.Keys(m))
	slices.SortStableFunc(keys, func(a, b string) int { return rank(a) - rank(b) })
	n := &yaml.Node{Kind: yaml.MappingNode}
	for _, k := range keys {
		var key, val yaml.Node
		_ = key.Encode(k) // ponytail: strings and decoded YAML values always encode
		if svc, ok := m[k].(map[string]any); ok && k == "service" {
			val = *ordered(svc, "name", "version", "owner", "domain")
		} else {
			_ = val.Encode(m[k])
		}
		n.Content = append(n.Content, &key, &val)
	}
	return n
}

// readPath reads what the golden path path gives the created service: the
// skeleton picked, the ladder it assigns and the offerings it bundles. A
// contract that declares no service.template is no golden path.
func (p *planner) readPath(path *contract.Contract) error {
	t := p.opts.Template
	if path.Service.Template == nil {
		return fmt.Errorf("%s is not a golden path: its contract declares no service.template; to copy a service use pacto pull", t.Ref)
	}
	p.found("golden path %s %s from %s", path.Service.Name, path.Service.Version, t.Ref)
	p.r.Ladder, p.r.Bundles = path.Service.Template.Ladder, bundlesOf(path)
	return pickSkeleton(t, path.Service.Template.Skeletons)
}

// pickSkeleton picks the skeleton t.Skeleton names among offered and
// copies its files to the service root in t.FS, leaving every skeleton
// folder out. A path that offers none is copied as it is.
func pickSkeleton(t *Template, offered []contract.TemplateSkeleton) error {
	s, err := block.PickSkeleton(offered, t.Skeleton)
	if err != nil || s == nil {
		return err
	}
	files := map[string][]byte{}
	_ = fs.WalkDir(t.FS, ".", func(name string, d fs.DirEntry, err error) error {
		if err == nil && !d.IsDir() {
			files[name], _ = fs.ReadFile(t.FS, name) // ponytail: a golden path is read into memory whole
		}
		return nil
	})
	out, err := block.ApplySkeleton(files, s)
	if err != nil {
		return err
	}
	fsys := fstest.MapFS{}
	for name, data := range out {
		fsys[name] = &fstest.MapFile{Data: data}
	}
	t.FS, t.Skeleton = fsys, s.ID
	return nil
}

// bundlesOf is the offerings a golden path bundles: the name of each
// registry repository its configurations reference, sorted.
func bundlesOf(c *contract.Contract) []string {
	var out []string
	for _, cfg := range c.Configurations {
		if b := BundleOf(cfg.Ref); b != "" {
			out = append(out, b)
		}
	}
	slices.Sort(out)
	return slices.Compact(out)
}

// BundleOf is the offering an oci:// configuration ref bundles, named as
// its repository's last segment; "" for any other ref.
func BundleOf(ref string) string {
	if !strings.HasPrefix(ref, contract.OCIScheme) {
		return ""
	}
	return path.Base(contract.OCIRepository(ref))
}

// leaveOut removes from m each offering Template.Without names: the
// configurations and dependencies whose ref is its repository, and (in
// copyTemplate) their values in each environment file. An offering the path
// does not bundle is ArgumentInvalid at without, with the ones it does.
func (p *planner) leaveOut(m map[string]any) error {
	t := p.opts.Template
	for _, name := range t.Without {
		if !slices.Contains(p.r.Bundles, name) {
			return refusal.New(refusal.ArgumentInvalid, "without", fmt.Sprintf("the golden path %s does not request %s, so there is nothing to leave out", t.Ref, name)).
				WithClosest(strings.Join(p.r.Bundles, ", "))
		}
	}
	if len(t.Without) == 0 {
		return nil
	}
	out := func(x any) bool {
		e, _ := x.(map[string]any)
		ref, _ := e["ref"].(string)
		return slices.Contains(t.Without, BundleOf(ref))
	}
	for _, k := range []string{"configurations", "dependencies"} {
		list, _ := m[k].([]any)
		for _, x := range list {
			if name, _ := x.(map[string]any)["name"].(string); out(x) && k == "configurations" {
				p.leftOut = append(p.leftOut, name)
			}
		}
		if list = slices.DeleteFunc(list, out); len(list) == 0 {
			delete(m, k)
		} else {
			m[k] = list
		}
	}
	envs, _ := m["environments"].([]any)
	for _, e := range envs {
		if file, _ := e.(map[string]any)["file"].(string); file != "" {
			p.envFiles = append(p.envFiles, path.Clean(file))
		}
	}
	p.r.Bundles = slices.DeleteFunc(p.r.Bundles, func(b string) bool { return slices.Contains(t.Without, b) })
	p.found("left out %s, which the golden path requests", strings.Join(t.Without, ", "))
	return nil
}

// withoutLeftOut is an environment file's values with the left-out
// configurations' values dropped; a file that does not decode as a mapping
// is kept as it is, for validation to judge.
func (p *planner) withoutLeftOut(data []byte) []byte {
	var values map[string]any
	if contract.DecodeYAML(data, &values) != nil {
		return data
	}
	for _, name := range p.leftOut {
		delete(values, name)
	}
	out, _ := yaml.Marshal(values) // ponytail: decoded values always marshal
	return out
}
