package main

import (
	"fmt"
	"os"
	"regexp"
	"sort"
	"strings"
)

// scope resolves ${NAME} against, in order: macro parameters (innermost
// first), saved values, the scenario's vars and the process environment.
// ${NAME:-default} falls back to default; ${ref:X}, ${kinds:GROUP} and
// ${accepts:NS/OP/DECISION} (the unknowns a decision on an Operation
// accepts, as JSON) are resolver functions; an argv element that is exactly
// ${acceptFlags:NS/OP/DECISION} splats into their --accept-unknown flags
// (Runner.acceptFlags); $$ is a literal $. An undefined name is an error, never
// an empty string: a typo fails where it is, not three steps later.
type scope struct {
	params []map[string]string
	saved  map[string]string
	vars   Vars
	env    func(string) (string, bool)
	fn     func(name, arg string) (string, error)
}

func newScope(vars Vars) *scope {
	return &scope{saved: map[string]string{}, vars: vars, env: os.LookupEnv}
}

// with returns a scope whose innermost parameters are p.
func (s *scope) with(p map[string]string) *scope {
	c := *s
	c.params = append([]map[string]string{p}, s.params...)
	return &c
}

func (s *scope) lookup(name string, depth int) (string, bool, error) {
	for _, p := range s.params {
		if v, ok := p[name]; ok {
			return v, true, nil
		}
	}
	if v, ok := s.saved[name]; ok {
		return v, true, nil
	}
	if v, ok := s.vars.Values[name]; ok {
		out, err := s.expand(v, depth+1)
		return out, true, err
	}
	if v, ok := s.env(name); ok {
		return v, true, nil
	}
	return "", false, nil
}

// expand resolves every reference in str.
func (s *scope) Expand(str string) (string, error) { return s.expand(str, 0) }

func (s *scope) expand(str string, depth int) (string, error) {
	if depth > 20 {
		return "", fmt.Errorf("vars refer to each other in a loop expanding %q", str)
	}
	var b strings.Builder
	for i := 0; i < len(str); i++ {
		if str[i] != '$' || i+1 == len(str) {
			b.WriteByte(str[i])
			continue
		}
		key, n := "", 0
		switch str[i+1] {
		case '$':
			b.WriteByte('$')
			i++
			continue
		case '{':
			end := closing(str, i+2)
			if end < 0 {
				return "", fmt.Errorf("unclosed ${ in %q", str)
			}
			inner, err := s.expand(str[i+2:end], depth+1)
			if err != nil {
				return "", err
			}
			key, n = inner, end-i
		default:
			n = 1
			for i+n < len(str) && isNameByte(str[i+n], n > 1) {
				n++
			}
			if n == 1 {
				b.WriteByte('$')
				continue
			}
			key, n = str[i+1:i+n], n-1
		}
		v, err := s.resolve(key, depth)
		if err != nil {
			return "", err
		}
		b.WriteString(v)
		i += n
	}
	return b.String(), nil
}

// closing is the index of the } that closes a ${ opened before from.
func closing(str string, from int) int {
	depth := 1
	for j := from; j < len(str); j++ {
		switch {
		case str[j] == '}':
			if depth--; depth == 0 {
				return j
			}
		case str[j] == '$' && j+1 < len(str) && str[j+1] == '{':
			depth++
			j++
		}
	}
	return -1
}

func isNameByte(c byte, digitOK bool) bool {
	return c == '_' || c >= 'A' && c <= 'Z' || c >= 'a' && c <= 'z' || digitOK && c >= '0' && c <= '9'
}

func (s *scope) resolve(key string, depth int) (string, error) {
	name, def, hasDef := strings.Cut(key, ":-")
	if fn, arg, isFn := strings.Cut(name, ":"); isFn && !hasDef {
		if s.fn == nil {
			return "", fmt.Errorf("no resolver for ${%s}", key)
		}
		return s.fn(fn, arg)
	}
	v, ok, err := s.lookup(name, depth)
	switch {
	case err != nil:
		return "", err
	case ok && (v != "" || !hasDef):
		return v, nil
	case hasDef:
		return def, nil
	}
	return "", fmt.Errorf("undefined variable %s", name)
}

