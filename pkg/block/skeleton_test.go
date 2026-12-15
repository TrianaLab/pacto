package block

import (
	"strings"
	"testing"

	"github.com/trianalab/pacto/v5/pkg/contract"
	"github.com/trianalab/pacto/v5/pkg/refusal"
)

// TestPickSkeleton (27o, DM-08): --language picks one of the skeletons a
// golden path offers; the only one is the default; none offered takes no
// language; an id not offered, or none among several, lists the ids.
func TestPickSkeleton(t *testing.T) {
	two := []contract.TemplateSkeleton{{ID: "go", Ref: "skeletons/go"}, {ID: "python", Ref: "skeletons/python"}}
	if s, err := PickSkeleton(two, "python"); err != nil || s.ID != "python" {
		t.Fatal(s, err)
	}
	if s, err := PickSkeleton(two[:1], ""); err != nil || s.ID != "go" {
		t.Fatal(s, err)
	}
	if s, err := PickSkeleton(nil, ""); err != nil || s != nil {
		t.Fatal(s, err)
	}
	for id, want := range map[string]string{"": "pick one with --language (go, python)", "rust": "no skeleton rust: pick one of go, python"} {
		if _, err := PickSkeleton(two, id); codeOf(err) != refusal.ArgumentInvalid || !strings.Contains(err.Error(), want) {
			t.Errorf("%q: %v", id, err)
		}
	}
	if _, err := PickSkeleton(nil, "go"); codeOf(err) != refusal.ArgumentInvalid || !strings.Contains(err.Error(), "drop --language") {
		t.Fatal(err)
	}
}

// TestApplySkeleton: the chosen skeleton's files land at the service root,
// every skeleton folder is left out, a file the path also writes is
// refused, an empty skeleton folder is refused, an unpinned reference is
// refused and an external skeleton is read from the folder it was fetched
// to.
func TestApplySkeleton(t *testing.T) {
	files := map[string][]byte{"pacto.yaml": []byte("p"), "skeletons/go/main.go": []byte("go"), "skeletons/go/cmd/x.go": []byte("x"), "skeletons/python/app.py": []byte("py")}
	out, err := ApplySkeleton(files, &contract.TemplateSkeleton{ID: "go", Ref: "skeletons/go"})
	if err != nil || len(out) != 3 || string(out["main.go"]) != "go" || string(out["cmd/x.go"]) != "x" || out["app.py"] != nil {
		t.Fatal(out, err)
	}
	if out, err := ApplySkeleton(files, nil); err != nil || len(out) != 1 {
		t.Fatal(out, err)
	}
	files["main.go"] = []byte("path")
	if _, err := ApplySkeleton(files, &contract.TemplateSkeleton{ID: "go", Ref: "skeletons/go"}); err == nil || !strings.Contains(err.Error(), "also writes") {
		t.Fatal(err)
	}
	if _, err := ApplySkeleton(files, &contract.TemplateSkeleton{ID: "java", Ref: "skeletons/java"}); err == nil || !strings.Contains(err.Error(), "holds no file") {
		t.Fatal(err)
	}
	if _, err := ApplySkeleton(files, &contract.TemplateSkeleton{ID: "node", Ref: "oci://reg.io/s/node:1.0.0"}); codeOf(err) != refusal.ArgumentInvalid {
		t.Fatal(err)
	}
	fetched := map[string][]byte{"pacto.yaml": []byte("p"), "skeletons/node/index.ts": []byte("ts")}
	if out, err := ApplySkeleton(fetched, &contract.TemplateSkeleton{ID: "node", Ref: "oci://reg.io/s/node@sha256:" + strings.Repeat("a", 64)}); err != nil || string(out["index.ts"]) != "ts" {
		t.Fatal(out, err)
	}
}

// TestExternalSkeleton (27o): an oci:// reference pinned by digest and an
// https:// git repository pinned by a full commit are external skeletons;
// a tag, a branch, a short commit or a bundle folder are not.
func TestExternalSkeleton(t *testing.T) {
	digest, commit := "sha256:"+strings.Repeat("b", 64), strings.Repeat("c", 40)
	for ref, want := range map[string][3]string{
		"oci://ghcr.io/acme/skel/go@" + digest:          {SkeletonOCI, "ghcr.io/acme/skel/go", digest},
		"https://github.com/acme/skel-go.git#" + commit: {SkeletonGit, "https://github.com/acme/skel-go.git", commit},
	} {
		kind, loc, pin, ok := ExternalSkeleton(ref)
		if !ok || [3]string{kind, loc, pin} != want {
			t.Errorf("%s: %s %s %s %v", ref, kind, loc, pin, ok)
		}
	}
	for _, ref := range []string{"skeletons/go", "oci://ghcr.io/acme/skel/go:1.0.0", "https://github.com/acme/skel#main", "https://github.com/acme/skel#abc123", "http://github.com/acme/skel#" + commit} {
		if _, _, _, ok := ExternalSkeleton(ref); ok {
			t.Errorf("%s: external", ref)
		}
	}
}
