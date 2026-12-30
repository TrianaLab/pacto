package contract

import (
	"io/fs"
	"reflect"
	"strings"
	"testing"
	"testing/fstest"
)

func TestBundleRaw(t *testing.T) {
	tests := []struct {
		name    string
		bundle  Bundle
		want    string
		wantErr bool
	}{
		{
			name:   "prefers RawYAML",
			bundle: Bundle{RawYAML: []byte("from-raw"), FS: fstest.MapFS{"pacto.yaml": {Data: []byte("from-fs")}}},
			want:   "from-raw",
		},
		{
			name:   "falls back to the filesystem",
			bundle: Bundle{FS: fstest.MapFS{"pacto.yaml": {Data: []byte("from-fs")}}},
			want:   "from-fs",
		},
		{
			name:    "empty RawYAML with no filesystem is an error",
			bundle:  Bundle{},
			wantErr: true,
		},
		{
			name:    "missing document in the filesystem is an error",
			bundle:  Bundle{FS: fstest.MapFS{}},
			wantErr: true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := tt.bundle.Raw()
			if tt.wantErr {
				if err == nil {
					t.Fatalf("Raw() error = nil, want an error")
				}
				return
			}
			if err != nil {
				t.Fatalf("Raw() error = %v", err)
			}
			if string(got) != tt.want {
				t.Errorf("Raw() = %q, want %q", got, tt.want)
			}
		})
	}
}

func TestWalkDocs(t *testing.T) {
	fsys := fstest.MapFS{
		"docs/b.md":      {Data: []byte("b")},
		"docs/a.MD":      {Data: []byte("a")},
		"docs/sub/c.md":  {Data: []byte("c")},
		"docs/notes.txt": {Data: []byte("x")},
		"README.md":      {Data: []byte("r")},
		"docs/sub/d.md":  {Data: []byte("d")},
	}
	var all []string
	WalkDocs(fsys, func(p string) bool { all = append(all, p); return true })
	if strings.Join(all, ",") != "docs/a.MD,docs/b.md,docs/sub/c.md,docs/sub/d.md" {
		t.Errorf("walked %v", all)
	}
	var first []string
	WalkDocs(fsys, func(p string) bool { first = append(first, p); return len(first) < 2 })
	if len(first) != 2 {
		t.Errorf("stop after false: walked %v", first)
	}
	WalkDocs(nil, func(string) bool { t.Error("nil FS has no docs"); return true })
	WalkDocs(fstest.MapFS{}, func(string) bool { t.Error("no docs/ has no docs"); return true })
}

func TestBundleCompleteRecordsImplicitVersion(t *testing.T) {
	b := &Bundle{Contract: &Contract{}, FS: fstest.MapFS{"chart/Chart.yaml": {Data: []byte("apiVersion: v2\nname: payments\n")}}}
	b.Complete("dir")
	want := []Inferred{
		{Field: "pactoVersion", Value: Current(), Source: "this CLI"},
		{Field: "service.name", Value: "payments", Source: "chart/Chart.yaml:2"},
	}
	if !reflect.DeepEqual(b.Inferred, want) || b.Contract.Service.Name != "payments" {
		t.Fatalf("got %+v", b.Inferred)
	}
	if inf, ok := b.NameInferred(); !ok || inf.Value != "payments" {
		t.Fatalf("NameInferred = %+v, %v", inf, ok)
	}
	// A directory with no usable name leaves the name empty.
	b = &Bundle{Contract: &Contract{}, RawYAML: []byte("pactoVersion: \"2.5\"\n")}
	b.Complete("!!")
	if len(b.Inferred) != 0 || b.Contract.Service.Name != "" {
		t.Fatalf("got %+v", b.Inferred)
	}
}

func TestBundleCompleteKeepsDeclaredName(t *testing.T) {
	b := &Bundle{Contract: &Contract{Service: Service{Name: "declared"}}, RawYAML: []byte("pactoVersion: \"2.5\"\nservice: {name: declared}\n")}
	b.Complete("dir")
	if len(b.Inferred) != 0 || b.Contract.Service.Name != "declared" {
		t.Fatalf("got %+v", b.Inferred)
	}
	if _, ok := b.NameInferred(); ok {
		t.Fatal("a declared name is not inferred")
	}
}

// TestWithDocument: an unpublished edit reads its own pacto.yaml over the
// bundle's other files, keeps the bundle's service name when it names none,
// and refuses a document that does not parse.
func TestWithDocument(t *testing.T) {
	b := &Bundle{Contract: &Contract{Service: Service{Name: "orders"}}, FS: fstest.MapFS{"pacto.yaml": {Data: []byte("old")}, "interfaces/api.yaml": {Data: []byte("openapi")}}}
	doc := []byte("pactoVersion: \"2.0\"\nservice:\n  version: 2.0.0\n")
	got, err := WithDocument(b, doc)
	if err != nil {
		t.Fatal(err)
	}
	if got.Contract.Service.Name != "orders" || got.Contract.Service.Version != "2.0.0" {
		t.Errorf("service = %+v", got.Contract.Service)
	}
	if raw, _ := fs.ReadFile(got.FS, "pacto.yaml"); string(raw) != string(doc) {
		t.Errorf("pacto.yaml = %q", raw)
	}
	if api, _ := fs.ReadFile(got.FS, "interfaces/api.yaml"); string(api) != "openapi" {
		t.Errorf("the bundle's other files are lost: %q", api)
	}
	if _, err := WithDocument(&Bundle{}, []byte("service: [")); err == nil {
		t.Error("a document that does not parse was read")
	}
	if e, err := WithDocument(&Bundle{}, doc); err != nil || e.FS == nil {
		t.Errorf("a bundle with no files: %v %v", e, err)
	}
}
