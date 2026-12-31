package mcp

import (
	"go/ast"
	"go/parser"
	"go/token"
	"reflect"
	"runtime"
	"slices"
	"strconv"
	"strings"
	"testing"
)

// TestPromptsNameOnlyAcceptedArguments (C6): every call a prompt's text
// names, with every argument filled, parses in the one call grammar
// (tasks.ParseCall) and passes only arguments its tool's input schema
// declares; every tool its _meta names is served somewhere; and every
// prompt argument its steps read is one of the prompt's own Arguments.
func TestPromptsNameOnlyAcceptedArguments(t *testing.T) {
	tools := toolRegistry(t)
	for _, p := range flowPrompts {
		tools[p.prompt.Name] = map[string]bool{} // a step may send the agent to another prompt, by name only
	}
	server := mustNew("test", Authoring{}, liveDeliveryModes(t))
	reads := promptArgReads(t)
	for _, p := range flowPrompts {
		args := map[string]string{}
		for _, a := range p.prompt.Arguments {
			args[a.Name] = "x-" + a.Name
		}
		if _, ok := args["scope"]; ok {
			args["scope"] = "service"
		}
		calls, text := promptSteps(t, server, p.prompt.Name, args)
		for _, b := range checkMCPNext(tools, text) {
			t.Errorf("%s: %s", p.prompt.Name, b)
		}
		for _, c := range calls {
			if _, ok := tools[c.Tool]; c.Tool != "" && !ok {
				t.Errorf("%s: _meta names %s, which no server serves", p.prompt.Name, c.Tool)
			}
		}
		var f any = p.steps
		if p.flow != nil {
			f = p.flow
		}
		name := runtime.FuncForPC(reflect.ValueOf(f).Pointer()).Name()
		name = name[strings.LastIndex(name, ".")+1:]
		for _, read := range reads[name] {
			if _, ok := args[read]; !ok {
				t.Errorf("%s: its steps (%s) read the argument %q, which the prompt does not declare", p.prompt.Name, name, read)
			}
		}
	}
	if len(reads["createInfrastructureSteps"]) == 0 {
		t.Fatal("the argument walk read nothing")
	}
}

// promptArgReads is, for each function of the prompt files that takes
// args, the argument names it reads (arg(args, "x"), args["x"]), with
// those of the functions it passes args to.
func promptArgReads(t *testing.T) map[string][]string {
	t.Helper()
	direct, passes := map[string][]string{}, map[string][]string{}
	for _, file := range []string{"prompts.go", "agentprompts.go"} {
		f, err := parser.ParseFile(token.NewFileSet(), file, nil, 0)
		if err != nil {
			t.Fatal(err)
		}
		for _, d := range f.Decls {
			fd, ok := d.(*ast.FuncDecl)
			if !ok || fd.Body == nil {
				continue
			}
			name := fd.Name.Name
			ast.Inspect(fd.Body, func(n ast.Node) bool {
				switch x := n.(type) {
				case *ast.IndexExpr:
					if id, ok := x.X.(*ast.Ident); ok && id.Name == "args" {
						if s, ok := strLit(x.Index); ok {
							direct[name] = append(direct[name], s)
						}
					}
				case *ast.CallExpr:
					fun, ok := x.Fun.(*ast.Ident)
					if !ok || len(x.Args) == 0 {
						break
					}
					if id, ok := x.Args[0].(*ast.Ident); !ok || id.Name != "args" {
						break
					}
					if fun.Name == "arg" && len(x.Args) == 2 {
						if s, ok := strLit(x.Args[1]); ok {
							direct[name] = append(direct[name], s)
						}
					} else {
						passes[name] = append(passes[name], fun.Name)
					}
				}
				return true
			})
		}
	}
	out := map[string][]string{}
	var walk func(name string, seen map[string]bool) []string
	walk = func(name string, seen map[string]bool) []string {
		if seen[name] {
			return nil
		}
		seen[name] = true
		got := slices.Clone(direct[name])
		for _, callee := range passes[name] {
			got = append(got, walk(callee, seen)...)
		}
		return got
	}
	for name := range direct {
		out[name] = walk(name, map[string]bool{})
	}
	for name := range passes {
		out[name] = walk(name, map[string]bool{})
	}
	return out
}

// strLit is e's value when it is a string literal.
func strLit(e ast.Expr) (string, bool) {
	b, ok := e.(*ast.BasicLit)
	if !ok || b.Kind != token.STRING {
		return "", false
	}
	s, err := strconv.Unquote(b.Value)
	return s, err == nil
}
