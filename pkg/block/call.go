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
	return Call{CLI: cliOf(c), MCP: mcpOf(c)}
}

// withSet is c with every path of set applied where the caller gave that
// part of the change: values.<field> into the values, environments.<env>.
// <field> into that environment's, any other path into the edit's set.
func withSet(c Change, set map[string]any) Change {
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
		v := set[path]
		if field, ok := strings.CutPrefix(path, "values."); ok {
			switch {
			case e.Values == nil && e.Set != nil:
				e.Set[field] = v // a kind whose values are its document, edited by path
			default:
				if e.Values == nil {
					e.Values = map[string]any{}
				}
				setDotted(e.Values, field, v)
			}
			continue
		}
		if rest, ok := strings.CutPrefix(path, "environments."); ok && e.Environments != nil {
			env, field, _ := strings.Cut(rest, ".")
			if _, has := e.Environments[env]; has && field != "" {
				vals := maps.Clone(e.Environments[env])
				setDotted(vals, field, v)
				e.Environments[env] = vals
				continue
			}
		}
		if e.Set == nil {
			e.Set = map[string]any{}
		}
		if !setInside(e.Set, path, v) {
			e.Set[path] = v
		}
	}
	c.Edit = &e
	return c
}

// setInside sets path inside the value of the edit key that holds it, so a
// corrected call fixes the caller's own value rather than adding a second
// path beside it: adapterValues.securityGroups.0 inside
// adapterValues.securityGroups, and a service edit's environments[0].x
// inside add_environments[0]. False when no key of set holds path.
func setInside(set map[string]any, path string, v any) bool {
	steps := pathSteps(path)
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
		m := map[string]any{}
		var next any
		if !setAt(&next, steps[1:], v) {
			return false
		}
		m[steps[0]] = next
		*at = m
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
		m[head] = v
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

// shellQuote is s as one POSIX shell word.
func shellQuote(s string) string {
	if s != "" && !strings.ContainsAny(s, " \t\n'\"\\$`!*?[]{}()<>|&;#~") {
		return s
	}
	return "'" + strings.ReplaceAll(s, "'", `'\''`) + "'"
}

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
	if e := c.Edit; e != nil {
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
			if k == "implements" {
				if s, ok := e.Set[k].(string); ok {
					flag("implements", s)
					continue
				}
			}
			flag("set", k+"="+jsonText(e.Set[k]))
		}
		for _, k := range e.Reset {
			flag("reset", k)
		}
	}
	flag("registry", c.Registry)
	return strings.Join(w, " ")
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
		if raw, err := json.Marshal(c.Start); err == nil {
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
	// A change field's next step that is still a template (pacto block plan
	// golden-path --owner <team>) is corrected too: the caller's call holds
	// what the template leaves out.
	template := field && strings.HasPrefix(r.CLI, "pacto block plan ") && strings.Contains(r.CLI, "<")
	if !ok || r.CLI != e.Next && !template || r.Path == "" || strings.Contains(r.Path, "://") ||
		strings.HasSuffix(r.Path, ".yaml") || strings.HasSuffix(r.Path, ".json") { // a file, never a field a call sets
		return false
	}
	if field {
		return true
	}
	return e.Family == refusal.FamilyParameters && !strings.HasPrefix(r.Path, "--")
}

// corrected sets the next step of every refusal of p (and err) that a
// corrected call fixes to c, the caller's own change, with the field the
// refusal names set to the closest valid value or a placeholder: the same
// call on the CLI and over MCP (unified audit V20).
func corrected(c Change, p *Plan, err error) {
	fix := func(r *refusal.Refusal) {
		if c.Kind != KindOffering && c.Kind != KindService && c.Kind != "" {
			// ponytail: the value checker words every document as an
			// offering's; name the kind planned here instead (unified audit V20).
			r.Message = strings.ReplaceAll(r.Message, "this offering", "this "+string(c.Kind))
		}
		if c.Registry != "" && !r.Corrected {
			// the registry the caller named, never the placeholder (unified audit V20)
			r.CLI = strings.ReplaceAll(r.CLI, refusal.RegistryPlaceholder, c.Registry)
			r.MCP = strings.ReplaceAll(r.MCP, refusal.RegistryPlaceholder, c.Registry)
		}
		if !correctable(r) {
			return
		}
		if adapter, ok := c.Edit.adapterRef(); ok && strings.HasPrefix(r.Path, "adapterValues.") {
			r.Message += "; the adapter's fields and their values: pacto block get " + adapter + " --detail schema (pacto_block_get {ref: " + adapter + ", detail: schema})"
		}
		// Every field the plan refused with the same code is set in the
		// one call, so one answer names every missing value (unified audit U20).
		set := map[string]any{}
		var more []string
		for _, o := range append([]refusal.Refusal{*r}, p.Refusals...) {
			if o.Code != r.Code || o.Path == "" || set[o.Path] != nil || !correctable(&o) {
				continue
			}
			v := any(ValuePlaceholder)
			if p, field := changeFields[strings.TrimPrefix(o.Path, "--")]; field {
				v = p
			}
			if o.Closest != "" && !strings.ContainsAny(o.Closest, ",; ") {
				v = o.Closest
			}
			set[o.Path] = v
			if o.Path != r.Path {
				more = append(more, o.Path)
			}
		}
		if len(more) > 0 && !strings.Contains(r.Message, "; also ") {
			r.Message += "; also " + strings.Join(more, ", ")
		}
		call := CallOf(c, set)
		r.CLI, r.MCP, r.Corrected = call.CLI, call.MCP, true
	}
	for i := range p.Refusals {
		fix(&p.Refusals[i])
	}
	if r, ok := refusal.As(err); ok {
		fix(r)
	}
}

// adapterRef is the adapter e binds, when it sets one.
func (e *Edit) adapterRef() (string, bool) {
	if e == nil {
		return "", false
	}
	s, ok := e.Set["adapter"].(string)
	return s, ok && s != ""
}

// ShellWords splits a command line as a POSIX shell does for the lines
// CallOf, the task index and the help print: fields apart by blanks, a
// single-quoted run kept whole, a backslash at a line's end joining lines.
// A test runs each printed command through it.
func ShellWords(s string) []string {
	var out []string
	var b strings.Builder
	in, quoted, escaped := false, false, false
	for _, r := range strings.ReplaceAll(s, "\\\n", " ") {
		switch {
		case escaped:
			b.WriteRune(r)
			escaped = false
		case r == '\\' && !quoted:
			escaped, in = true, true
		case r == '\'':
			quoted, in = !quoted, true
		case !quoted && (r == ' ' || r == '\n'):
			if in {
				out, in = append(out, b.String()), false
				b.Reset()
			}
		default:
			b.WriteRune(r)
			in = true
		}
	}
	if in {
		out = append(out, b.String())
	}
	return out
}
