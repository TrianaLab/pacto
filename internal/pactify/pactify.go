// Package pactify is what `pacto init` and the pacto_block_plan scratch start do to a
// folder. An empty folder gets a blank contract with the owner, domain and
// registry the caller gave. A folder that already
// holds a service gets a contract read from its Dockerfile and Kubernetes
// manifests: its environment as a configuration schema, the services its
// environment points at as dependencies and its probe as a health check; no
// publish section and no service.version, which pacto ci --publish derives.
// With Delivery it also gets the cluster pieces that ship it. Planning changes nothing. Applying only adds files and lines:
// a file that is already there is the user's and is never rewritten, so
// running it twice is safe. With Template the folder gets a contract created
// from a golden path: its identity reset, the caller's values applied, its
// origin recorded and the result validated strictly before anything is
// planned.
package pactify

import (
	"context"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/trianalab/pacto/v5/internal/discover"
	"github.com/trianalab/pacto/v5/pkg/contract"
	"github.com/trianalab/pacto/v5/pkg/externalcatalog"
	"github.com/trianalab/pacto/v5/pkg/fleet"
	"github.com/trianalab/pacto/v5/pkg/k8sname"
	"github.com/trianalab/pacto/v5/pkg/override"
	"github.com/trianalab/pacto/v5/pkg/plugin"
	"github.com/trianalab/pacto/v5/pkg/refusal"
	"github.com/trianalab/pacto/v5/pkg/validation"
)

// Options says which folder to pactify and what the caller already knows.
type Options struct {
	// Dir is the folder. Empty means Name, and "." when Name is empty too.
	Dir string
	// Name is service.name. Empty means the workload's name, then the folder's.
	Name  string
	Owner string
	// Domain is service.domain, such as payments; it raises pactoVersion to 2.4.
	Domain   string
	Registry string
	// Delivery also plans the Pacto resource that ships inside every version;
	// the promoter creates each environment's Stage from the installation
	// ladder.
	Delivery bool
	// FleetRoots are folders of other services' contracts, searched for the
	// services that declare this one as a dependency.
	FleetRoots []string
	// Plan only plans: nothing is written.
	Plan bool
	// DescribeOnly writes a contract that only describes the service: its
	// Next lines say how to validate it, never how to publish it.
	DescribeOnly bool
	// NoTransparencyLog writes transparencyLog: false under the golden path's
	// publish.sign, with Template only, for a key whose signatures do not
	// belong in the public transparency log (a throwaway key, or offline
	// signing).
	NoTransparencyLog bool
	// InsecureRegistry says the registry speaks plain HTTP: Delivery's next
	// steps say how the Pacto resource reads its contract from it, for a
	// local registry only.
	InsecureRegistry bool
	// RegistrySecret names the docker-registry Secret, in the namespace of
	// delivery/pacto.yaml, that Delivery's Pacto resource logs in to a
	// private registry with.
	RegistrySecret string
	// Inferred are dependencies seen at runtime (pacto init --cluster). Every
	// one is written with compatibility unknown; one with Versions gets a
	// proposed range from the lowest, in a comment.
	Inferred []Inferred
	// Cluster are the facts the cluster read shows about the workload this
	// draft is read from: with them, the draft (or a kept pactoVersion 2.5
	// pacto.yaml) is completed from the folder and the cluster, and the
	// record is planned as pacto.inferred.yaml. Set only by Cluster; CI
	// completion never sets it. Template refuses it.
	Cluster *discover.ClusterFacts
	// Template creates the contract from a golden path. It needs Owner and
	// refuses Delivery, FleetRoots and Inferred.
	Template *Template
	// Catalog classifies the externals the folder names. Nil is the embedded
	// default catalog.
	Catalog *externalcatalog.Catalog
	// CatalogUnavailable says why the organization catalog the person running
	// Pacto named could not classify, so only the default did: an Unknown line.
	CatalogUnavailable string
	// Commit and PactoVersion are the inputs an inferred record names: the
	// folder's commit and the Pacto completing it. Empty is omitted.
	Commit, PactoVersion string
}

