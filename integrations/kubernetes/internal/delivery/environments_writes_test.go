/*
Copyright 2026 TrianaLab.

Licensed under the MIT License.
See LICENSE file in the project root for full license text.
*/

package delivery

import (
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"maps"
	"os"
	"regexp"
	"slices"
	"strings"
	"sync"
	"testing"

	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/client/interceptor"
)

// envWritesGolden (452-R1, operator-13) pins every write each environment fixture's client sent, by test: verb,
// kind and namespace/name, sorted (a pass reads the index in no fixed order, so which pass writes may vary). Bodies and the hex in generated names are left out: the fixtures sign
// with keys made per process, so they differ between runs. Splitting EnvironmentReconciler into collaborators must leave
// it byte for byte as it is. PACTO_UPDATE_GOLDEN=1 rewrites it; it is compared only on a full package run.
const envWritesGolden = "testdata/environment-writes.json"

// generatedHex is the digest suffix of a generated name, as in <stage>-adopt-<hex>.
var generatedHex = regexp.MustCompile(`-[0-9a-f]{8,}`)

var envWrites = struct {
	sync.Mutex
	byTest map[string][]string
}{byTest: map[string][]string{}}

// logEnvWrites wraps every write of funcs so each is recorded under t's name before it runs.
func logEnvWrites(t *testing.T, funcs *interceptor.Funcs) {
	rec := func(verb string, o client.Object) {
		kind := o.GetObjectKind().GroupVersionKind().Kind
		if kind == "" {
			kind = fmt.Sprintf("%T", o)
		}
		name := generatedHex.ReplaceAllString(o.GetName(), "-<hex>")
		envWrites.Lock()
		defer envWrites.Unlock()
		envWrites.byTest[t.Name()] = append(envWrites.byTest[t.Name()],
			fmt.Sprintf("%s %s %s/%s", verb, kind, o.GetNamespace(), name))
	}
	create, patch, update, del := funcs.Create, funcs.Patch, funcs.Update, funcs.Delete
	subUpdate, subPatch := funcs.SubResourceUpdate, funcs.SubResourcePatch
	funcs.Create = func(ctx context.Context, c client.WithWatch, o client.Object, opts ...client.CreateOption) error {
		rec("create", o)
		if create != nil {
			return create(ctx, c, o, opts...)
		}
		return c.Create(ctx, o, opts...)
	}
	funcs.Patch = func(ctx context.Context, c client.WithWatch, o client.Object, p client.Patch, opts ...client.PatchOption) error {
		rec("patch:"+string(p.Type()), o)
		if patch != nil {
			return patch(ctx, c, o, p, opts...)
		}
		return c.Patch(ctx, o, p, opts...)
	}
	funcs.Update = func(ctx context.Context, c client.WithWatch, o client.Object, opts ...client.UpdateOption) error {
		rec("update", o)
		if update != nil {
			return update(ctx, c, o, opts...)
		}
		return c.Update(ctx, o, opts...)
	}
	funcs.Delete = func(ctx context.Context, c client.WithWatch, o client.Object, opts ...client.DeleteOption) error {
		rec("delete", o)
		if del != nil {
			return del(ctx, c, o, opts...)
		}
		return c.Delete(ctx, o, opts...)
	}
	funcs.SubResourceUpdate = func(ctx context.Context, c client.Client, sub string, o client.Object,
		opts ...client.SubResourceUpdateOption) error {
		rec("update "+sub, o)
		if subUpdate != nil {
			return subUpdate(ctx, c, sub, o, opts...)
		}
		return c.SubResource(sub).Update(ctx, o, opts...)
	}
	funcs.SubResourcePatch = func(ctx context.Context, c client.Client, sub string, o client.Object, p client.Patch,
		opts ...client.SubResourcePatchOption) error {
		rec("patch "+sub, o)
		if subPatch != nil {
			return subPatch(ctx, c, sub, o, p, opts...)
		}
		return c.SubResource(sub).Patch(ctx, o, p, opts...)
	}
}

func TestMain(m *testing.M) {
	flag.Parse()
	code := m.Run()
	full := flag.Lookup("test.run").Value.String() == "" && flag.Lookup("test.skip").Value.String() == ""
	if code == 0 && full {
		code = assertEnvWrites()
	}
	os.Exit(code)
}

