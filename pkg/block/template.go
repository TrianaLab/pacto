package block

import (
	"bytes"
	"cmp"
	"context"
	"encoding/json"
	"fmt"
	"io/fs"
	"maps"
	"path"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"gopkg.in/yaml.v3"

	"github.com/trianalab/pacto/v5/pkg/contract"
	"github.com/trianalab/pacto/v5/pkg/refusal"
	"github.com/trianalab/pacto/v5/pkg/schemax"
	"github.com/trianalab/pacto/v5/pkg/validation"
)

// VariablesFile is where a golden path declares its template variables: a
// closed, tiered and bounded JSON Schema whose every variable names the
// fields it renders into (RendersKeyword).
const VariablesFile = "template/variables.schema.json"

// RendersKeyword binds a template variable to the fields it renders into,
// each <file>#<JSON pointer> of a YAML or JSON file of the golden path.
const RendersKeyword = "x-pacto-renders"

// ciFiles are the CI configurations a repository root holds, and the files
// a tool runs or fetches from on clone, open or commit (a dev container,
// pre-commit, submodule URLs, package registries), lower case.
var ciFiles = []string{".gitlab-ci.yml", ".gitlab-ci.yaml", "azure-pipelines.yml", "azure-pipelines.yaml", "bitbucket-pipelines.yml",
	".drone.yml", ".travis.yml", ".woodpecker.yml", "cloudbuild.yaml", "cloudbuild.yml", "buildspec.yml", "codefresh.yml",
	".devcontainer.json", ".pre-commit-config.yaml", ".gitmodules", ".npmrc", ".yarnrc", ".yarnrc.yml",
	"appveyor.yml", ".appveyor.yml", ".cirrus.yml", "bitrise.yml", ".bitrise.yml"}

// ciDirs are the folders whose files CI, a dev container (its commands get
// the repository's codespace secrets), the editor or git hooks run, lower
// case.
var ciDirs = []string{".github/workflows/", ".github/actions/", ".gitlab/", ".circleci/", ".buildkite/", ".woodpecker/", ".tekton/",
	".devcontainer/", ".vscode/", ".husky/", ".gitea/workflows/", ".gitea/actions/", ".forgejo/workflows/", ".forgejo/actions/", ".semaphore/"}

// secretReference matches a file that names a secret: a CI secret
// expression or a Kubernetes Secret reference.
var secretReference = regexp.MustCompile(`\$\{\{\s*secrets\.|secretKeyRef|secretRef:`)

// SensitiveTemplateFile reports whether a golden path's file at name, with
// data, is one only a person approves: a CI workflow or configuration, a
// file a tool runs on clone, open or commit, code owners, a Dockerfile, or a
// file that names a secret. A file under skeletons/<id>/ is judged at the
// path its skeleton copies it to, as a created service gets it.
func SensitiveTemplateFile(name string, data []byte) bool {
	lower := strings.ToLower(path.Clean(name))
	if rest, ok := strings.CutPrefix(lower, SkeletonsDir); ok {
		if _, file, ok := strings.Cut(rest, "/"); ok {
			lower = file
		}
	}
	base := path.Base(lower)
	switch {
	case slices.ContainsFunc(ciDirs, func(d string) bool { return strings.HasPrefix(lower, d) }),
		slices.Contains(ciFiles, lower), base == "jenkinsfile", base == "codeowners",
		base == "dockerfile", base == "containerfile", base == ".envrc", strings.HasPrefix(base, "dockerfile."), strings.HasSuffix(base, ".dockerfile"):
		return true
	}
	return secretReference.Match(data)
}

