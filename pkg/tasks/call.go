package tasks

import (
	"encoding/json"
	"fmt"
	"regexp"
	"strings"
)

// Call is one MCP tool call a text names: the tool and its arguments, nil
// when the text names the tool with none.
type Call struct {
	Tool string
	Args map[string]any
}

// toolName is a Pacto tool name where a text names one.
var toolName = regexp.MustCompile(`\bpacto_[a-z0-9_]*[a-z0-9]`)

// ParseCall is every MCP call text names, in order: the one grammar of a
// call in a task's MCP example, a refusal's MCP next step, a prompt step
// and the agent context. A call is a tool name, optionally followed by
// its arguments in braces: "pacto_x {a, b: <v>, c: {d: [1, 2]}}". A key or
// a string is quoted JSON or bare; a bare key with no value is the
// placeholder "<key>", a bare value is JSON when it reads as one (true, 2)
// and a string otherwise, and a placeholder in angle brackets is one
// string whatever it holds. The error is the first call whose arguments do
// not parse; the calls before it are returned.
func ParseCall(text string) ([]Call, error) {
	var calls []Call
	for _, loc := range toolName.FindAllStringIndex(text, -1) {
		c := Call{Tool: text[loc[0]:loc[1]]}
		rest := strings.TrimLeft(text[loc[1]:], " ")
		if strings.HasPrefix(rest, "{") {
			p := &callParser{s: rest}
			v, err := p.object()
			if err != nil {
				return calls, fmt.Errorf("%s: %w", c.Tool, err)
			}
			c.Args = v
		}
		calls = append(calls, c)
	}
	return calls, nil
}

// LeadingTool is the tool a text opens with, "" when it opens with none:
// the tool a next step sends the agent to first.
func LeadingTool(text string) string {
	calls, _ := ParseCall(text)
	if len(calls) == 0 || !strings.HasPrefix(text, calls[0].Tool) {
		return ""
	}
	return calls[0].Tool
}

// placeholder is one placeholder a call or a command shows: <name>.
var placeholder = regexp.MustCompile(`<[^<>]+>`)

// FillText is text with every placeholder <name> replaced by fill(name),
// kept as it is where fill answers "": the one fill of a next step's
// placeholders, a call's (FillPlaceholders) and a command's.
func FillText(text string, fill func(name string) string) string {
	return placeholder.ReplaceAllStringFunc(text, func(p string) string {
		if v := fill(p[1 : len(p)-1]); v != "" {
			return v
		}
		return p
	})
}

// FillPlaceholders is c with every placeholder in its arguments, at any
// depth, filled (FillText): a value that is one whole placeholder takes
// the fill as JSON when it reads as one (2, true), a string otherwise.
func FillPlaceholders(c Call, fill func(name string) string) Call {
	var walk func(v any) any
	walk = func(v any) any {
		switch x := v.(type) {
		case map[string]any:
			out := make(map[string]any, len(x))
			for k, e := range x {
				out[k] = walk(e)
			}
			return out
		case []any:
			out := make([]any, len(x))
			for i, e := range x {
				out[i] = walk(e)
			}
			return out
		case string:
			filled := FillText(x, fill)
			var j any
			if placeholder.FindString(x) == x && filled != x && json.Unmarshal([]byte(filled), &j) == nil {
				return j
			}
			return filled
		}
		return v
	}
	if c.Args != nil {
		c.Args, _ = walk(c.Args).(map[string]any)
	}
	return c
}

type callParser struct {
	s string
	i int
}

func (p *callParser) space() {
	for p.i < len(p.s) && (p.s[p.i] == ' ' || p.s[p.i] == '\n' || p.s[p.i] == '\t') {
		p.i++
	}
}

func (p *callParser) peek() byte {
	p.space()
	if p.i < len(p.s) {
		return p.s[p.i]
	}
	return 0
}

func (p *callParser) errorf(format string, a ...any) error {
	return fmt.Errorf("at %d of %q: %s", p.i, p.s, fmt.Sprintf(format, a...))
}

// object reads {member, ...}, p at its opening brace.
func (p *callParser) object() (map[string]any, error) {
	p.i++ // {
	out := map[string]any{}
	if p.peek() == '}' {
		p.i++
		return out, nil
	}
	for {
		key, err := p.scalar(":,}")
		if err != nil {
			return nil, err
		}
		k, _ := key.(string)
		if k == "" {
			return nil, p.errorf("a key is no string")
		}
		var v any = "<" + k + ">"
		if p.peek() == ':' {
			p.i++
			if v, err = p.value(",}"); err != nil {
				return nil, err
			}
		}
		out[k] = v
		switch p.peek() {
		case ',':
			p.i++
		case '}':
			p.i++
			return out, nil
		default:
			return nil, p.errorf("want , or }")
		}
	}
}

// array reads [value, ...], p at its opening bracket.
func (p *callParser) array() ([]any, error) {
	p.i++ // [
	out := []any{}
	if p.peek() == ']' {
		p.i++
		return out, nil
	}
	for {
		v, err := p.value(",]")
		if err != nil {
			return nil, err
		}
		out = append(out, v)
		switch p.peek() {
		case ',':
			p.i++
		case ']':
			p.i++
			return out, nil
		default:
			return nil, p.errorf("want , or ]")
		}
	}
}

// value reads an object, an array or a scalar that ends before one of
// stop.
func (p *callParser) value(stop string) (any, error) {
	switch p.peek() {
	case '{':
		return p.object()
	case '[':
		return p.array()
	}
	return p.scalar(stop)
}

// scalar reads a quoted string, a placeholder or a bare word that ends
// before one of stop.
func (p *callParser) scalar(stop string) (any, error) {
	switch p.peek() {
	case 0:
		return nil, p.errorf("unexpected end")
	case '"':
		end := p.i + 1
		for ; end < len(p.s) && p.s[end] != '"'; end++ {
			if p.s[end] == '\\' {
				end++
			}
		}
		if end >= len(p.s) {
			return nil, p.errorf("an unclosed string")
		}
		var s string
		if err := json.Unmarshal([]byte(p.s[p.i:end+1]), &s); err != nil {
			return nil, p.errorf("%v", err)
		}
		p.i = end + 1
		return s, nil
	case '<':
		end := strings.IndexByte(p.s[p.i:], '>')
		if end < 0 {
			return nil, p.errorf("an unclosed placeholder")
		}
		s := p.s[p.i : p.i+end+1]
		p.i += end + 1
		return s, nil
	}
	start := p.i
	for p.i < len(p.s) && !strings.ContainsRune(stop+"{}[]\"", rune(p.s[p.i])) {
		p.i++
	}
	word := strings.TrimSpace(p.s[start:p.i])
	if word == "" {
		return nil, p.errorf("an empty value")
	}
	var v any
	if json.Unmarshal([]byte(word), &v) == nil {
		return v, nil
	}
	return word, nil
}
