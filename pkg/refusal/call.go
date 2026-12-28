package refusal

import "strings"

// ArgOf is the argument a refusal's path names, as an MCP call names it:
// --sign-key and sign_key are both sign_key.
func ArgOf(path string) string {
	return strings.ReplaceAll(strings.TrimPrefix(path, "--"), "-", "_")
}

// FlagOf is the CLI flag of the MCP argument arg: sign_key is sign-key.
func FlagOf(arg string) string { return strings.ReplaceAll(arg, "_", "-") }

// AskPerson is what a corrected call puts on an argument the caller left
// out and only the person can give: a value the agent never invents.
const AskPerson = "<ask the person>"

// IsPlaceholder reports whether v is a placeholder a next step or a help
// recipe shows, never a value (unified audit R10-30, RC18): a value in angle
// brackets (<ask the person>, <service>) or one that asks the person. An
// identity argument holding one is refused as if it were empty.
func IsPlaceholder(v string) bool {
	t := strings.TrimSpace(v)
	return len(t) > 1 && strings.HasPrefix(t, "<") && strings.HasSuffix(t, ">") || strings.Contains(strings.ToLower(t), "ask the person")
}

// PersonNamed reports whether v names someone: not empty and no placeholder.
// Every identity argument (on_behalf_of, --on-behalf-of) is read through it.
func PersonNamed(v string) bool { return strings.TrimSpace(v) != "" && !IsPlaceholder(v) }

// Placeholder is what a corrected call puts on the argument arg the
// caller left out, the same on the CLI and over MCP (unified audit R5-35,
// RC18): the one registry placeholder for a registry, else AskPerson.
func Placeholder(arg string) string {
	if arg == "registry" {
		return RegistryPlaceholder
	}
	return AskPerson
}

// ForCommand is r with its CLI next step the caller's own command (argv,
// the words after pacto) with the flag r's path names added at its
// placeholder, when argv lacks the flag and the command takes it (takes,
// by flag name): the CLI half of the one corrected call an MCP next step
// makes from the same arguments, so both surfaces answer the same call,
// corrected (unified audit R5-35, RC18). A refusal whose next step is
// already a corrected call, or that names no flag of the command, is r as
// it is. r is changed in place and returned.
func (r *Refusal) ForCommand(argv []string, takes func(flag string) bool) *Refusal {
	arg := ArgOf(r.Path)
	flag := FlagOf(arg)
	// a check that named its own runnable next step (a schema read, no
	// placeholder) keeps it: the generic corrected flag is no better (R11-32)
	if e, _ := Lookup(r.Code); r.Corrected || r.CLI != "" && r.CLI != e.Next && !strings.Contains(r.CLI, "<") ||
		arg == "" || strings.ContainsAny(arg, "./[]@ ") || !takes(flag) {
		return r
	}
	given := []string{flag}
	if flag == "values" && takes("values-json") {
		flag = "values-json" // --values reads a file: inline values are --values-json (R11-32)
		given = append(given, flag)
	}
	words := make([]string, 0, len(argv)+3)
	words = append(words, "pacto")
	for _, a := range argv {
		for _, g := range given {
			if a == "--"+g || strings.HasPrefix(a, "--"+g+"=") {
				return r // the caller passed it: its value is what the refusal is about
			}
		}
		words = append(words, ShellQuote(a))
	}
	r.CLI = Redact(strings.Join(append(words, "--"+flag, ShellQuote(Placeholder(arg))), " "))
	r.Agent = AgentStep(r.CLI)
	return r
}

// ShellQuote is s as one POSIX shell word, as every next step quotes a
// value.
func ShellQuote(s string) string {
	if s != "" && !strings.ContainsAny(s, " \t\n'\"\\$`!*?[]{}()<>|&;#~") {
		return s
	}
	return "'" + strings.ReplaceAll(s, "'", `'\''`) + "'"
}

// Corrects sets r's next step to the one corrected call cli and mcp,
// built from the caller's own arguments, with its agent form (AgentStep)
// kept beside it: the one setter of a corrected call (unified audit RC18).
func (r *Refusal) Corrects(cli, mcp string) *Refusal {
	r.CLI, r.MCP, r.Agent, r.Corrected = Redact(cli), Redact(mcp), AgentStep(cli), true
	return r
}

// FlagValue is the value r's CLI next step gives --flag, "" when it gives
// none, a placeholder or is no command: what the MCP next step of the same call carries
// at that argument, so both surfaces name the same filled values (unified
// audit R12-34, RC18: a registry the CLI filled was <host/path> over MCP).
func (r *Refusal) FlagValue(flag string) string {
	if !strings.HasPrefix(r.CLI, "pacto ") {
		return "" // prose that names a flag gives it no value
	}
	words := strings.Fields(r.CLI)
	for i, w := range words {
		v, ok := strings.CutPrefix(w, "--"+flag+"=")
		if !ok && w == "--"+flag && i+1 < len(words) {
			v, ok = words[i+1], true
		}
		if v = strings.TrimRight(strings.Trim(v, "'\""), ",;"); ok && v != "" && !IsPlaceholder(v) {
			return v
		}
	}
	return ""
}

// ShellWords splits a command line as a POSIX shell does for the lines
// block.CallOf, the task index and the help print, the inverse of ShellQuote: fields apart by blanks, a
// single-quoted run kept whole, a backslash at a line's end joining lines.
// A next step is read back through it to carry the caller's flags.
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

// ForBlock is r with the placeholders of its next steps that stand for the
// block the caller's call named filled (unified audit R16-13, RC18): <ref>
// is ref (kind/name or an oci:// reference) and <kind> (<service> on a
// service) its name, on the CLI and over MCP alike. "" keeps r as it is.
// r is changed in place and returned.
func (r *Refusal) ForBlock(ref string) *Refusal {
	r.CLI, r.MCP = BlockFilled(r.CLI, ref), BlockFilled(r.MCP, ref)
	r.Agent = AgentStep(r.CLI)
	return r
}

// BlockFilled is s, a next step, with the placeholders that stand for the
// block ref names filled, as ForBlock fills a refusal's: a plan note's
// command reads it too. "" keeps s.
func BlockFilled(s, ref string) string {
	if ref == "" {
		return s
	}
	repl := []string{"<ref>", ref}
	if kind, name, ok := strings.Cut(ref, "/"); ok && !strings.Contains(kind, ":") && name != "" && !strings.Contains(name, "/") {
		repl = append(repl, kind+"/<"+kind+">", kind+"/"+name, kind+"/<name>", kind+"/"+name, "<"+kind+">", name)
	}
	return strings.NewReplacer(repl...).Replace(s)
}
