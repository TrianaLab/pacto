package semver

import (
	"reflect"
	"testing"
)

func TestFilter(t *testing.T) {
	tests := []struct {
		name string
		in   []string
		want []string
	}{
		{"sorts descending", []string{"1.0.0", "2.1.0", "1.2.0"}, []string{"2.1.0", "1.2.0", "1.0.0"}},
		{"drops non-semver", []string{"1.0.0", "latest", "main", "2.0.0", "sha-abc"}, []string{"2.0.0", "1.0.0"}},
		{"preserves v prefix original", []string{"v1.0.0", "v1.2.0"}, []string{"v1.2.0", "v1.0.0"}},
		{"prerelease orders below release", []string{"1.0.0", "1.0.0-rc1"}, []string{"1.0.0", "1.0.0-rc1"}},
		{"all invalid -> nil", []string{"latest", "main"}, nil},
		{"empty -> nil", nil, nil},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := Filter(tt.in)
			if !reflect.DeepEqual(got, tt.want) {
				t.Errorf("Filter(%v) = %v, want %v", tt.in, got, tt.want)
			}
		})
	}
}

func TestLatest(t *testing.T) {
	if got := Latest([]string{"1.0.0", "2.3.0", "1.5.0"}); got != "2.3.0" {
		t.Errorf("Latest = %q, want 2.3.0", got)
	}
	if got := Latest([]string{"latest", "main"}); got != "" {
		t.Errorf("Latest(no semver) = %q, want empty", got)
	}
	if got := Latest(nil); got != "" {
		t.Errorf("Latest(nil) = %q, want empty", got)
	}
}

func TestCompare(t *testing.T) {
	tests := []struct {
		name string
		a, b string
		want int
	}{
		{"ascending semver", "1.0.0", "2.0.0", -1},
		{"double-digit minor beats single", "1.9.0", "1.10.0", -1},
		{"major beats minor", "1.10.0", "2.0.0", -1},
		{"reverse", "2.0.0", "1.0.0", 1},
		{"equal", "1.2.3", "1.2.3", 0},
		{"prerelease sorts before release", "1.0.0-alpha", "1.0.0", -1},
		{"prerelease ordering", "1.0.0-alpha", "1.0.0-beta", -1},
		{"valid before non-semver", "1.0.0", "latest", -1},
		{"non-semver after valid", "latest", "1.0.0", 1},
		{"both non-semver equal for ordering", "latest", "main", 0},
		{"v-prefix normalizes", "v1.2.0", "1.10.0", -1},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := Compare(tt.a, tt.b); got != tt.want {
				t.Errorf("Compare(%q, %q) = %d, want %d", tt.a, tt.b, got, tt.want)
			}
		})
	}
}

func TestParseModes(t *testing.T) {
	for in, want := range map[string][2]bool{ // {lenient, strict}
		"1.2":        {true, false},
		"v1":         {true, false},
		"v1.0.0":     {true, false},
		"1.0.0-rc.1": {true, true},
		"1.0.0":      {true, true},
		"latest":     {false, false},
	} {
		_, le := Parse(in, Lenient)
		_, se := Parse(in, Strict)
		if (le == nil) != want[0] || (se == nil) != want[1] {
			t.Errorf("Parse(%q): lenient ok=%v strict ok=%v, want %v", in, le == nil, se == nil, want)
		}
	}
}

func TestNewConstraint(t *testing.T) {
	c, err := NewConstraint("^1.2.0")
	in, _ := Parse("1.3.0", Strict)
	out, _ := Parse("2.0.0", Strict)
	if err != nil || !c.Check(in) || c.Check(out) {
		t.Fatal(err)
	}
	if _, err := NewConstraint("not a range"); err == nil {
		t.Fatal("a bad range parsed")
	}
}

func TestNewest(t *testing.T) {
	for want, tags := range map[string][]string{
		"1.2.0":      {"latest", "1.0.0", "1.2.0", "2.0.0-rc.1"},
		"2.0.0-rc.2": {"2.0.0-rc.1", "2.0.0-rc.2", "main"},
		"":           {"latest"},
	} {
		if got := Newest(tags); got != want {
			t.Errorf("%v: %q", tags, got)
		}
	}
}

func TestWiden(t *testing.T) {
	for _, c := range []struct{ rng, v, want string }{
		{"^16.0.0", "17.0.0", "^16.0.0 || ^17.0.0"},
		{"", "v2.1.0", "^2.0.0"},
		{"", "0.3.1", "^0.3.1"},
		{"^1.0.0", "2.0.0-rc.1", "^1.0.0 || ^2.0.0-rc.1"},
		{"^1.0.0", "latest", ""},
	} {
		if got := Widen(c.rng, c.v); got != c.want {
			t.Errorf("Widen(%q, %q) = %q, want %q", c.rng, c.v, got, c.want)
		}
	}
}
