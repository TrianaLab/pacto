package facts

import (
	"fmt"
	"math/rand/v2"
	"slices"
	"strconv"
	"strings"
	"testing"
)

// TestToDecideLanesProperty (#706 C8): over generated decisions and drafts, To decide holds only what a person answers.
// Every todo.decide row is a waiting decision (never a draft, a problem, a ladder proposal or a CI step), no promotion a
// newer version of its service replaces is a row, and the newest one's row carries how many it replaces, so 1000
// superseded promotions collapse into one count per service; every draft the caller may publish is in todo.drafts and in
// no other lane, and todo.view is the two lanes.
func TestToDecideLanesProperty(t *testing.T) {
	for seed := range uint64(20) {
		r := rand.New(rand.NewPCG(seed, 706))
		var dec []Decision
		var drafts []Draft
		older := map[string]int{}
		newest := map[string]int{}
		services := 1 + r.IntN(60)
		for i := range 1000 {
			svc := fmt.Sprintf("svc-%d-%s", r.IntN(services), strings.Repeat("x", r.IntN(80)))
			minor := r.IntN(400)
			typ := "promote"
			if r.IntN(10) == 0 {
				typ = "delivery.pacto.trianalab.io/restore"
			}
			dec = append(dec, Decision{Namespace: "ns", Name: "op-" + strconv.Itoa(i), Service: svc, Version: "1." + strconv.Itoa(minor) + ".0", Environment: "prod", Type: typ})
			if typ == "promote" && minor > newest[svc] {
				newest[svc] = minor
			}
		}
		for _, d := range dec {
			if promo(d) {
				if m, _ := strconv.Atoi(strings.Split(d.Version, ".")[1]); m < newest[d.Service] {
					older[d.Service]++
				}
			}
		}
		for i := range r.IntN(50) {
			drafts = append(drafts, Draft{ID: "d-" + strconv.Itoa(i), Kind: "offering", Name: "o" + strconv.Itoa(i), Author: "agent:bot", Publishable: r.IntN(2) == 0})
		}
		in := Input{Live: &Live{Decisions: func() ([]Decision, error) { return dec, nil }, Drafts: func() ([]Draft, error) { return drafts, nil },
			Ladder: func() (string, error) { return "sha256:l", nil }, Caller: &Caller{Mode: "local"}}}
		rows, known, err := rowsOf(todoDecide)(in, Scope{})
		if err != nil || !known {
			t.Fatal(err)
		}
		ops := map[string]Decision{}
		for _, d := range dec {
			ops[d.Namespace+"/"+d.Name] = d
		}
		collapsed := map[string]int{}
		for _, row := range rows {
			f := strings.Split(row, " ")
			d, ok := ops[f[0]]
			if !ok || len(f) < 4 || len(f) > 5 {
				t.Fatalf("seed %d: %q is no waiting decision", seed, row)
			}
			if m, _ := strconv.Atoi(strings.Split(d.Version, ".")[1]); promo(d) && m < newest[d.Service] {
				t.Fatalf("seed %d: %q is a promotion %d.x replaces", seed, row, newest[d.Service])
			}
			if len(f) == 5 {
				n, _ := strconv.Atoi(f[4])
				if collapsed[d.Service] != 0 {
					t.Fatalf("seed %d: %s collapses its older versions twice", seed, d.Service)
				}
				collapsed[d.Service] = n
			}
		}
		for svc, n := range older {
			if collapsed[svc] != n {
				t.Errorf("seed %d: %s replaces %d older promotions, its row says %d", seed, svc, n, collapsed[svc])
			}
		}
		dr, _, _ := rowsOf(todoDrafts)(in, Scope{})
		for _, d := range drafts {
			row := d.ID + " " + d.Kind + " " + d.Name
			if slices.Contains(dr, row) != d.Publishable {
				t.Errorf("seed %d: draft %s publishable %v, in the drafts lane %v", seed, d.ID, d.Publishable, slices.Contains(dr, row))
			}
			if slices.Contains(rows, row) {
				t.Errorf("seed %d: draft %s is a decision", seed, d.ID)
			}
		}
		all, _, _ := rowsOf(todoAll)(in, Scope{})
		if len(all) != len(rows)+len(dr) {
			t.Errorf("seed %d: To decide %d rows, its lanes %d + %d", seed, len(all), len(rows), len(dr))
		}
	}
}
