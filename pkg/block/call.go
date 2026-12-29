package block

import (
	"encoding/json"
	"maps"
	"slices"
	"strconv"
	"strings"

	"github.com/trianalab/pacto/v5/pkg/refusal"
)

// Call is one change as the two surfaces that plan it type it: the pacto
// block plan command and the pacto_block_plan call. It is the one record a
// refusal's next step is built from (unified audit RC18): the caller's own
// arguments with the field the refusal names set, so the next step on the
// CLI and over MCP is the same call, corrected.
type Call struct {
	CLI string `json:"cli"`
	MCP string `json:"mcp"`
}

// ValuePlaceholder is what a corrected call puts where the caller must
// still choose a value.
const ValuePlaceholder = "<value>"

// CallOf is c as the CLI command and the MCP call that plan it, with every
// path of set (a dotted path, as a refusal names it) set to its value.
func CallOf(c Change, set map[string]any) Call {
	c = withSet(c, set)
	// the caller's own arguments, echoed: never a credential (unified audit RC61)
	return Call{CLI: refusal.Redact(cliOf(c)), MCP: refusal.Redact(mcpOf(c))}
}

// withSet is c with every path of set applied where the caller gave that
// part of the change: values.<field> into the values, environments.<env>.
// <field> into that environment's, any other path into the edit's set.
func withSet(c Change, set map[string]any) Change {
	c, set = withChangeFields(c, set)
	if len(set) == 0 {
		return c
	}
	e := Edit{}
	if c.Edit != nil {
		e = *c.Edit
	}
	e.Set, e.Values = maps.Clone(e.Set), maps.Clone(e.Values)
	e.Environments = maps.Clone(e.Environments)
	for _, path := range slices.Sorted(maps.Keys(set)) {
		e.setPath(path, set[path])
	}
	c.Edit = &e
	return c
}

// withChangeFields is c with the owner, version and registry paths of set
// applied, and set without them.
func withChangeFields(c Change, set map[string]any) (Change, map[string]any) {
	for path, v := range set {
		s, _ := v.(string)
		switch strings.TrimPrefix(path, "--") {
		case "owner":
			c.Owner = s
		case "version":
			c.Version = s
		case "registry":
			c.Registry = s
		default:
			continue
		}
		set = maps.Clone(set)
		delete(set, path)
	}
	return c, set
}

// setPath applies one path of a corrected call to e, whose maps are
// already its own copies.
func (e *Edit) setPath(path string, v any) {
	if field, ok := strings.CutPrefix(path, "values."); ok {
		switch {
		case e.Values == nil && e.Set != nil:
			// a kind whose values are its document, edited by path: inside
			// the set key that holds it, never a second dotted key beside it
			// (unified audit R12-34)
			if !setInside(e.Set, field, v) {
				e.Set[field] = v
			}
			if v == (removeField{}) {
				delete(e.Set, field)
			}
		default:
			if e.Values == nil {
				e.Values = map[string]any{}
			}
			setDotted(e.Values, field, v)
		}
		return
	}
	if rest, ok := strings.CutPrefix(path, "environments."); ok && e.Environments != nil {
		env, field, _ := strings.Cut(rest, ".")
		if _, has := e.Environments[env]; has && field != "" {
			vals := maps.Clone(e.Environments[env])
			setDotted(vals, field, v)
			e.Environments[env] = vals
			return
		}
	}
	if e.Set == nil {
		e.Set = map[string]any{}
	}
	if !setInside(e.Set, path, v) {
		e.Set[path] = v
		if v == (removeField{}) {
			delete(e.Set, path)
		}
	}
}