// Template is the golden path a service is created from, already read and,
// when it came from a registry, checked by the caller.
type Template struct {
	// FS holds the path's files: its pacto.yaml and everything it copies.
	FS fs.FS
	// Ref and Digest are recorded as service.origin.
	Ref, Digest string
	// Signature is the signature step the caller established.
	Signature fleet.CreationStep
	// Overrides are the caller's values, applied before the path's template
	// marker is removed.
	Overrides override.Overrides
	// Validate validates the created contract over the files the folder will
	// hold. Nil validates locally, with no resolver.
	Validate func(ctx context.Context, c *contract.Contract, raw []byte, fsys fs.FS) []validation.Stage
	// RunPlugins are the plugins the path names that the caller asked to run.
	RunPlugins []string
	// TrustConfigured says a template key was configured, so a plugin runs
	// only when that key verified the path's signature.
	TrustConfigured bool
	// Run runs a plugin. Nil refuses every run.
	Run func(ctx context.Context, name string, req plugin.GenerateRequest) (*plugin.GenerateResponse, error)
	// Find resolves a plugin name to the binary Run executes. Nil is
	// plugin.Find.
	Find func(name string) (string, error)
	// Now dates the readiness the created service starts with. Zero is the
	// time of the run.
	Now time.Time
	// ConfirmSensitive asks a person to confirm the sensitive files the
	// creation writes (CI, code owners, a Dockerfile or a secret reference)
	// before they are written. Nil, or false, writes nothing:
	// TemplateFileSensitive, a code only a person clears.
	ConfirmSensitive func(files []string) bool
	// Skeleton is the skeleton id (--language) the caller picked among the
	// path's skeletons, set to the one picked.
	Skeleton string
	// Without are the offerings the path requests that the created service
	// leaves out (--without), each named as the path bundles it.
	Without []string
}

// Inferred is a service this one was seen calling at runtime.
type Inferred struct {
	Name string `json:"name"`
	Ref  string `json:"ref,omitempty"`
	// Versions are the contract versions the reconciled Pactos describing the
	// provider's Service report, strict semver, distinct and ascending; empty
	// when no Pacto describes it.
	Versions []string `json:"versions,omitempty"`
	Where    string   `json:"where"`
	// Unknown is what kept a range from being proposed, one sentence each.
	Unknown []string `json:"unknown,omitempty"`

	// services are the Services, as ns/name, the calls were seen to.
	services []string
	// refs are the contract refs the Pactos describing them name, sorted;
	// withRef are the Services whose Pactos name one, and described the
	// Services whose Pactos report a version.
	refs, withRef, described []string
	// conflict says the Pactos describing those Services name different
	// contracts, so no versions are kept.
	conflict bool
}

// File actions.
const (
	Add    = "add"    // the file is not there; it is written with Content
	Append = "append" // the file is there; Content is added at its end
	Keep   = "keep"   // the file is there and is left as it is
)

// File is one file the plan touches, relative to Result.Dir.
type File struct {
	Path    string `json:"path"`
	Action  string `json:"action"`
	Content string `json:"content,omitempty"`
}

// Finding is a service found to depend on, or use, this one.
type Finding = discover.Finding

