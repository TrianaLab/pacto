package component

import "testing"

func TestWorkloadValidate(t *testing.T) {
	w := Workload{Name: "thing", Enabler: "--thing-auto", Image: "img:1",
		Requires: []Input{{"--a", "x"}, {"--b", "y"}, {"ENV", "z"}}}
	if err := w.Validate(); err != nil {
		t.Fatal(err)
	}
	w.Requires[1].Value = ""
	if err := w.Validate(); err == nil || err.Error() != "--thing-auto needs --a, --b and ENV" {
		t.Fatalf("%v", err)
	}
	one := Workload{Enabler: "--x", Requires: []Input{{"--y", ""}}}
	if err := one.Requirements(); err == nil || err.Error() != "--x needs --y" {
		t.Fatalf("%v", err)
	}
	w.Requires[1].Value, w.Image = "y", "img"
	if err := w.Validate(); err == nil || err.Error() != "thing image must not use 'latest' tag: img" {
		t.Fatalf("%v", err)
	}
	w.Image, w.MemoryLimit = "img:1", "x"
	if err := w.Validate(); err == nil {
		t.Fatal("a bad quantity passed")
	}
}