// setInside sets path inside the value of the edit key that holds it, so a
// corrected call fixes the caller's own value rather than adding a second
// path beside it: adapterValues.securityGroups.0 inside
// adapterValues.securityGroups, and a service edit's environments[0].x
// inside add_environments[0]. False when no key of set holds path.
func setInside(set map[string]any, path string, v any) bool {
	steps := pathSteps(path)
	if held, ok := setInConfigurationRef(set, steps, v); held {
		return ok
	}
	if len(steps) > 0 && steps[0] == "environments" && set["add_environments"] != nil {
		steps[0] = "add_environments"
	}
	for n := len(steps) - 1; n > 0; n-- {
		key := strings.Join(steps[:n], ".")
		if steps[0] == "add_environments" && n == 1 {
			key = "add_environments"
		}
		held, ok := set[key]
		if !ok {
			continue
		}
		cp := deepCopy(held)
		if !setAt(&cp, steps[n:], v) {
			return false
		}
		set[key] = cp
		return true
	}
	return false
}

// setInConfigurationRef sets configurations[<name>].x inside the
// add_configuration_refs entry of that name, never a top-level key (unified
// audit R4-37). A check that names the entry by its index in the whole
// document (configurations[0]) means the one added entry that holds the
// rest of the path (unified audit R11-32). held is false when no entry of
// set is meant.
func setInConfigurationRef(set map[string]any, steps []string, v any) (held, ok bool) {
	if len(steps) <= 2 || steps[0] != "configurations" || set["add_configuration_refs"] == nil {
		return false, false
	}
	refs, _ := deepCopy(set["add_configuration_refs"]).([]any)
	at := slices.IndexFunc(refs, func(ref any) bool { m, _ := ref.(map[string]any); return m != nil && m["name"] == steps[1] })
	if _, err := strconv.Atoi(steps[1]); err == nil && at < 0 {
		// ponytail: two added entries holding the path stay unmatched
		for i := range refs {
			if hasPath(refs[i], steps[2:]) {
				if at >= 0 {
					return false, false
				}
				at = i
			}
		}
	}
	if at < 0 {
		return false, false
	}
	if !setAt(&refs[at], steps[2:], v) {
		return true, false
	}
	set["add_configuration_refs"] = refs
	return true, true
}

// hasPath reports whether v holds a value at steps.
func hasPath(v any, steps []string) bool {
	for _, st := range steps {
		m, ok := v.(map[string]any)
		if !ok {
			return false
		}
		if v, ok = m[st]; !ok {
			return false
		}
	}
	return true
}

// pathSteps is path split at dots and list indices: a[0].b is a, 0, b.
func pathSteps(path string) []string {
	return strings.FieldsFunc(strings.NewReplacer("[", ".", "]", "").Replace(path), func(r rune) bool { return r == '.' })
}

// setAt sets the steps below *at to v, making objects on the way; false
// when a step indexes a list it does not hold.
func setAt(at *any, steps []string, v any) bool {
	if len(steps) == 0 {
		*at = v
		return true
	}
	if m, ok := (*at).(map[string]any); ok && len(steps) == 1 && v == (removeField{}) {
		delete(m, steps[0])
		return true
	}
	switch node := (*at).(type) {
	case []any:
		i, err := strconv.Atoi(steps[0])
		if err != nil || i < 0 || i >= len(node) {
			return false
		}
		return setAt(&node[i], steps[1:], v)
	case map[string]any:
		next := node[steps[0]]
		if !setAt(&next, steps[1:], v) {
			return false
		}
		node[steps[0]] = next
		return true
	case nil:
		var next any
		setAt(&next, steps[1:], v) // a nil node takes any steps: each one is a new object
		*at = map[string]any{steps[0]: next}
		return true
	}
	return false
}

// deepCopy is v, a decoded JSON value, copied so a corrected call never
// changes the caller's own change.
func deepCopy(v any) any {
	switch t := v.(type) {
	case map[string]any:
		out := make(map[string]any, len(t))
		for k, x := range t {
			out[k] = deepCopy(x)
		}
		return out
	case []any:
		out := make([]any, len(t))
		for i, x := range t {
			out[i] = deepCopy(x)
		}
		return out
	}
	return v
}

