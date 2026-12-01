package block

import (
	"strings"
	"testing"

	"github.com/trianalab/pacto/v4/pkg/contract"
	"github.com/trianalab/pacto/v4/pkg/refusal"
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
// refused, an empty skeleton folder is refused and a skeleton the bundle
// does not ship is not fetched.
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
	if _, err := ApplySkeleton(files, &contract.TemplateSkeleton{ID: "node", Ref: "oci://reg.io/s/node@sha256:" + strings.Repeat("a", 64)}); codeOf(err) != refusal.ArgumentInvalid {
		t.Fatal(err)
	}
}
