package words

import "testing"

func TestCountAndPlural(t *testing.T) {
	for n, want := range map[int]string{0: "0 members", 1: "1 member", 2: "2 members"} {
		if got := Count(n, "member", "members"); got != want {
			t.Errorf("Count(%d) = %q, want %q", n, got, want)
		}
	}
	if Count(1, "referrer", "referrers", "was", "were") != "1 referrer was" || Count(3, "referrer", "referrers", "was", "were") != "3 referrers were" {
		t.Fatal("Count agrees the verb")
	}
	if Count(-2, "day", "days", "remains", "remain") != "-2 days remain" {
		t.Fatal("a negative count reads its plural")
	}
	if Plural(1, "is", "are") != "is" || Plural(3, "is", "are") != "are" {
		t.Fatal("Plural")
	}
}