// setDotted sets the dotted path in m, making the objects on the way.
func setDotted(m map[string]any, path string, v any) {
	head, rest, nested := strings.Cut(path, ".")
	if !nested {
		if v == (removeField{}) {
			delete(m, head)
		} else {
			m[head] = v
		}
		return
	}
	// an index into the caller's own array stays an array (R10-30: days.1
	// never turns days into {"1": ...})
	if arr, ok := m[head].([]any); ok {
		m[head] = setIndexed(arr, rest, v)
		return
	}
	next, ok := m[head].(map[string]any)
	if !ok {
		next = map[string]any{}
	} else {
		next = maps.Clone(next)
	}
	setDotted(next, rest, v)
	m[head] = next
}

// setIndexed is arr, copied, with path (its first segment an index) set to
// v; an index outside arr leaves it as it is.
func setIndexed(arr []any, path string, v any) []any {
	idx, rest, nested := strings.Cut(path, ".")
	i, err := strconv.Atoi(idx)
	if err != nil || i < 0 || i >= len(arr) {
		return arr
	}
	arr = slices.Clone(arr)
	switch {
	case !nested && v == (removeField{}):
		return slices.Delete(arr, i, i+1)
	case !nested:
		arr[i] = v
	default:
		if m, ok := arr[i].(map[string]any); ok {
			m = maps.Clone(m)
			setDotted(m, rest, v)
			arr[i] = m
		} else if sub, ok := arr[i].([]any); ok {
			arr[i] = setIndexed(sub, rest, v)
		}
	}
	return arr
}

// ShellQuote is s as one POSIX shell word, as every next step quotes a
// value.
func ShellQuote(s string) string { return shellQuote(s) }

// shellQuote is s as one POSIX shell word.
func shellQuote(s string) string { return refusal.ShellQuote(s) }

// jsonText is v as compact JSON; a string stays as typed when it is no
// other JSON value, as --set reads it.
func jsonText(v any) string {
	if s, ok := v.(string); ok {
		var other any
		if json.Unmarshal([]byte(s), &other) != nil {
			return s
		}
	}
	return compactJSON(v)
}

// compactJSON is v as compact JSON with <, > and & as typed, so a
// placeholder reads as <value> in a printed call.
func compactJSON(v any) string {
	var b strings.Builder
	enc := json.NewEncoder(&b)
	enc.SetEscapeHTML(false)
	_ = enc.Encode(v) // decoded JSON values always encode
	return strings.TrimSuffix(b.String(), "\n")
}

// startFlag is s as --start takes it.
func startFlag(s *Start) string {
	ref := func(r *Ref) string { return r.String() }
	switch s.Name() {
	case "scratch":
		return strings.TrimSuffix("scratch:"+s.Scratch.Dir, ":")
	case "workload":
		return "workload:" + *s.Workload
	case "inferred":
		return "inferred:" + ref(s.Inferred)
	case "golden-path":
		return "golden-path:" + ref(s.GoldenPath)
	case "catalog":
		return "catalog:" + ref(s.Catalog)
	case "import":
		return "import:" + ref(s.Import)
	case "external":
		return "external:" + s.External.Identity
	case "upgrade-origin":
		return "upgrade-origin:" + ref(s.UpgradeOrigin)
	case "revision":
		return "revision:" + s.Revision.Digest
	case "adopt-live":
		return "adopt-live"
	}
	return s.Name() + ":<file>"
}

// cliOf is c as the pacto block plan command that plans it.
func cliOf(c Change) string {
	subject := string(c.Kind)
	if c.Name != "" {
		subject += "/" + c.Name
	}
	w := []string{"pacto", "block", "plan", shellQuote(subject)}
	flag := func(name, v string) {
		if v != "" {
			w = append(w, "--"+name, shellQuote(v))
		}
	}
	if c.Start != nil {
		flag("start", startFlag(c.Start))
		flag("language", c.Start.Skeleton)
		for _, o := range c.Start.Without {
			flag("without", o)
		}
		if c.Start.External != nil {
			flag("offering", c.Start.External.Offering)
		}
	}
	flag("action", string(c.Action))
	flag("owner", c.Owner)
	flag("version", c.Version)
	if c.Edit != nil {
		editFlags(c.Edit, flag)
	}
	flag("registry", c.Registry)
	return strings.Join(w, " ")
}

