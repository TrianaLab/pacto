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
	"os"
	"regexp"
	"slices"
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
	if err != nil || string(want) != string(got) {
		fmt.Fprintf(os.Stderr, "%s drifted from the environment fixtures' writes (PACTO_UPDATE_GOLDEN=1 rewrites it): %v\n",
			envWritesGolden, err)
		_ = os.WriteFile(envWritesGolden+".got", got, 0o600)
		return 1
	}
	return 0
}
