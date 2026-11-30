package fleet

import (
	"encoding/base64"
	"encoding/json"
	"errors"
	"testing"

	"github.com/trianalab/pacto/v4/pkg/refusal"
)

func refusalCode(t *testing.T, err error) refusal.Code {
	t.Helper()
	r, ok := refusal.As(err)
	if !ok {
		t.Fatalf("want a refusal, got %v", err)
	}
	if r.Path != "cursor" || r.CLI == "" || r.MCP == "" {
		t.Errorf("refusal names no field or next step: %+v", r)
	}
	return r.Code
}

func TestCursorRoundTrip(t *testing.T) {
	c := EncodeCursor("sha256:abc", 150, "q1")
	if s, err := CursorSnapshot(c); err != nil || s != "sha256:abc" {
		t.Fatalf("snapshot = %q, %v", s, err)
	}
	if o, err := DecodeCursor(c, "sha256:abc", "q1"); err != nil || o != 150 {
		t.Fatalf("offset = %d, %v", o, err)
	}
}

func TestCursorOtherArgumentsInvalid(t *testing.T) {
	_, err := DecodeCursor(EncodeCursor("s", 50, "q1"), "s", "q2")
	if got := refusalCode(t, err); got != refusal.CursorInvalid {
		t.Errorf("code = %s", got)
	}
}

func TestCursorOtherSnapshotExpired(t *testing.T) {
	_, err := DecodeCursor(EncodeCursor("old", 50, "q"), "new", "q")
	if got := refusalCode(t, err); got != refusal.CursorExpired {
		t.Errorf("code = %s", got)
	}
}

func TestCursorGarbageInvalid(t *testing.T) {
	enc := func(s string) string { return base64.RawURLEncoding.EncodeToString([]byte(s)) }
	for _, c := range []string{"!!!", enc("not json"), enc(`{"v":2,"s":"x","o":0}`), enc(`{"v":1,"s":"x","o":-1}`), enc(`{"v":1,"o":3}`)} {
		if _, err := CursorSnapshot(c); refusalCode(t, err) != refusal.CursorInvalid {
			t.Errorf("%q: want CursorInvalid", c)
		}
		if _, err := DecodeCursor(c, "x", ""); refusalCode(t, err) != refusal.CursorInvalid {
			t.Errorf("%q: want CursorInvalid", c)
		}
	}
}

func TestPageSizeBounds(t *testing.T) {
	for in, want := range map[int]int{0: 50, 1: 1, 500: 500} {
		if got, err := PageSize(in); err != nil || got != want {
			t.Errorf("PageSize(%d) = %d, %v", in, got, err)
		}
	}
	for _, in := range []int{-1, 501} {
		var invalid *InvalidQueryError
		if _, err := PageSize(in); !errors.As(err, &invalid) || invalid.Field != "page_size" {
			t.Errorf("PageSize(%d) = %v", in, err)
		}
	}
}

func TestQueryDigestIgnoresPaging(t *testing.T) {
	type args struct {
		Text     string   `json:"text"`
		Ready    bool     `json:"ready"`
		Labels   []string `json:"label"`
		Meta     map[string]any
		Depth    int    `json:"depth"`
		Cursor   string `json:"cursor"`
		PageSize int    `json:"page_size"`
		Offset   int    `json:"offset"`
		Limit    int    `json:"limit"`
		Detail   string `json:"detail"`
	}
	base := QueryDigest(args{Text: "pay"})
	if got := QueryDigest(args{Text: "pay", Cursor: "c", PageSize: 5, Offset: 10, Limit: 3, Detail: "full"}); got != base {
		t.Error("paging arguments must not change the digest")
	}
	if got := QueryDigest(map[string]any{"text": "pay", "Meta": map[string]any{}, "depth": 0}); got != base {
		t.Error("an argument left out reads as its zero value")
	}
	for _, other := range []args{{Text: "pay", Ready: true}, {Text: "pay", Labels: []string{"a=b"}}, {Text: "pay", Meta: map[string]any{"k": 1}}, {Text: "pay", Depth: 2}, {Text: "inv"}} {
		if QueryDigest(other) == base {
			t.Errorf("%+v must change the digest", other)
		}
	}
	if QueryDigest(nil) != QueryDigest(struct{}{}) || QueryDigest([]int{1}) != QueryDigest(nil) {
		t.Error("no arguments read as an empty object")
	}
}

func TestCanonicalJSONPanicsOnBadValue(t *testing.T) {
	defer func() {
		if recover() == nil {
			t.Error("want a panic")
		}
	}()
	canonicalJSON(make(chan int))
}

func TestWithNextCursor(t *testing.T) {
	got, ok := WithNextCursor(struct {
		Total int `json:"total"`
	}{3}, "s", 2, "q").(map[string]json.RawMessage)
	if !ok || string(got["total"]) != "3" || string(got["nextCursor"]) != `"`+EncodeCursor("s", 2, "q")+`"` {
		t.Errorf("got %v", got)
	}
	if v := WithNextCursor([]int{1}, "s", 2, "q"); len(v.([]int)) != 1 {
		t.Error("a value that is no JSON object is kept")
	}
}