// editFlags passes every flag of e, as pacto block plan takes it, to flag.
func editFlags(e *Edit, flag func(name, v string)) {
	if e.Block != nil {
		flag("block", e.Block.String())
	}
	if e.Values != nil {
		flag("values-json", jsonText(e.Values))
	}
	for _, env := range slices.Sorted(maps.Keys(e.Environments)) {
		flag("environment-values", env+"=<file of "+jsonText(e.Environments[env])+">")
	}
	for _, k := range slices.Sorted(maps.Keys(e.Set)) {
		if k == AttachPath {
			for _, a := range asList(e.Set[k]) {
				m, _ := a.(map[string]any)
				attachable, _ := m["attachable"].(string)
				target, _ := m["target"].(string)
				flag("attach", attachable+"="+target)
			}
			continue
		}
		if s, ok := e.Set[k].(string); ok && k == "implements" {
			flag("implements", s)
			continue
		}
		flag("set", k+"="+jsonText(e.Set[k]))
	}
	for _, k := range e.Reset {
		flag("reset", k)
	}
}

// asList is v as a list, nil when it is none.
func asList(v any) []any {
	l, _ := v.([]any)
	return l
}

// mcpOf is c as the pacto_block_plan call that plans it.
func mcpOf(c Change) string {
	args := map[string]any{"kind": c.Kind}
	put := func(k string, v any) {
		if s, ok := v.(string); !ok || s != "" {
			args[k] = v
		}
	}
	put("name", c.Name)
	put("registry", c.Registry)
	put("owner", c.Owner)
	put("version", c.Version)
	put("action", string(c.Action))
	if c.Start != nil {
		if start, ok := startArg(c.Start); ok {
			args["start"] = start
		}
		put("language", c.Start.Skeleton)
	}
	if e := c.Edit; e != nil {
		if e.Block != nil {
			args["block"] = e.Block.String()
		}
		if e.Values != nil {
			args["values"] = e.Values
		}
		if e.Environments != nil {
			args["environments"] = e.Environments
		}
		if len(e.Set) > 0 || len(e.Reset) > 0 {
			edit := maps.Clone(e.Set)
			if edit == nil {
				edit = map[string]any{}
			}
			if len(e.Reset) > 0 {
				edit["reset"] = e.Reset
			}
			args["edit"] = edit
		}
	}
	return "pacto_block_plan " + compactJSON(args)
}

// startArg is s as the start argument of pacto_block_plan; false when s
// does not marshal.
func startArg(s *Start) (map[string]any, bool) {
	raw, err := json.Marshal(s)
	if err != nil {
		return nil, false
	}
	var start map[string]any
	_ = json.Unmarshal(raw, &start) // it marshalled above
	if gp, ok := start["goldenPath"]; ok {
		start["golden_path"] = gp
		delete(start, "goldenPath")
	}
	for _, k := range []string{"skeleton", "variables", "without"} {
		delete(start, k)
	}
	for k, v := range start {
		if r, ok := v.(map[string]any); ok && r["repo"] != nil {
			start[k] = refOfMap(r)
		}
	}
	return start, true
}

// refOfMap is a Ref as JSON decoded it, as a reference string.
func refOfMap(m map[string]any) string {
	repo, _ := m["repo"].(string)
	version, _ := m["version"].(string)
	digest, _ := m["digest"].(string)
	return Ref{Repo: repo, Version: version, Digest: digest}.String()
}

// changeFields are the paths a refusal names for a field of the change
// itself, as the CLI flag or the argument, with the placeholder a
// corrected call puts there.
var changeFields = map[string]string{"owner": "<team>", "version": "<version>", "registry": refusal.RegistryPlaceholder}

