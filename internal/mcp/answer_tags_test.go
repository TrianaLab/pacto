package mcp

import (
	"reflect"
	"strings"
	"testing"
	"unicode"

	"github.com/trianalab/pacto/v5/pkg/block"
	"github.com/trianalab/pacto/v5/pkg/publish"
	"github.com/trianalab/pacto/v5/pkg/tasks"
)

// camelFields walks t and reports every exported field an answer would
// name by its Go name or another capitalised key.
func camelFields(t reflect.Type, path string, seen map[reflect.Type]bool, bad *[]string) {
	for t.Kind() == reflect.Pointer || t.Kind() == reflect.Slice || t.Kind() == reflect.Map {
		t = t.Elem()
	}
	if t.Kind() != reflect.Struct || seen[t] || t.PkgPath() == "time" {
		return
	}
	seen[t] = true
	for i := range t.NumField() {
		f := t.Field(i)
		if !f.IsExported() {
			continue
		}
		name, _, _ := strings.Cut(f.Tag.Get("json"), ",")
		if name == "-" {
			continue
		}
		if f.Anonymous && name == "" {
			camelFields(f.Type, path, seen, bad)
			continue
		}
		if name == "" || unicode.IsUpper(rune(name[0])) {
			*bad = append(*bad, path+"."+f.Name)
		}
		camelFields(f.Type, path+"."+f.Name, seen, bad)
	}
}

// TestBlockAnswersNameFieldsInCamelCase (unified audit V23): every field a
// block tool answers is named in camelCase by its JSON tag, never by its
// Go name, so an agent reads the same keys the CLI's -o json prints.
func TestBlockAnswersNameFieldsInCamelCase(t *testing.T) {
	for _, v := range []any{block.Report{}, block.Requirement{}, block.Call{}, tasks.Task{}, block.Note{}, draftSummary{}, publish.Result{}, publish.Plan{}} {
		var bad []string
		camelFields(reflect.TypeOf(v), reflect.TypeOf(v).Name(), map[reflect.Type]bool{}, &bad)
		if len(bad) > 0 {
			t.Errorf("fields answered by their Go name: %v", bad)
		}
	}
}
