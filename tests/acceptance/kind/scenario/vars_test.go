package main

import (
	"errors"
	"strings"
	"testing"
)

func testScope() *scope {
	s := newScope(Vars{Keys: []string{"A", "B", "LOOP", "BAD", "EMPTY"}, Values: map[string]string{
		"A": "a", "B": "${A}-b", "LOOP": "${LOOP}", "BAD": "${NOPE}", "EMPTY": "",
	}})
	s.env = func(k string) (string, bool) {
		if k == "ENVONLY" {
			return "e", true
		}
		return "", false
	}
	s.fn = func(name, arg string) (string, error) {
		if name == "fail" {
			return "", errors.New("resolver failed")
		}
		return name + "(" + arg + ")", nil
	}
	return s
}

func TestExpand(t *testing.T) {
	s := testScope().with(map[string]string{"p": "outer"}).with(map[string]string{"p": "inner"})
	s.saved["C_x_1"] = "saved"
	for in, want := range map[string]string{
		"plain":                 "plain",
		"$A ${B} $p":            "a a-b inner",
		"${C_${A}_1}":           "", // C_a_1 is undefined: covered below
		"$$A $$${A} a$":         "$A $a a$",
		"${ENVONLY}":            "e",
		"${MISSING:-dflt}":      "dflt",
		"${EMPTY:-dflt}":        "dflt",
		"${A:-dflt}":            "a",
		"${ref:${A}}":           "ref(a)",
		"$-x $1":                "$-x $1",
		"${C_x_${MISSING:-1}}":  "saved",
		"cost: 5$ and $ alone.": "cost: 5$ and $ alone.",
	} {
		got, err := s.Expand(in)
		if in == "${C_${A}_1}" {
			if err == nil || !strings.Contains(err.Error(), "undefined variable C_a_1") {
				t.Errorf("Expand(%q): %v", in, err)
			}
			continue
		}
		if err != nil || got != want {
			t.Errorf("Expand(%q) = %q, %v; want %q", in, got, err, want)
		}
	}
	for in, want := range map[string]string{
		"${NOPE}":       "undefined variable NOPE",
		"${LOOP}":       "loop",
		"${BAD}":        "undefined variable NOPE",
		"${A":           "unclosed ${",
		"${fail:x}":     "resolver failed",
		"${x${NOPE}}":   "undefined variable NOPE",
		"${A:-${NOPE}}": "undefined variable NOPE",
	} {
		if _, err := s.Expand(in); err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("Expand(%q): %v, want %q", in, err, want)
		}
	}
	noFn := newScope(Vars{})
	if _, err := noFn.Expand("${ref:x}"); err == nil {
		t.Error("a resolver with no fn expanded")
	}
}

func TestExpandAllAndMap(t *testing.T) {
	s := testScope()
	if got, err := s.expandAll([]string{"$A", "${B}"}); err != nil || strings.Join(got, ",") != "a,a-b" {
		t.Errorf("expandAll %v %v", got, err)
	}
	if _, err := s.expandAll([]string{"$NOPE"}); err == nil {
		t.Error("expandAll of an undefined var")
	}
	if got, err := s.expandMap(map[string]string{"k$A": "$B"}); err != nil || got["ka"] != "a-b" {
		t.Errorf("expandMap %v %v", got, err)
	}
	if _, err := s.expandMap(map[string]string{"$NOPE": "x"}); err == nil {
		t.Error("expandMap of an undefined key")
	}
	if _, err := s.expandMap(map[string]string{"k": "$NOPE"}); err == nil {
		t.Error("expandMap of an undefined value")
	}
}

func TestEnviron(t *testing.T) {
	s := testScope().with(map[string]string{"P": "param", "A": "shadow"})
	s.saved["SAVED"] = "s"
	s.saved["C_shop_0.1.0"] = "dotted"
	s.saved["HUGE"] = strings.Repeat("x", envValueMax+1)
	env := strings.Join(s.environ(), "\n")
	for _, want := range []string{"\nA=shadow", "\nB=shadow-b", "\nP=param", "\nSAVED=s"} {
		if !strings.Contains(env, want) {
			t.Errorf("environ lacks %q", want)
		}
	}
	for _, bad := range []string{"C_shop_0.1.0", "LOOP=", "BAD=", "HUGE="} {
		if strings.Contains(env, bad) {
			t.Errorf("environ holds %q", bad)
		}
	}
	for name, want := range map[string]bool{"A_1": true, "_x": true, "1A": false, "": false, "a-b": false} {
		if validEnvName(name) != want {
			t.Errorf("validEnvName(%q) != %t", name, want)
		}
	}
}