// expandAll expands every string of a list.
func (s *scope) expandAll(list []string) ([]string, error) {
	out := make([]string, len(list))
	for i, v := range list {
		e, err := s.Expand(v)
		if err != nil {
			return nil, err
		}
		out[i] = e
	}
	return out, nil
}

// expandMap expands every value (and key) of a map.
func (s *scope) expandMap(m map[string]string) (map[string]string, error) {
	out := make(map[string]string, len(m))
	for k, v := range m {
		ek, err := s.Expand(k)
		if err != nil {
			return nil, err
		}
		if out[ek], err = s.Expand(v); err != nil {
			return nil, err
		}
	}
	return out, nil
}

// envValueMax bounds a value environ exports. Linux refuses any exec whose
// one environment string passes 128 KiB, or whose strings together pass
// ARG_MAX, with E2BIG: one saved log or rendered chart would fail every
// later process. A larger value reaches a process as stdin or a file.
// ponytail: per-value cap only; add a total budget if 64+ values near it.
const envValueMax = 32 << 10

// environ is what a subprocess sees: the process environment, then every
// var that expands now and every saved value. A var that names a value not
// saved yet, or one over envValueMax, is left out.
func (s *scope) environ() []string {
	m := map[string]string{}
	for _, k := range s.vars.Keys {
		if v, err := s.Expand(s.vars.Values[k]); err == nil {
			m[k] = v
		}
	}
	for k, v := range s.saved {
		m[k] = v
	}
	for i := len(s.params) - 1; i >= 0; i-- {
		for k, v := range s.params[i] {
			m[k] = v
		}
	}
	keys := make([]string, 0, len(m))
	for k := range m {
		if validEnvName(k) && len(m[k]) <= envValueMax {
			keys = append(keys, k)
		}
	}
	sort.Strings(keys)
	env := os.Environ()
	for _, k := range keys {
		env = append(env, k+"="+m[k])
	}
	return env
}

// validEnvName: only shell names reach a subprocess (a saved C_shop_0.1.0 does not).
func validEnvName(k string) bool {
	for i, r := range k {
		if r != '_' && (r < 'A' || r > 'Z') && (r < 'a' || r > 'z') && (i == 0 || r < '0' || r > '9') {
			return false
		}
	}
	return k != ""
}

// because is a claim's text expanded; a text that does not expand is shown
// as written (it only words a failure).
func (s *scope) because(text string) string {
	if v, err := s.Expand(text); err == nil {
		return v
	}
	return text
}

// expandExpect is a copy of e with every string expanded; a regex that no
// longer compiles once expanded is an error.
func (s *scope) expandExpect(e *Expect) (*Expect, error) {
	if e == nil {
		return nil, nil
	}
	out := *e
	var err error
	all := func(list []string) []string {
		if err != nil || list == nil {
			return list
		}
		var v []string
		v, err = s.expandAll(list)
		return v
	}
	one := func(p *string) *string {
		if err != nil || p == nil {
			return p
		}
		var v string
		v, err = s.Expand(*p)
		return &v
	}
	out.Contains, out.NotContains, out.Matches, out.Equals = all(e.Contains), all(e.NotContains), all(e.Matches), one(e.Equals)
	out.Exit = *one(&e.Exit)
	out.JSON = make([]JSONExpect, len(e.JSON))
	for i, j := range e.JSON {
		j.Path, j.Matches, j.Inner = *one(&j.Path), *one(&j.Matches), *one(&j.Inner)
		j.Equals, j.Contains, j.NotContains, j.Where = one(j.Equals), all(j.Contains), all(j.NotContains), all(j.Where)
		out.JSON[i] = j
	}
	if err != nil {
		return nil, err
	}
	for _, re := range append(append([]string{}, out.Matches...), jsonRegexes(out.JSON)...) {
		if _, err := regexp.Compile(re); err != nil {
			return nil, fmt.Errorf("the expanded regex %q: %w", re, err)
		}
	}
	return &out, nil
}

func jsonRegexes(list []JSONExpect) []string {
	var out []string
	for _, j := range list {
		out = append(append(out, j.Matches), j.Where...)
	}
	return out
}
