package delivery

import (
	"context"
	"reflect"
	"regexp"
	"testing"
)

// enumInProse is the classification enum (diff.Classification.String()) a
// person must never read: every text a plan carries says it in words
// (classWords). Citation maps keep the enum: they are an agent's keys.
var enumInProse = regexp.MustCompile(`\b(?:NON_BREAKING|POTENTIAL_BREAKING|BREAKING)\b`)

// proseOf walks every string a value holds, maps (citations) excepted.
func proseOf(v reflect.Value, path string, out map[string]string) {
	switch v.Kind() {
	case reflect.Pointer, reflect.Interface:
		if !v.IsNil() {
			proseOf(v.Elem(), path, out)
		}
	case reflect.Struct:
		for i := 0; i < v.NumField(); i++ {
			if v.Type().Field(i).IsExported() {
				proseOf(v.Field(i), path+"."+v.Type().Field(i).Name, out)
			}
		}
	case reflect.Slice, reflect.Array:
		for i := 0; i < v.Len(); i++ {
			proseOf(v.Index(i), path, out)
		}
	case reflect.String:
		if v.String() != "" {
			out[path+": "+v.String()] = v.String()
		}
	}
}

// TestPlanSaysTheClassificationInWords: at every level, a breaking change
// published under a minor bump (each text the impact gate, the bump check and
// the level's question write about it) names its classification in words.
func TestPlanSaysTheClassificationInWords(t *testing.T) {
	for _, lvl := range []Level{LevelObserve, LevelAdvise, LevelAutoNonBreaking, LevelAutonomous} {
		old, sneaky := bundle("payments", "1.8.0"), bundle("payments", "1.9.0")
		old.Contract.Workload, sneaky.Contract.Workload = "service", "job" // BREAKING
		from, to := rev(dA, c1, old), rev(dB, c2, sneaky)
		snap, err := Snapshot(context.Background(), []PactoView{checkoutPacto("^1.0.0")}, nil, []Revision{from, to}, now, Members{})
		if err != nil {
			t.Fatal(err)
		}
		in := PlanInput{Spec: promote(dA, dB), Stage: stageSpec(), Status: StageStatus{Level: lvl, Pointer: dA, Verified: []string{dA}, Published: []string{dB}},
			From: from, To: to, Class: ClassAgent, Snapshot: snap}
		texts := map[string]string{}
		proseOf(reflect.ValueOf(autonomousPlan(in)), "Plan", texts)
		for at, s := range texts {
			if enumInProse.MatchString(s) {
				t.Errorf("%s: a plan text names the classification enum: %s", lvl, at)
			}
		}
	}
}