// assertEnvWrites compares the recorded writes with envWritesGolden, rewriting it under PACTO_UPDATE_GOLDEN=1.
func assertEnvWrites() int {
	for _, w := range envWrites.byTest {
		slices.Sort(w)
	}
	got, err := json.MarshalIndent(envWrites.byTest, "", "  ")
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		return 1
	}
	got = append(got, '\n')
	if os.Getenv("PACTO_UPDATE_GOLDEN") == "1" {
		if err := os.WriteFile(envWritesGolden, got, 0o600); err != nil {
			fmt.Fprintln(os.Stderr, err)
			return 1
		}
	}
	want, err := os.ReadFile(envWritesGolden)
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		return 1
	}
	if string(want) != string(got) {
		fmt.Fprint(os.Stderr, envWritesDrift(want, envWrites.byTest))
		_ = os.WriteFile(envWritesGolden+".got", got, 0o600)
		return 1
	}
	return 0
}

// envWritesDriftLines caps the diff lines shown per test, so a wide drift still names every test.
const envWritesDriftLines = 10

// envWritesDrift names each test whose writes differ from the golden want, with the writes it lost (-) and gained (+).
// CI shows only stderr, never the .got file, so the message is the whole diagnosis.
func envWritesDrift(want []byte, got map[string][]string) string {
	var b strings.Builder
	fmt.Fprintf(&b, "%s drifted from the environment fixtures' writes (PACTO_UPDATE_GOLDEN=1 rewrites it)\n", envWritesGolden)
	var golden map[string][]string
	if err := json.Unmarshal(want, &golden); err != nil {
		fmt.Fprintf(&b, "  the golden does not parse: %v\n", err)
		return b.String()
	}
	keys := map[string]bool{}
	for k := range golden {
		keys[k] = true
	}
	for k := range got {
		keys[k] = true
	}
	drifted := 0
	for _, k := range slices.Sorted(maps.Keys(keys)) {
		diff := diffSorted(slices.Sorted(slices.Values(golden[k])), slices.Sorted(slices.Values(got[k])))
		if len(diff) == 0 {
			continue
		}
		drifted++
		fmt.Fprintf(&b, "  %s:\n", k)
		for _, line := range diff[:min(len(diff), envWritesDriftLines)] {
			fmt.Fprintf(&b, "    %s\n", line)
		}
		if len(diff) > envWritesDriftLines {
			fmt.Fprintf(&b, "    ... %d more\n", len(diff)-envWritesDriftLines)
		}
	}
	if drifted == 0 {
		b.WriteString("  every test wrote the same; only the file's bytes differ\n")
	}
	return b.String()
}

// diffSorted lists the lines of the sorted want missing from the sorted got ("- ") and the extra ones ("+ ").
func diffSorted(want, got []string) []string {
	var diff []string
	for i, j := 0, 0; i < len(want) || j < len(got); {
		switch {
		case j == len(got) || (i < len(want) && want[i] < got[j]):
			diff = append(diff, "- "+want[i])
			i++
		case i == len(want) || got[j] < want[i]:
			diff = append(diff, "+ "+got[j])
			j++
		default:
			i, j = i+1, j+1
		}
	}
	return diff
}

func TestEnvWritesDriftNamesTheDriftedTest(t *testing.T) {
	want := []byte(`{"TestA": ["create Stage ns/a", "patch:merge Stage ns/a"], "TestB": ["create Stage ns/b"], "TestGone": ["delete X ns/x"]}`)
	got := map[string][]string{
		"TestA":   {"patch:merge Stage ns/a", "create Stage ns/a"},
		"TestB":   {"create Stage ns/b", "update status Stage ns/b"},
		"TestNew": {"create Y ns/y"},
	}
	msg := envWritesDrift(want, got)
	wantMsg := envWritesGolden + " drifted from the environment fixtures' writes (PACTO_UPDATE_GOLDEN=1 rewrites it)\n" +
		"  TestB:\n    + update status Stage ns/b\n" +
		"  TestGone:\n    - delete X ns/x\n" +
		"  TestNew:\n    + create Y ns/y\n"
	if msg != wantMsg {
		t.Fatalf("got:\n%s\nwant:\n%s", msg, wantMsg)
	}

	many := make([]string, 0, envWritesDriftLines+2)
	for i := range envWritesDriftLines + 2 {
		many = append(many, fmt.Sprintf("create Stage ns/s%02d", i))
	}
	if msg := envWritesDrift([]byte(`{}`), map[string][]string{"TestWide": many}); !strings.Contains(msg, "    ... 2 more\n") ||
		strings.Count(msg, "    + ") != envWritesDriftLines {
		t.Fatalf("a wide drift is not capped:\n%s", msg)
	}
	if msg := envWritesDrift([]byte(`{"TestA": ["a"]}`), map[string][]string{"TestA": {"a"}}); !strings.Contains(msg, "only the file's bytes differ") {
		t.Fatalf("a byte-only drift is not said:\n%s", msg)
	}
	if msg := envWritesDrift([]byte(`{`), nil); !strings.Contains(msg, "the golden does not parse") {
		t.Fatalf("an unparsable golden is not said:\n%s", msg)
	}
}