// Result is the plan and, once applied, what was done.
type Result struct {
	Dir     string `json:"dir"`
	Path    string `json:"path"`
	Service string `json:"service"`
	// Mode is "template" for a contract created from a golden path,
	// "complete" for a folder whose pactoVersion 2.5 pacto.yaml was completed,
	// "blank" for a folder with no service in it, else "pactify".
	Mode    string `json:"mode"`
	Applied bool   `json:"applied"`
	// Found is what was read from the folder, one line each.
	Found        []string  `json:"found"`
	Dependencies []Finding `json:"dependencies"`
	Consumers    []Finding `json:"consumers"`
	// Externals are the systems outside the cluster the folder names, each
	// with where it was read and the host and port at most.
	Externals []External `json:"externals"`
	// Catalog is every catalog Externals were classified with, as
	// "<origin> <digest>" joined with ", ", default first, with " (embedded)"
	// for the copy compiled into this binary.
	Catalog string `json:"catalog,omitempty"`
	// ExternalSummary is the plan line for the external dependencies the
	// inferred record holds, then one line per dependency: see
	// [ExternalSummary].
	ExternalSummary []string `json:"externalSummary,omitempty"`
	// Unknown is what Pacto could not establish. It is never guessed.
	Unknown []string `json:"unknown"`
	// Next is what a person still has to do.
	Next  []string `json:"next"`
	Files []File   `json:"files"`
	// Steps say how far creating from a golden path got, and what Pacto
	// cannot tell yet.
	Steps []fleet.CreationStep `json:"steps,omitempty"`
	// Sensitive are the files a golden path or a plugin writes that only a
	// person approves (block.SensitiveTemplateFile), listed apart.
	Sensitive []string `json:"sensitive,omitempty"`
	// pluginSensitive are the sensitive files a plugin writes: a person
	// confirms them even when a trusted key signed the golden path.
	pluginSensitive []string
	// Ladder is the ladder the golden path assigns, and Bundles the
	// offerings it bundles, by name.
	Ladder  string   `json:"ladder,omitempty"`
	Bundles []string `json:"bundles,omitempty"`
	// Inferred is what the folder shows beyond pacto.yaml: in complete mode
	// beyond the one it holds, for a new contract beyond the one init plans
	// to write. pacto pack and pacto publish put it in the bundle as
	// pacto.inferred.yaml when pacto.yaml declares pactoVersion 2.5 (an older
	// one says so in Next). The folder never gets the file.
	Inferred *contract.InferredRecord `json:"inferred,omitempty"`
}

const (
	modeBlank    = "blank"
	modeComplete = "complete"
	modePactify  = "pactify"
	modeTemplate = "template"
)

// Init plans the folder and, unless opts.Plan, applies the plan with
// writeFile.
func Init(ctx context.Context, opts Options, writeFile func(string, []byte, os.FileMode) error) (*Result, error) {
	r, err := plan(ctx, opts)
	if err != nil || opts.Plan {
		return r, err
	}
	if err := confirmSensitive(r, opts.Template); err != nil {
		return r, err
	}
	if err := apply(r, writeFile); err != nil {
		return r, err
	}
	for i := range r.Steps {
		switch s := &r.Steps[i]; {
		case s.Step == fleet.StepContract:
			s.Status, s.Detail = fleet.StepStatusDone, "written to "+r.Path
		case s.Step == fleet.StepDelivery && s.Status == fleet.StepStatusPlanned:
			s.Status = fleet.StepStatusDone
		}
	}
	return r, nil
}

func plan(ctx context.Context, opts Options) (*Result, error) {
	dir := opts.Dir
	if dir == "" {
		dir = opts.Name
	}
	if dir == "" {
		dir = "."
	}
	if err := TemplateOptions(opts); err != nil {
		return nil, err
	}
	sc, err := scanFolder(dir)
	if err != nil {
		return nil, err
	}
	name, err := serviceName(opts.Name, sc, dir)
	if err != nil {
		return nil, err
	}
	if err := checkDeliveryOptions(opts); err != nil {
		return nil, err
	}
	r := &Result{Dir: dir, Path: filepath.Join(dir, "pacto.yaml"), Service: name, Mode: modeBlank,
		Found: []string{}, Dependencies: []Finding{}, Consumers: []Finding{}, Externals: []External{}, Unknown: []string{}, Next: []string{}, Files: []File{}}
	switch {
	case opts.Template != nil:
		r.Mode = modeTemplate
	case sc.Dockerfile != "" || len(sc.Manifests) > 0 || slices.Contains(sc.Charts, "."):
		// A folder that is a Helm chart holds a service even with no
		// Dockerfile: it is read, never given the blank template's stubs.
		r.Mode = modePactify
	}
	p := &planner{r: r, sc: sc, opts: opts}
	if err := p.readFleet(ctx); err != nil {
		return nil, err
	}
	if err := p.contract(ctx); err != nil {
		return nil, err
	}
	if err := p.finish(ctx); err != nil {
		return nil, err
	}
	return r, nil
}

