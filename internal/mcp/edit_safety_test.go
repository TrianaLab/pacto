package mcp

import (
	"bytes"
	"context"
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/trianalab/pacto/v5/internal/testutil"
	"github.com/trianalab/pacto/v5/pkg/refusal"
	"github.com/trianalab/pacto/v5/pkg/tasks"
)

// commentedContract is testutil's valid contract with a head, line and foot
// comment.
func commentedContract(t *testing.T) (dir string, raw []byte) {
	t.Helper()
	dir = testutil.WriteTestBundle(t)
	raw = []byte("# owned by the payments team\n" + strings.Replace(string(testutil.ValidPactoYAML()), "  name: test-svc\n", "  name: test-svc # do not rename\n", 1) + "# end of contract\n")
	if err := os.WriteFile(filepath.Join(dir, "pacto.yaml"), raw, 0o644); err != nil {
		t.Fatal(err)
	}
	return dir, raw
}

// TestNoOpEditWritesNothing (B13): an edit that changes nothing leaves the
// file's bytes and mtime as they were and answers changes [] unwritten.
func TestNoOpEditWritesNothing(t *testing.T) {
	dir, raw := commentedContract(t)
	path := filepath.Join(dir, "pacto.yaml")
	old := time.Now().Add(-time.Hour).Truncate(time.Second)
	if err := os.Chtimes(path, old, old); err != nil {
		t.Fatal(err)
	}
	res, err := Edit(context.Background(), nil, EditOptions{}, EditInput{Path: dir})
	if err != nil {
		t.Fatal(err)
	}
	if res.Changes == nil || len(res.Changes) != 0 || res.Written {
		t.Errorf("a no-op edit answers changes %#v written %v", res.Changes, res.Written)
	}
	got, _ := os.ReadFile(path)
	fi, _ := os.Stat(path)
	if !bytes.Equal(got, raw) || !fi.ModTime().Equal(old) {
		t.Errorf("a no-op edit touched the file (mtime %v):\n%s", fi.ModTime(), got)
	}
}

// TestEditKeepsComments (B13): a dependency add keeps every comment the
// edit did not touch byte for byte.
func TestEditKeepsComments(t *testing.T) {
	dir, _ := commentedContract(t)
	res, err := Edit(context.Background(), nil, EditOptions{}, EditInput{Path: dir,
		AddDependencies: []DependencyInput{{Name: "orders", Ref: "oci://ghcr.io/acme/orders", Compatibility: "^1.0.0"}}})
	if err != nil {
		t.Fatal(err)
	}
	got, _ := os.ReadFile(filepath.Join(dir, "pacto.yaml"))
	if !res.Written || !strings.HasPrefix(string(got), "# owned by the payments team\n") ||
		!strings.Contains(string(got), "  name: test-svc # do not rename\n") || !strings.Contains(string(got), "# end of contract\n") ||
		!strings.Contains(string(got), "name: orders") {
		t.Errorf("written %v, the edit lost a comment:\n%s", res.Written, got)
	}
}

