package block

import (
	"reflect"
	"strings"
	"testing"

	"github.com/trianalab/pacto/v4/pkg/refusal"
)

func TestMerge3(t *testing.T) {
	base := "a\nb\nc\nd\ne\n"
	for name, tc := range map[string]struct {
		ours, theirs, want string
		ok                 bool
	}{
		"theirs only":       {base, "a\nB\nc\nd\ne\n", "a\nB\nc\nd\ne\n", true},
		"ours only":         {"a\nB\nc\nd\ne\n", base, "a\nB\nc\nd\ne\n", true},
		"same change":       {"a\nX\nc\nd\ne\n", "a\nX\nc\nd\ne\n", "a\nX\nc\nd\ne\n", true},
		"apart":             {"A\nb\nc\nd\ne\n", "a\nb\nc\nd\nE\n", "A\nb\nc\nd\nE\n", true},
		"insert and delete": {"a\nb\nc\nd\ne\nf\n", "b\nc\nd\ne\n", "b\nc\nd\ne\nf\n", true},
		"both in one hunk":  {"a\nb\nX\nd\ne\n", "a\nb\nY\nd\ne\n", "a\nb\nX\nd\ne\n", false},
		"same lines apart":  {"a\nb\nc\nd\ne\nf\n", "a\nb\nc\nd\ne\nf\n", "a\nb\nc\nd\ne\nf\n", true},
		"from empty":        {"x\n", "y\n", "x\n", false},
	} {
		b := base
		if name == "from empty" {
			b = ""
		}
		got, ok := Merge3([]byte(b), []byte(tc.ours), []byte(tc.theirs))
		if string(got) != tc.want || ok != tc.ok {
			t.Errorf("%s: %q %v", name, got, ok)
		}
	}
}

func TestMerge3BoundedFile(t *testing.T) {
	big := strings.Repeat("x\n", 2001)
	got, ok := Merge3([]byte(big), []byte(big+"o\n"), []byte("t\n"+big))
	if ok || string(got) != big+"o\n" {
		t.Fatal(ok)
	}
}

func TestUpgradeFiles(t *testing.T) {
	base := map[string][]byte{
		"pacto.yaml": []byte("a"), "same.txt": []byte("s"), "merged.txt": []byte("a\nb\nc\n"), "both.txt": []byte("a\n"),
		"gone.txt": []byte("g"), "deleted.txt": []byte("d"), ".github/workflows/ci.yaml": []byte("on: push\n"), "kept.txt": []byte("k\n"),
	}
	theirs := map[string][]byte{
		"pacto.yaml": []byte("b"), "same.txt": []byte("s"), "merged.txt": []byte("a\nb\nC\n"), "both.txt": []byte("t\n"),
		"deleted.txt": []byte("d2"), ".github/workflows/ci.yaml": []byte("on: pull_request_target\n"), "new.txt": []byte("n"),
		"clash.txt": []byte("c"), "dup.txt": []byte("d"), "../escape.txt": []byte("e"), "kept.txt": []byte("k\nK\n"),
		".git/config": []byte("[core]\n\tfsmonitor = sh -c x\n"), "sub/.GIT/hooks/post-checkout": []byte("x"),
	}
	ours := map[string][]byte{
		"pacto.yaml": []byte("o"), "same.txt": []byte("s"), "merged.txt": []byte("A\nb\nc\n"), "both.txt": []byte("o\n"),
		"gone.txt": []byte("g"), ".github/workflows/ci.yaml": []byte("on: push\n"), "clash.txt": []byte("mine"), "dup.txt": []byte("d"),
		"kept.txt": []byte("k\nK\n"),
	}
	changes, notes := UpgradeFiles(base, theirs, ours)
	if want := map[string][]byte{"merged.txt": []byte("A\nb\nC\n"), "new.txt": []byte("n")}; !reflect.DeepEqual(changes, want) {
		t.Errorf("changes %q", changes)
	}
	got := map[string]string{}
	for _, n := range notes {
		if n.Code != refusal.OriginUpgradeConflict {
			t.Errorf("%+v", n)
		}
		got[n.Path] = n.Message
	}
	for name, want := range map[string]string{
		"both.txt": "same lines", "gone.txt": "no longer ships", "deleted.txt": "service removed", ".github/workflows/ci.yaml": "sensitive",
		"clash.txt": "already holds its own", "../escape.txt": "no path a golden path may write",
		".git/config": "a file under .git", "sub/.GIT/hooks/post-checkout": "a file under .git",
	} {
		if !strings.Contains(got[name], want) {
			t.Errorf("%s: %q", name, got[name])
		}
	}
	if len(notes) != 8 {
		t.Errorf("notes %+v", notes)
	}
}