// correctable reports whether the next step of r is still its catalog's
// generic one and r names a field of the change: a parameter value, an
// edit path or a value of an environment, or the owner, version or
// registry of the change, which a corrected call sets.
func correctable(r *refusal.Refusal) bool {
	e, ok := refusal.Lookup(r.Code)
	_, field := changeFields[strings.TrimPrefix(r.Path, "--")]
	if !ok || r.Code == refusal.SchemaFileMissing || !stillGeneric(r, e, field) || !settablePath(r.Path) {
		return false // no value fixes a package that lacks its schema: its step reads what the block takes
	}
	if r.Code == refusal.ArgumentInvalid && r.Closest != "" && strings.HasPrefix(r.Path, "add_") {
		// an entry the edit adds, refused with the value that fixes it (a
		// name the contract already declares): the corrected call renames
		// the caller's own entry (unified audit R5-35)
		return true
	}
	if field {
		return true
	}
	if r.Code == refusal.InterfaceInvalid && strings.HasPrefix(r.Path, "core.properties.") {
		return true // a field of the core the rule names: the call with it set (unified audit R16-13)
	}
	if r.Code == refusal.ArgumentInvalid && strings.HasPrefix(r.Path, "values.") {
		return true // a value of the document the check refused with the catalog's words: the call with it set (unified audit R16-13)
	}
	return e.Family == refusal.FamilyParameters && !strings.HasPrefix(r.Path, "--")
}

// stillGeneric reports whether the next step of r is its catalog entry e's
// generic one, or (field: r names a change field) a template.
func stillGeneric(r *refusal.Refusal, e refusal.Entry, field bool) bool {
	// A change field's next step that is still a template (pacto block plan
	// golden-path --owner <team>) is corrected too: the caller's call holds
	// what the template leaves out.
	if field && strings.HasPrefix(r.CLI, "pacto block plan ") && strings.Contains(r.CLI, "<") {
		return true
	}
	// a catalog next a check extended with a hint ("; pacto block get <ref> --detail input_schema
	// lists the parameters") is still the generic one (unified audit R4-37)
	return r.CLI == e.Next || strings.HasPrefix(r.CLI, e.Next+";") ||
		e.Family == refusal.FamilyParameters && !e.Person && !strings.HasPrefix(r.CLI, "pacto ") // prose names no call: the corrected call does
}

// settablePath reports whether path names a field a call sets: never
// empty, a reference or a file.
func settablePath(path string) bool {
	return path != "" && !strings.ContainsAny(path, "/@") &&
		!strings.HasSuffix(path, ".yaml") && !strings.HasSuffix(path, ".json")
}

// corrected sets the next step of every refusal of p (and err) that a
// corrected call fixes to c, the caller's own change, with the field the
// refusal names set to the closest valid value or a placeholder: the same
// call on the CLI and over MCP (unified audit V20).
func corrected(c Change, p *Plan, err error) {
	for i := range p.Refusals {
		correctRefusal(c, p, &p.Refusals[i])
	}
	if r, ok := refusal.As(err); ok {
		correctRefusal(c, p, r)
	}
}

// correctRefusal is corrected for one refusal r of p.
func correctRefusal(c Change, p *Plan, r *refusal.Refusal) {
	defer func() {
		if c.Name != "" && !r.Corrected {
			_ = r.ForBlock(string(c.Kind) + "/" + c.Name) // the block planned, never <ref> (unified audit R16-13)
		}
	}()
	forCaller(c, r)
	if !correctable(r) {
		return
	}
	hinted(c, r)
	set, more := correctedSet(r, p)
	if secrets := secretRefs(set, r, p); len(secrets) > 0 && !strings.Contains(r.Message, "ask the person which Secret") {
		r.WithMessage(refusal.Clause(r.Message) + "; " + SecretAsk(secrets))
	}
	if len(more) > 0 && !strings.Contains(r.Message, "; also ") {
		r.WithMessage(refusal.Clause(r.Message) + "; also " + strings.Join(more, ", "))
	}
	call := CallOf(c, set)
	if call == CallOf(c, nil) {
		// the correction sets nothing the call does not already hold, so it
		// is the refused call again (unified audit R16-13): the next step
		// reads the fields the kind's document takes instead
		cli, mcp := SchemaRead(c.Kind, c.Registry)
		_ = r.Corrects(cli, mcp)
		return
	}
	_ = r.Corrects(call.CLI, call.MCP) // sets r in place
}

