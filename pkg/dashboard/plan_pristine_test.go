package dashboard

import (
	"bytes"
	"encoding/json"
	"net/http"
	"reflect"
	"strings"
	"testing"

	"github.com/trianalab/pacto/v5/pkg/block"
	"github.com/trianalab/pacto/v5/pkg/fleet"
)

// TestEveryPlanFieldReachesThePlanEmpty (rule 7 pristine, class-wide): a form plans its change as it opens, before
// anything was typed, so every text field of a plan request, at every depth (the change, its vulnerability exception, its
// scopes), sent empty reaches the plan, whose own rule answers it: a plan, or a refusal with a code a form shows at that
// field once the person typed there. The request schema refusing an empty field (minLength, a pattern) answers with no
// code, which a form reads as a check that could not run and says before anything was typed (R17-07: the exception
// form's reason). The fields are read off BlockChangeInput, so a field added later is held too.
func TestEveryPlanFieldReachesThePlanEmpty(t *testing.T) {
	base := serveOptions(t, Options{Fleet: fleetOf(fleet.NewQuery(&fleet.FleetSnapshot{})), Auth: viewerAuth(true, AuthState{}), Blocks: block.NewKernel(block.Options{}), BlockWrites: &fakeBlockWriter{}})
	paths := 0
	eachTextField(reflect.TypeFor[BlockChangeInput](), nil, func(path []int, name string) {
		paths++
		in := BlockChangeInput{Kind: "service", Name: "pay", AcceptVulnerability: &BlockAcceptVulnerability{ID: "CVE-2026-0001", Until: "2026-12-31", Reason: "accepted"}, Scopes: &block.ScopeQuery{}}
		emptyAt(reflect.ValueOf(&in).Elem(), path)
		b, _ := json.Marshal(in)
		resp, err := http.Post(base+"/api/block/plan", "application/json", bytes.NewReader(b))
		if err != nil {
			t.Fatal(err)
		}
		defer resp.Body.Close() //nolint:errcheck
		var e struct{ Code, Detail string }
		_ = json.NewDecoder(resp.Body).Decode(&e)
		if resp.StatusCode != http.StatusOK && e.Code == "" {
			t.Errorf("%s sent empty: %d with no code (%s): the request schema answers before the plan's own rule", name, resp.StatusCode, e.Detail)
		}
	})
	if paths < 10 {
		t.Fatalf("read %d text fields off BlockChangeInput", paths)
	}
}

// eachTextField calls f with the index path and JSON name of every string field of t, through structs and pointers to
// structs.
func eachTextField(t reflect.Type, at []int, f func(path []int, name string)) {
	for i := range t.NumField() {
		fd := t.Field(i)
		path := append(append([]int{}, at...), i)
		name := strings.Split(fd.Tag.Get("json"), ",")[0]
		ft := fd.Type
		if ft.Kind() == reflect.Pointer {
			ft = ft.Elem()
		}
		switch {
		case fd.Type.Kind() == reflect.String:
			f(path, name)
		case ft.Kind() == reflect.Struct:
			eachTextField(ft, path, func(p []int, n string) { f(p, name+"."+n) })
		}
	}
}

// emptyAt sets the field at path of v to its zero value, allocating the structs on the way.
func emptyAt(v reflect.Value, path []int) {
	for _, i := range path {
		if v.Kind() == reflect.Pointer {
			if v.IsNil() {
				v.Set(reflect.New(v.Type().Elem()))
			}
			v = v.Elem()
		}
		v = v.Field(i)
	}
	v.Set(reflect.Zero(v.Type()))
}