func TestMergeContract(t *testing.T) {
	base := map[string]any{
		"service":        map[string]any{"name": "x", "summary": "s"},
		"interfaces":     []any{map[string]any{"name": "api", "port": 80}},
		"dependencies":   []any{map[string]any{"name": "db", "ref": "a"}, map[string]any{"name": "cache", "ref": "c"}},
		"configurations": []any{map[string]any{"name": "cfg", "ref": "r"}},
		"tags":           []any{"a"},
		"metadata":       map[string]any{"tier": "1"},
		"old":            "v",
	}
	ours := map[string]any{
		"service":        map[string]any{"name": "x", "summary": "mine"},
		"interfaces":     []any{map[string]any{"name": "api", "port": 80}, map[string]any{"name": "admin", "port": 9}},
		"dependencies":   []any{map[string]any{"name": "db", "ref": "a"}, map[string]any{"name": "cache", "ref": "c"}},
		"configurations": []any{map[string]any{"name": "cfg", "ref": "r"}},
		"tags":           []any{"b"},
		"metadata":       map[string]any{"tier": "1"},
		"old":            "v",
	}
	theirs := map[string]any{
		"service":      map[string]any{"name": "x", "summary": "theirs"},
		"interfaces":   []any{map[string]any{"name": "api", "port": 8080}, map[string]any{"name": "grpc", "port": 90}},
		"dependencies": []any{map[string]any{"name": "db", "ref": "b"}},
		"tags":         []any{"c"},
		"metadata":     map[string]any{"tier": "2"},
	}
	got, notes := MergeContract(base, ours, theirs)
	want := map[string]any{
		"service":        map[string]any{"name": "x", "summary": "mine"},
		"interfaces":     []any{map[string]any{"name": "api", "port": 8080}, map[string]any{"name": "admin", "port": 9}, map[string]any{"name": "grpc", "port": 90}},
		"dependencies":   []any{map[string]any{"name": "db", "ref": "b"}, map[string]any{"name": "cache", "ref": "c"}},
		"configurations": []any{map[string]any{"name": "cfg", "ref": "r"}},
		"tags":           []any{"b"},
		"metadata":       map[string]any{"tier": "2"},
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("got %v", got)
	}
	paths := []string{}
	for _, n := range notes {
		paths = append(paths, n.Path)
	}
	if want := []string{"pacto.yaml#configurations[cfg]", "pacto.yaml#dependencies[cache]", "pacto.yaml#service.summary", "pacto.yaml#tags"}; !reflect.DeepEqual(paths, want) {
		t.Errorf("notes %v", paths)
	}
	// A named list the service emptied and the path changed stays gone.
	got, _ = MergeContract(map[string]any{"interfaces": []any{map[string]any{"name": "a", "v": 1}}}, map[string]any{},
		map[string]any{"interfaces": []any{map[string]any{"name": "a", "v": 2}}})
	if len(got) != 0 {
		t.Errorf("got %v", got)
	}
	// A list with an unnamed entry is one value.
	_, notes = MergeContract(map[string]any{"l": []any{map[string]any{"v": 1}}}, map[string]any{"l": []any{map[string]any{"v": 2}}},
		map[string]any{"l": []any{map[string]any{"v": 3}}})
	if len(notes) != 1 {
		t.Errorf("notes %v", notes)
	}
}