// SchemaRead is the one read of the fields a kind's document takes, on the
// CLI and over MCP, with the caller's registry when it named one: it reads
// for a block not yet published too.
func SchemaRead(kind Kind, registry string) (cli, mcp string) {
	args := map[string]string{"ref": string(kind), "detail": "schema"}
	cli = "pacto block get " + string(kind) + " --detail schema"
	if registry != "" {
		args["registry"] = registry
		cli += " --registry " + shellQuote(registry)
	}
	return cli, "pacto_block_get " + compactJSON(args)
}

// DocumentRefused is the refusal of a whole-document plan whose values do
// not fit its document: msg, then the plan that follows reading the kind's
// fields (--values-json, the one flag that takes the document inline), with
// that read as its next step on the CLI and over MCP: one record for every
// planner of a whole-document kind (unified audit R11-32).
func DocumentRefused(code refusal.Code, path string, kind Kind, registry, msg string) *refusal.Refusal {
	cli, mcp := SchemaRead(kind, registry)
	return refusal.New(code, path, msg+": read the fields its document takes (a gate's, per type), then plan again with the whole document, pacto block plan "+string(kind)+
		" --values-json '<the document as JSON>' (pacto_block_plan values)").Corrects(cli, mcp)
}

// forCaller words r for c: the kind planned and the registry the caller
// named, never an offering's words or the placeholder.
func forCaller(c Change, r *refusal.Refusal) {
	if c.Kind != KindOffering && c.Kind != KindService && c.Kind != "" {
		// ponytail: the value checker words every document as an
		// offering's; name the kind planned here instead (unified audit V20).
		r.WithMessage(strings.ReplaceAll(r.Message, "this offering", "this "+string(c.Kind)))
	}
	if c.Registry != "" && !r.Corrected {
		// the registry the caller named, never the placeholder (unified audit V20)
		r.CLI = strings.ReplaceAll(r.CLI, refusal.RegistryPlaceholder, c.Registry)
		r.MCP = strings.ReplaceAll(r.MCP, refusal.RegistryPlaceholder, c.Registry)
	}
	if e, _ := refusal.Lookup(r.Code); r.Code == refusal.RegistryUnreadable && c.Registry != "" && r.MCP == strings.ReplaceAll(e.MCP, refusal.RegistryPlaceholder, c.Registry) {
		// the listing of the caller's own registry and kind, the same on the
		// CLI, over MCP and in the catalog (refusal.UnreadableNext), never the
		// placeholder or a dropped --kind (unified audit R4-37, R6-17)
		r.CLI, r.MCP = refusal.UnreadableNext(c.Registry, string(c.Kind))
	}
}

// hinted keeps beside r's corrected call the adapter's schema and the
// check's own hint.
func hinted(c Change, r *refusal.Refusal) {
	if adapter, ok := c.Edit.adapterRef(); ok && strings.HasPrefix(r.Path, "adapterValues.") {
		r.WithMessage(refusal.Clause(r.Message) + "; the adapter's fields and their values: pacto block get " + adapter + " --detail schema (pacto_block_get {ref: " + adapter + ", detail: schema})")
	}
	if e, _ := refusal.Lookup(r.Code); r.CLI != e.Next && !strings.HasPrefix(r.CLI, "pacto ") && !strings.Contains(r.Message, r.CLI) {
		r.WithMessage(refusal.Clause(r.Message) + " (" + r.CLI + ")") // the check's own hint stays beside the corrected call
	}
}

// secretRefs sets in set every field r or p refused for a literal on a
// secret-typed field to a Secret reference whose name and key the person
// gives (secretRefPlaceholder), and answers their paths: the corrected call
// never repeats the literal (unified audit RC61) nor reads <redacted>, and
// it takes the reference the field takes (unified audit R12-34, RC18).
func secretRefs(set map[string]any, r *refusal.Refusal, p *Plan) []string {
	var paths []string
	// r may be the call's error rather than one of p's refusals (unified audit R11-32)
	for _, o := range append([]refusal.Refusal{*r}, p.Refusals...) {
		if o.Code == refusal.ParameterSensitive && o.Path != "" && correctable(&o) && !slices.Contains(paths, o.Path) {
			set[o.Path], paths = secretRefPlaceholder(), append(paths, o.Path)
		}
	}
	return paths
}