// scanFolder scans the folder dir, refusing a file and a library chart.
func scanFolder(dir string) (*discover.Scan, error) {
	if info, err := os.Stat(dir); err == nil && !info.IsDir() {
		return nil, fmt.Errorf("%s is a file, not a folder", dir)
	}
	sc, err := discover.Dir(dir)
	if err == nil && sc.Library {
		return nil, fmt.Errorf("%s is a library chart (Chart.yaml type: library), which deploys nothing, so it gets no service contract", dir)
	}
	return sc, err
}

// finish plans what follows the contract, then refuses a plan whose files
// cannot all be written and validates a contract created from a golden path
// over everything planned.
func (p *planner) finish(ctx context.Context) error {
	p.several()
	p.nameTaken()
	p.consumers()
	if p.opts.Delivery {
		p.delivery()
		p.deliveryStep()
	}
	p.ignore()
	p.agents()
	if err := p.conflicts(); err != nil || p.r.Mode != modeTemplate {
		return err
	}
	return p.validateTemplate(ctx)
}

// several names in Found the test, fixture and example folders left out,
// and in Next the folders to pactify one by one when the folder
// looks like several services: its Dockerfiles and charts sit in several
// subfolders and none at its root, or its read stopped at the file bound
// with them below its root.
func (p *planner) several() {
	if len(p.sc.Skipped) > 0 {
		p.found("not read as the service: %s (test, fixture and example folders)", strings.Join(p.sc.Skipped, ", "))
	}
	c := p.sc.Candidates()
	truncated := p.r.Inferred != nil && slices.ContainsFunc(p.r.Inferred.Findings, func(f contract.InferredFinding) bool { return f.Code == discover.CodeTruncated })
	if len(c) == 0 || c[0] == "." || len(c) == 1 && !truncated {
		return
	}
	for i := range c {
		c[i] = filepath.Join(p.r.Dir, c[i])
	}
	p.next("looks like several services: pacto init %s", strings.Join(c, " "))
}

// checkDeliveryOptions refuses delivery options that do not go together.
func checkDeliveryOptions(opts Options) error {
	if opts.DescribeOnly && opts.Delivery {
		return fmt.Errorf("describe-only writes no Pacto resource: drop one of the two")
	}
	if opts.NoTransparencyLog && (opts.DescribeOnly || opts.Template == nil) {
		return fmt.Errorf("transparencyLog goes under a golden path's publish.sign: drop it, or create the service from one; to keep a key's signatures out of the log, pass --sign-key and --no-transparency-log to pacto publish")
	}
	if opts.InsecureRegistry && !opts.Delivery {
		return fmt.Errorf("an insecure registry matters only to the Pacto resource that delivery writes, so it needs delivery")
	}
	if opts.RegistrySecret != "" && !opts.Delivery {
		return fmt.Errorf("a registry Secret is named only in the Pacto resource that delivery writes, so it needs delivery")
	}
	if opts.RegistrySecret != "" && !k8sname.Label(opts.RegistrySecret) {
		return fmt.Errorf("registry Secret %q is not a valid Secret name (lowercase letters, digits and hyphens)", opts.RegistrySecret)
	}
	return nil
}

// serviceName is the caller's name, else the workload's, else the folder's
// made DNS-safe.
func serviceName(name string, sc *discover.Scan, dir string) (string, error) {
	if name == "" && sc.Workload != nil {
		name = sc.Workload.Name
	}
	if name == "" {
		abs, _ := filepath.Abs(dir) // ponytail: Abs fails only without a working directory
		name = contract.SanitizeName(filepath.Base(abs))
	}
	if !k8sname.Label(name) {
		return "", fmt.Errorf("%q is not a valid service name (lowercase letters, digits and hyphens); pass one with --name", name)
	}
	return name, nil
}

// planner fills one Result.
type planner struct {
	r    *Result
	sc   *discover.Scan
	opts Options
	// pub is the publish section the contract declares, or the one pacto ci
	// --publish derives (pubDerived); the cluster pieces read it.
	pub             *contract.Publish
	snap            *fleet.FleetSnapshot // the contracts in FleetRoots, nil when none were given
	schema          string               // the configuration schema written, "" when none
	openapi         string               // the OpenAPI file discovery found, "" when none
	ports           []int                // the container ports discovery found, in order
	stages          []validation.Stage   // what validating a contract created from a golden path found
	pubDerived      bool
	deliveryPlanned bool
	// leftOut are the configurations Template.Without removed, and
	// envFiles the environment files their values are dropped from.
	leftOut, envFiles []string
}

