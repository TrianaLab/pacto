package infrainventory

import (
	"context"
	"encoding/json"
	"errors"
	"slices"
	"strconv"
	"strings"
	"testing"
)

// fake answers kubectl by its joined arguments; an argument line it does not
// hold fails the test.
func fake(t *testing.T, answers map[string]string, errs map[string]error) Kubectl {
	t.Helper()
	return func(_ context.Context, args ...string) ([]byte, error) {
		line := strings.Join(args, " ")
		if err, ok := errs[line]; ok {
			return nil, err
		}
		out, ok := answers[line]
		if !ok {
			t.Fatalf("unexpected kubectl %s", line)
		}
		return []byte(out), nil
	}
}

// apiResources is kubectl api-resources -o wide on a Crossplane v2 cluster
// with no provider: composites only, no claim category.
const apiResources = `NAME            SHORTNAMES   APIVERSION                            NAMESPACED   KIND           VERBS                                                        CATEGORIES
pods            po           v1                                    true         Pod            create,delete,deletecollection,get,list,patch,update,watch   all
deployments     deploy       apps/v1                               true         Deployment     create,delete,deletecollection,get,list,patch,update,watch   all
postgresqls                  catalog.pacto.trianalab.io/v1         true         PostgreSQL     delete,deletecollection,get,list,patch,create,update,watch   crossplane,composite
buckets                      catalog.pacto.trianalab.io/v1         true         Bucket         delete,deletecollection,get,list,patch,create,update,watch   crossplane,composite
objects                      kubernetes.crossplane.io/v1alpha2     false        Object         delete,deletecollection,get,list,patch,create,update,watch   crossplane,managed,kubernetes
`

const xrList = "get postgresqls.catalog.pacto.trianalab.io,buckets.catalog.pacto.trianalab.io,objects.kubernetes.crossplane.io -A -o json"

func xr(name string, generation int, spec, status string) string {
	return `{"apiVersion": "catalog.pacto.trianalab.io/v1", "kind": "PostgreSQL",
	  "metadata": {"name": "` + name + `", "namespace": "team-a", "generation": ` + strconv.Itoa(generation) + `},
	  "spec": ` + spec + `, "status": ` + status + `}`
}

func list(items ...string) string { return `{"items": [` + strings.Join(items, ",") + `]}` }

func snapshot(t *testing.T, items ...string) map[string]string {
	t.Helper()
	kc := fake(t, map[string]string{xrList: list(items...)}, nil)
	inv, err := List(context.Background(), kc, []string{"postgresqls.catalog.pacto.trianalab.io", "buckets.catalog.pacto.trianalab.io", "objects.kubernetes.crossplane.io"})
	if err != nil {
		t.Fatal(err)
	}
	return inv
}

func TestInventoryToleratesNoClaimCategory(t *testing.T) {
	kc := fake(t, map[string]string{"api-resources -o wide": apiResources}, nil)
	kinds, err := Kinds(context.Background(), kc)
	if err != nil {
		t.Fatal(err)
	}
	want := []string{"postgresqls.catalog.pacto.trianalab.io", "buckets.catalog.pacto.trianalab.io", "objects.kubernetes.crossplane.io"}
	if !slices.Equal(kinds, want) {
		t.Fatalf("kinds %v, want %v", kinds, want)
	}
}

func TestInventoryFailsWithNoComposite(t *testing.T) {
	DiscoveryPoll = 0
	calls := 0
	kc := func(_ context.Context, args ...string) ([]byte, error) {
		calls++
		return []byte(strings.Join(strings.Split(apiResources, "\n")[:3], "\n")), nil
	}
	if _, err := Kinds(context.Background(), kc); !errors.Is(err, errNoComposite) {
		t.Fatalf("a cluster that serves no composite kind gave %v, want the no-composite error", err)
	}
	if calls != discoveryTries {
		t.Fatalf("api-resources ran %d times, want the bound %d", calls, discoveryTries)
	}
}