// secretRefPlaceholder is the Secret reference a corrected call sets on a
// sensitive field: its name and key are the person's to give.
func secretRefPlaceholder() map[string]any {
	return map[string]any{"secretKeyRef": map[string]any{"name": "<Secret name>", "key": "<key in the Secret>"}}
}

// SecretAsk is what a refusal says of the sensitive fields its corrected
// call leaves out: the person names the Secret, and the call sets each to
// a reference to it.
func SecretAsk(paths []string) string {
	return "ask the person which Secret holds " + strings.Join(paths, ", ") + ", then set each to {secretKeyRef: {name: <that Secret>, key: <its key>}}"
}

// correctedSet is every field p refused with r's code set in the one
// call, so one answer names every missing value (unified audit U20), and
// the paths beside r's own.
func correctedSet(r *refusal.Refusal, p *Plan) (map[string]any, []string) {
	set := map[string]any{}
	var more []string
	for _, o := range append([]refusal.Refusal{*r}, p.Refusals...) {
		if o.Code != r.Code || o.Path == "" || set[o.Path] != nil || !correctable(&o) {
			continue
		}
		set[o.Path] = correctedValue(o)
		if o.Path != r.Path {
			more = append(more, o.Path)
		}
	}
	return set, more
}

// correctedValue is what a corrected call sets at o's path: its closest
// valid value, or the placeholder of the field.
func correctedValue(o refusal.Refusal) any {
	if o.Code == refusal.ParameterNotDeclared {
		return removeField{} // a field the block does not declare is removed, never set again (unified audit R4-37)
	}
	if o.Closest != "" && !strings.ContainsAny(o.Closest, ",; ") {
		return o.Closest
	}
	if p, field := changeFields[strings.TrimPrefix(o.Path, "--")]; field {
		return p
	}
	return typedPlaceholder(o.Type())
}

// typedPlaceholder is the placeholder of a field of JSON Schema type t, so
// a corrected call type-checks against the schema once the person fills
// it: a list for an array, an object for an object, else ValuePlaceholder
// (unified audit R12-34, RC18).
func typedPlaceholder(t string) any {
	switch t {
	case "array":
		return []any{ValuePlaceholder}
	case "object":
		return map[string]any{}
	}
	return ValuePlaceholder
}

// removeField is the value a corrected call sets at a path it removes.
type removeField struct{}

// adapterRef is the adapter e binds, when it sets one.
func (e *Edit) adapterRef() (string, bool) {
	if e == nil {
		return "", false
	}
	s, ok := e.Set["adapter"].(string)
	return s, ok && s != ""
}

// Redacted is c with every value of its edit that reads as a credential
// replaced (refusal.Redact), as a refused plan echoes the change back: a
// refused plan is nothing to publish, so its echo never needs the value
// (unified audit RC61).
func (c Change) Redacted() Change {
	if c.Edit == nil {
		return c
	}
	e := *c.Edit
	e.Set, e.Values = redactedMap(e.Set), redactedMap(e.Values)
	if e.Environments != nil {
		envs := make(map[string]map[string]any, len(e.Environments))
		for k, v := range e.Environments {
			envs[k] = redactedMap(v)
		}
		e.Environments = envs
	}
	c.Edit = &e
	return c
}

// redactedMap is m, decoded JSON, through refusal.Redact; m itself when
// nothing in it reads as a credential.
func redactedMap(m map[string]any) map[string]any {
	if m == nil {
		return nil
	}
	text := compactJSON(m)
	red := refusal.Redact(text)
	if red == text {
		return m
	}
	var out map[string]any
	if json.Unmarshal([]byte(red), &out) == nil {
		return out
	}
	// a match ran past its value (a private key with no END line eats the
	// rest of the text): mask key by key, never echo m itself
	out = make(map[string]any, len(m))
	for k, v := range m {
		out[k] = refusal.Redacted
		if len(m) > 1 {
			out[k] = redactedMap(map[string]any{k: v})[k]
		}
	}
	return out
}