// file plans path: Add when it is not there, else Keep. A path already
// planned keeps its first plan, so a later file never replaces it. Paths are
// compared ignoring case, since on a case-insensitive filesystem Pacto.yaml
// written after pacto.yaml would replace it.
func (p *planner) file(path, content string) string {
	if slices.ContainsFunc(p.r.Files, func(f File) bool { return strings.EqualFold(f.Path, path) }) {
		return Keep
	}
	action := Add
	if _, err := os.Stat(filepath.Join(p.r.Dir, path)); err == nil {
		action, content = Keep, ""
	}
	p.r.Files = append(p.r.Files, File{Path: path, Action: action, Content: content})
	return action
}

// conflicts refuses a plan whose files cannot all be written, before anything
// is: a file planned where another is planned as its folder, or a file under
// a name the folder already holds as a file. Apply would stop half way.
func (p *planner) conflicts() error {
	for _, f := range p.r.Files {
		prefix := strings.ToLower(f.Path) + "/"
		for _, g := range p.r.Files {
			if strings.HasPrefix(strings.ToLower(g.Path), prefix) {
				return fmt.Errorf("%s is planned both as a file and as the folder of %s", f.Path, g.Path)
			}
		}
		if f.Action != Add {
			continue
		}
		for d := filepath.Dir(f.Path); d != "."; d = filepath.Dir(d) {
			if info, err := os.Stat(filepath.Join(p.r.Dir, d)); err == nil && !info.IsDir() {
				return fmt.Errorf("%s cannot be written: %s is a file in %s", f.Path, d, p.r.Dir)
			}
		}
	}
	return nil
}

// Written is what f holds once the plan is applied: an Add's content, an
// Append's file with its content added, nil for a Keep, which is never
// written. apply and every surface that carries the plan's files (a
// scratch:<dir> block start) read it, so they hold the same bytes.
func (r *Result) Written(f File) ([]byte, error) {
	switch f.Action {
	case Keep:
		return nil, nil
	case Append:
		old, err := os.ReadFile(filepath.Join(r.Dir, f.Path))
		if err != nil {
			return nil, err
		}
		if len(old) > 0 && old[len(old)-1] != '\n' {
			old = append(old, '\n')
		}
		return append(old, f.Content...), nil
	}
	return []byte(f.Content), nil
}

// apply writes every Add and Append. It never touches a Keep.
func apply(r *Result, writeFile func(string, []byte, os.FileMode) error) error {
	// ponytail: the plan was made a moment ago in this same call; a file created
	// in between is overwritten. Re-stat here if plan and apply ever split.
	for _, f := range r.Files {
		if f.Action == Keep {
			continue
		}
		path := filepath.Join(r.Dir, f.Path)
		data, err := r.Written(f)
		if err != nil {
			return err
		}
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			return fmt.Errorf("failed to create directory %s: %w", filepath.Dir(path), err)
		}
		if err := writeFile(path, data, 0o644); err != nil {
			return fmt.Errorf("failed to write %s: %w", path, err)
		}
	}
	r.Applied = true
	return nil
}

// confirmSensitive refuses writing the sensitive files a golden path gives
// unless a person confirms them. A golden path whose signature a template
// key of the trust config verified was reviewed by its trusted publisher,
// so only the sensitive files a plugin writes still need a person.
func confirmSensitive(r *Result, t *Template) error {
	files := r.Sensitive
	if len(files) > 0 && t.Signature.Status == fleet.StepStatusDone {
		files = r.pluginSensitive
	}
	if len(files) == 0 || t.ConfirmSensitive != nil && t.ConfirmSensitive(files) {
		return nil
	}
	return refusal.New(refusal.TemplateFileSensitive, strings.Join(files, ", "),
		"the golden path writes files only a person approves (CI, code owners, a Dockerfile or a secret reference): "+strings.Join(files, ", ")+"; nothing was written")
}