// TestInventoryWaitsForDiscovery: an apiserver that has just restarted
// serves no composite kind for a while; Kinds reads again until it does.
func TestInventoryWaitsForDiscovery(t *testing.T) {
	DiscoveryPoll = 0
	calls := 0
	kc := func(_ context.Context, args ...string) ([]byte, error) {
		calls++
		if calls < 3 {
			return []byte(strings.Join(strings.Split(apiResources, "\n")[:3], "\n")), nil
		}
		return []byte(apiResources), nil
	}
	kinds, err := Kinds(context.Background(), kc)
	if err != nil || len(kinds) != 3 || calls != 3 {
		t.Fatalf("kinds %v, err %v after %d reads; want 3 kinds after 3 reads", kinds, err, calls)
	}
}

func TestInventoryListErrorFails(t *testing.T) {
	kc := fake(t, nil, map[string]error{xrList: errors.New("the server is unreachable")})
	kinds := []string{"postgresqls.catalog.pacto.trianalab.io", "buckets.catalog.pacto.trianalab.io", "objects.kubernetes.crossplane.io"}
	if _, err := List(context.Background(), kc, kinds); err == nil {
		t.Fatal("an unreadable cluster read as an inventory")
	}
	kc = fake(t, nil, map[string]error{"api-resources -o wide": errors.New("forbidden")})
	if _, err := Kinds(context.Background(), kc); err == nil {
		t.Fatal("an api-resources error gave kinds")
	}
}

func TestInventoryKeyIgnoresStatus(t *testing.T) {
	before := snapshot(t, xr("db", 1, `{"class": "small"}`, `{"ready": false}`))
	after := snapshot(t, xr("db", 1, `{"class": "small"}`, `{"ready": true}`))
	if d := Diff(before, after); len(d) != 0 {
		t.Fatalf("a status change shows as %v", d)
	}
}

func TestInventoryKeyChangesOnSpecOrGeneration(t *testing.T) {
	before := snapshot(t, xr("db", 1, `{"class": "small"}`, `{}`))
	for _, after := range []map[string]string{
		snapshot(t, xr("db", 1, `{"class": "large"}`, `{}`)),
		snapshot(t, xr("db", 2, `{"class": "small"}`, `{}`)),
	} {
		if d := Diff(before, after); !slices.Equal(d, []string{"catalog.pacto.trianalab.io/v1/PostgreSQL/team-a/db"}) {
			t.Fatalf("a spec or generation change shows as %v", d)
		}
	}
}

func TestInventoryUsesOneTypeSetForBeforeAndAfter(t *testing.T) {
	before := snapshot(t)
	after := snapshot(t, xr("raw", 1, `{}`, `{}`))
	if d := Diff(before, after); !slices.Equal(d, []string{"catalog.pacto.trianalab.io/v1/PostgreSQL/team-a/raw"}) {
		t.Fatalf("an object present in one snapshot only shows as %v", d)
	}
	if d := Diff(after, before); len(d) != 1 {
		t.Fatalf("an object gone in the second snapshot shows as %v", d)
	}
}

func TestInventoryIncludesComposedRefs(t *testing.T) {
	composite := xr("db", 1, `{"crossplane": {"resourceRefs": [{"apiVersion": "apps/v1", "kind": "StatefulSet", "name": "db-0"},
	  {"apiVersion": "v1", "kind": "Secret", "name": "db-gone"}]}}`, `{}`)
	kc := fake(t, map[string]string{
		xrList: list(composite),
		"get StatefulSet.v1.apps db-0 -n team-a -o json": `{"apiVersion": "apps/v1", "kind": "StatefulSet",
		  "metadata": {"name": "db-0", "namespace": "team-a", "generation": 3}, "spec": {"replicas": 1}}`,
	}, map[string]error{"get Secret db-gone -n team-a -o json": errors.New(`Error from server (NotFound): secrets "db-gone" not found`)})
	inv, err := List(context.Background(), kc, []string{"postgresqls.catalog.pacto.trianalab.io", "buckets.catalog.pacto.trianalab.io", "objects.kubernetes.crossplane.io"})
	if err != nil {
		t.Fatal(err)
	}
	if _, ok := inv["apps/v1/StatefulSet/team-a/db-0"]; !ok || len(inv) != 2 {
		t.Fatalf("the composed StatefulSet is not in the inventory, or the missing Secret is: %v", inv)
	}
	if got := Composed(json.RawMessage(composite), "team-a"); !slices.Equal(got, []string{"apps/v1/StatefulSet/team-a/db-0", "v1/Secret/team-a/db-gone"}) {
		t.Fatalf("composed %v", got)
	}
}