// TestAddAndRemoveShareOneKey (B13): every add_X list of pacto_edit has a
// remove_X list of names, every add entry is keyed by name, and an add then
// a remove of the same name leaves the contract as it was.
func TestAddAndRemoveShareOneKey(t *testing.T) {
	typ := reflect.TypeFor[EditInput]()
	keys := map[string]reflect.Type{}
	for i := range typ.NumField() {
		f := typ.Field(i)
		keys[strings.Split(f.Tag.Get("json"), ",")[0]] = f.Type
	}
	props := map[string]bool{}
	for k := range inputProps(editTool()) {
		props[k] = true
	}
	for key, ft := range keys {
		x, ok := strings.CutPrefix(key, "add_")
		if !ok {
			continue
		}
		rt, ok := keys["remove_"+x]
		if !ok || rt != reflect.TypeFor[[]string]() {
			t.Errorf("%s has no remove_%s []string", key, x)
		}
		if !props[key] || !props["remove_"+x] {
			t.Errorf("pacto_edit lists %s %v and remove_%s %v", key, props[key], x, props["remove_"+x])
		}
		if ft.Kind() != reflect.Slice || ft.Elem().Kind() != reflect.Struct {
			t.Errorf("%s is no list of entries", key)
			continue
		}
		if f, ok := ft.Elem().FieldByName("Name"); !ok || strings.Split(f.Tag.Get("json"), ",")[0] != "name" {
			t.Errorf("%s entries are not keyed by name", key)
		}
	}

	dir, raw := commentedContract(t)
	if _, err := Edit(context.Background(), nil, EditOptions{}, EditInput{Path: dir,
		AddDependencies: []DependencyInput{{Name: "orders", Ref: "oci://ghcr.io/acme/orders", Compatibility: "^1.0.0"}},
		AddPolicyRefs:   []PolicyRefInput{{Name: "baseline", Ref: "oci://ghcr.io/acme/policy"}}}); err != nil {
		t.Fatal(err)
	}
	if _, err := Edit(context.Background(), nil, EditOptions{}, EditInput{Path: dir, RemoveDeps: []string{"orders"}, RemovePolicyRefs: []string{"baseline"}}); err != nil {
		t.Fatal(err)
	}
	if got, _ := os.ReadFile(filepath.Join(dir, "pacto.yaml")); !bytes.Equal(got, raw) {
		t.Errorf("an add then a remove of the same names is no no-op:\n%s", got)
	}
}

// TestDuplicateDependencyNextSucceeds (B13, AX-04): adding a dependency the
// contract already declares is refused at the added entry with no renamed
// duplicate suggested, and its MCP next step, the one call that replaces
// the entry, replayed through the server, succeeds and changes it.
func TestDuplicateDependencyNextSucceeds(t *testing.T) {
	dir, _ := commentedContract(t)
	add := func(compat string) error {
		_, err := Edit(context.Background(), nil, EditOptions{}, EditInput{Path: dir,
			AddDependencies: []DependencyInput{{Name: "orders", Ref: "oci://ghcr.io/acme/orders", Compatibility: compat}}})
		return err
	}
	if err := add("^1.0.0"); err != nil {
		t.Fatal(err)
	}
	r, ok := refusal.As(add("^2.0.0"))
	if !ok || r.Code != refusal.ArgumentInvalid || r.Path != "add_dependencies[0].name" || r.Closest != "" {
		t.Fatalf("%+v", r)
	}
	calls, err := tasks.ParseCall(r.MCP)
	if err != nil || len(calls) != 1 || calls[0].Tool != "pacto_edit" {
		t.Fatalf("next %q: %v %v", r.MCP, calls, err)
	}
	res := callTool(t, calls[0].Tool, calls[0].Args)
	if res.IsError {
		t.Fatalf("replaying %q: %v", r.MCP, res.Content)
	}
	got, _ := os.ReadFile(filepath.Join(dir, "pacto.yaml"))
	if strings.Count(string(got), "name: orders") != 1 || !strings.Contains(string(got), "^2.0.0") || !strings.Contains(string(got), "# do not rename") {
		t.Errorf("the replayed next step:\n%s", got)
	}
}

// TestRevisionEditNextIsTheServicePlan: on a published revision, the
// pacto_edit next step becomes the pacto_block_plan call that makes the same
// edit, its arguments typed and the stage folder gone.
func TestRevisionEditNextIsTheServicePlan(t *testing.T) {
	err := refusal.New(refusal.ArgumentInvalid, "add_dependencies[0].name", "x").
		WithMCP(refusal.MCPCall("pacto_edit", map[string]string{"path": "/tmp/stage", "remove_dependencies": `["orders"]`, "add_dependencies": `[{"name":"orders"}]`}))
	r, _ := refusal.As(asServicePlan(err))
	calls, perr := tasks.ParseCall(r.MCP)
	if perr != nil || len(calls) != 1 || calls[0].Tool != "pacto_block_plan" || strings.Contains(r.MCP, "/tmp/stage") {
		t.Fatalf("%q %v", r.MCP, perr)
	}
	edit, _ := calls[0].Args["edit"].(map[string]any)
	if !reflect.DeepEqual(edit["remove_dependencies"], []any{"orders"}) {
		t.Errorf("%#v", edit)
	}
	plain := errors.New("x")
	if asServicePlan(plain) != plain {
		t.Error("a plain error")
	}
}