// CheckTemplatePath refuses a file name a golden path cannot write: one
// that is not relative, climbs out with .., names the root, uses a
// backslash or lies under a .git folder, since git runs the commands a
// .git folder names. Creation and upgrade-origin both route through it.
func CheckTemplatePath(name string) error {
	switch {
	case !fs.ValidPath(name) || name == "." || strings.Contains(name, `\`):
		return fmt.Errorf("%q is no path a golden path may write: a file is named relative to the service folder, with no .., no leading / and no backslash", name)
	case slices.ContainsFunc(strings.Split(name, "/"), func(c string) bool { return strings.EqualFold(c, ".git") }):
		return fmt.Errorf("%s is a file under .git: git runs the commands a .git folder names, so a golden path never writes one", name)
	}
	return nil
}

// templateVariables is a golden path's variables read from files, nil when
// it declares none. A file that is no JSON object reads as an empty space:
// open, never closed.
func templateVariables(files map[string][]byte) schemax.Doc {
	data, ok := files[VariablesFile]
	if !ok {
		return nil
	}
	doc := schemax.Doc{}
	_ = json.Unmarshal(data, &doc)
	return doc
}

// renders is the fields node renders into.
func renders(node map[string]any) []string {
	list, _ := node[RendersKeyword].([]any)
	var out []string
	for _, v := range list {
		if s, ok := v.(string); ok {
			out = append(out, s)
		}
	}
	return out
}

// templateBindings binds a golden path's variable to the first field it
// renders into.
func templateBindings(b Block, p string) (string, bool) {
	for _, q := range leafParams(b.Params) {
		if r := renders(q.node); q.path == p && len(r) > 0 {
			return r[0], true
		}
	}
	return "", false
}

// CheckVariables judges values against a golden path's variables doc, with
// the codes an offering's values get, each at variables.<name>, and the
// notes of the rules it could not judge: unknown, never a pass.
func CheckVariables(doc schemax.Doc, values map[string]any) ([]refusal.Refusal, []Note) {
	var out []refusal.Refusal
	var notes []Note
	for _, f := range validation.BlockFindings(doc, values, nil, nil, nil) {
		at := "variables" + strings.TrimPrefix(f.Field, "values")
		if c, _ := refusal.Parse(string(f.Code)); slices.Contains(refusal.CodesOf(refusal.FamilyInfo), c) {
			e, _ := refusal.Lookup(c)
			notes = append(notes, Note{Code: c, Path: at, Message: f.Message, Next: e.Next})
			continue
		}
		r := refusal.Recorded(string(f.Code), refusal.FamilyParameters, at, f.Message).WithClosest(closestOf(f))
		if r.Code == refusal.ParameterNotDeclared {
			names := variableNames(doc)
			r.WithMessage("The name " + strings.TrimPrefix(at, "variables.") + " is not a variable of this golden path: its variables are " + names)
			r = r.WithCLI("set only the golden path's variables, declares: " + names)
		}
		out = append(out, *r)
	}
	return out, notes
}

// variableNames lists the variables doc declares, by path, "none" when it
// declares none.
func variableNames(doc schemax.Doc) string {
	var names []string
	for _, p := range leafParams(doc) {
		names = append(names, p.path)
	}
	return cmp.Or(strings.Join(names, ", "), "none")
}

// RenderVariables is files with every variable of doc rendered into the
// fields it names: the value values gives, else its default; a variable
// with neither leaves its fields as the golden path wrote them. A field the
// golden path does not hold, in a file that is no YAML or JSON, is
// ParameterNotDeclared: the variable would change nothing.
func RenderVariables(files map[string][]byte, doc schemax.Doc, values map[string]any) (map[string][]byte, []refusal.Refusal) {
	out := make(map[string][]byte, len(files))
	for k, v := range files {
		out[k] = v
	}
	var refused []refusal.Refusal
	for _, p := range leafParams(doc) {
		v, ok := valueAt(map[string]any(values), strings.Split(p.path, "."))
		if !ok {
			v, ok = p.node["default"]
		}
		if !ok {
			continue
		}
		for _, target := range renders(p.node) {
			if err := renderInto(out, target, v); err != nil {
				refused = append(refused, *refusal.New(refusal.ParameterNotDeclared, "variables."+p.path, "variable "+p.path+" renders into "+target+": "+err.Error()))
			}
		}
	}
	return out, refused
}

// SetField sets the field target (<file>#<JSON pointer>) of the YAML or
// JSON file files holds to v, keeping the rest of a YAML file's layout and
// comments; the field must exist.
func SetField(files map[string][]byte, target string, v any) error {
	return renderInto(files, target, v)
}

// renderInto sets the field target (<file>#<pointer>) of files to v.
func renderInto(files map[string][]byte, target string, v any) error {
	name, pointer, _ := strings.Cut(target, "#")
	if err := CheckTemplatePath(name); err != nil {
		return err
	}
	data, ok := files[name]
	if !ok {
		return fmt.Errorf("the golden path holds no file %s", name)
	}
	segs, err := pointerSegments(pointer)
	if err != nil {
		return err
	}
	if strings.HasSuffix(name, ".json") {
		var doc any
		if err := json.Unmarshal(data, &doc); err != nil {
			return fmt.Errorf("%s is no JSON: %w", name, err)
		}
		doc, err := setJSON(doc, segs, v)
		if err != nil {
			return err
		}
		out, _ := json.MarshalIndent(doc, "", "  ") // a decoded JSON document always marshals
		files[name] = append(out, '\n')
		return nil
	}
	if !strings.HasSuffix(name, ".yaml") && !strings.HasSuffix(name, ".yml") {
		return fmt.Errorf("%s is no YAML or JSON file, so no field of it can be set", name)
	}
	var doc yaml.Node
	if err := yaml.Unmarshal(data, &doc); err != nil || len(doc.Content) == 0 {
		return fmt.Errorf("%s is no YAML document", name)
	}
	if err := setYAML(doc.Content[0], segs, v); err != nil {
		return err
	}
	var b bytes.Buffer
	e := yaml.NewEncoder(&b)
	e.SetIndent(2)
	_ = e.Encode(&doc) // a decoded node always encodes
	files[name] = b.Bytes()
	return nil
}

// pointerSegments splits a JSON pointer (RFC 6901) into its segments.
func pointerSegments(p string) ([]string, error) {
	if !strings.HasPrefix(p, "/") {
		return nil, fmt.Errorf("%q is no JSON pointer: it starts with /", p)
	}
	segs := strings.Split(p[1:], "/")
	for i, s := range segs {
		segs[i] = strings.ReplaceAll(strings.ReplaceAll(s, "~1", "/"), "~0", "~")
	}
	return segs, nil
}

// setJSON is doc with the field at segs set to v; the field must exist.
func setJSON(doc any, segs []string, v any) (any, error) {
	if len(segs) == 0 {
		return v, nil
	}
	var err error
	switch x := doc.(type) {
	case map[string]any:
		if child, ok := x[segs[0]]; ok {
			x[segs[0]], err = setJSON(child, segs[1:], v)
			return x, err
		}
	case []any:
		if i, aerr := strconv.Atoi(segs[0]); aerr == nil && i >= 0 && i < len(x) {
			x[i], err = setJSON(x[i], segs[1:], v)
			return x, err
		}
	}
	return doc, fmt.Errorf("no field %s", segs[0])
}

// setYAML sets the field at segs of the YAML node n to v, keeping the rest
// of the document; the field must exist.
func setYAML(n *yaml.Node, segs []string, v any) error {
	for i, s := range segs {
		var next *yaml.Node
		switch n.Kind {
		case yaml.MappingNode:
			for j := 0; j+1 < len(n.Content); j += 2 {
				if n.Content[j].Value == s {
					next = n.Content[j+1]
				}
			}
		case yaml.SequenceNode:
			if k, err := strconv.Atoi(s); err == nil && k >= 0 && k < len(n.Content) {
				next = n.Content[k]
			}
		}
		if next == nil {
			return fmt.Errorf("no field %s", strings.Join(segs[:i+1], "/"))
		}
		n = next
	}
	var val yaml.Node
	_ = val.Encode(v) // values decoded from YAML or JSON always encode
	val.HeadComment, val.LineComment, val.FootComment = n.HeadComment, n.LineComment, n.FootComment
	*n = val
	return nil
}

// variablesCheck renders every variable of a golden path at its minimum,
// default and maximum (an enum's first and last value) and refuses one
// whose values all render the same files: it changes nothing. A variable
// with fewer than two values to try is not judged, and a block with no
// variables passes. A variable that chooses a language or an offering is
// refused too (DM-10): those are the path's skeletons and bundles.
func variablesCheck(_ context.Context, _ *Kernel, b Block) []refusal.Refusal {
	out := relationVariables(b)
	for _, p := range leafParams(b.Params) {
		var seen []string
		values := probes(p.node)
		for _, v := range values {
			files, refused := RenderVariables(b.Files, schemax.Doc{"type": "object", "properties": map[string]any{"v": p.node}}, map[string]any{"v": v})
			if len(refused) > 0 {
				out = append(out, *refusal.New(refusal.ParameterNotDeclared, "variables."+p.path, strings.Replace(refused[0].Message, "Variable v ", "Variable "+p.path+" ", 1)))
				break
			}
			if key := filesKey(files); !slices.Contains(seen, key) {
				seen = append(seen, key)
			}
		}
		if len(seen) == 1 && distinct(values) > 1 {
			out = append(out, *refusal.New(refusal.ParameterNotDeclared, "variables."+p.path, "variable "+p.path+" renders the same files at every value tried: it changes nothing"))
		}
	}
	return out
}

// probes are the values a variable is rendered at: its minimum, default
// and maximum, or its enum's first and last value.
func probes(node map[string]any) []any {
	var out []any
	if e, ok := node["enum"].([]any); ok && len(e) > 0 {
		out = append(out, e[0], e[len(e)-1])
	}
	for _, k := range []string{"minimum", "default", "maximum"} {
		if v, ok := node[k]; ok {
			out = append(out, v)
		}
	}
	return out
}

// filesKey is files as one comparable string.
func filesKey(files map[string][]byte) string {
	var b strings.Builder
	for _, name := range slices.Sorted(maps.Keys(files)) {
		b.WriteString(name + "\x00" + string(files[name]) + "\x00")
	}
	return b.String()
}

// distinct is how many different values values holds.
func distinct(values []any) int {
	var seen []string
	for _, v := range values {
		if k := fmt.Sprintf("%T:%v", v, v); !slices.Contains(seen, k) {
			seen = append(seen, k)
		}
	}
	return len(seen)
}

// relationNames are the variable names that choose a relation a golden
// path stores elsewhere: its skeletons and its bundled offerings.
var relationNames = []string{"language", "languages", "skeleton", "skeletons", "offering", "offerings"}

// relationVariables refuses each variable of b that chooses what a golden
// path stores as a relation (DM-10): one named for a language, a skeleton
// or an offering, or for a configuration the path bundles, and one whose
// values name a skeleton or a bundled offering. The language is
// service.template.skeletons and the offerings the configurations it
// references, never a template variable.
func relationVariables(b Block) []refusal.Refusal {
	c, err := contract.Parse(bytes.NewReader(b.Files["pacto.yaml"]))
	if err != nil {
		return nil
	}
	names := slices.Clone(relationNames)
	var values []string
	if c.Service.Template != nil {
		for _, s := range c.Service.Template.Skeletons {
			values = append(values, s.ID)
		}
	}
	for _, cfg := range c.Configurations {
		if strings.HasPrefix(cfg.Ref, contract.OCIScheme) {
			repo := contract.OCIRepository(cfg.Ref)
			names, values = append(names, strings.ToLower(cfg.Name)), append(values, path.Base(repo))
		}
	}
	var out []refusal.Refusal
	for _, p := range leafParams(b.Params) {
		key := strings.ToLower(p.path[strings.LastIndex(p.path, ".")+1:])
		enum, _ := p.node["enum"].([]any)
		named := slices.ContainsFunc(enum, func(v any) bool { s, ok := v.(string); return ok && slices.Contains(values, s) })
		if slices.Contains(names, key) || named {
			out = append(out, *refusal.New(refusal.ContractInvalid, "variables."+p.path, "variable "+p.path+" chooses a language or an offering: "+
				"a golden path offers languages in service.template.skeletons and bundles offerings as configurations, never as a template variable"))
		}
	}
	return out
}
