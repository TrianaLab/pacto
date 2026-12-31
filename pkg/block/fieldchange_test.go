package block

import (
	"reflect"
	"testing"
)

// TestFieldChanges (cold test 15 B2): every field that differs, sorted, in
// plain text; a list of scalars joined, any object as JSON; a document that
// is no mapping is compared whole and never printed.
func TestFieldChanges(t *testing.T) {
	was := []byte("adapter: oci://r/cnpg@sha256:1\nadapters:\n  prod:\n    values: {region: eu-west-1, securityGroups: [sg-1]}\nkeep: 1\n")
	now := []byte("adapter: oci://r/rds@sha256:2\nadapters:\n  prod:\n    values: {region: eu-west-2, securityGroups: [sg-1, sg-2], nested: [{a: 1}], deep: [[1]], obj: {}}\nallowedAccounts: ['123456789012']\nkeep: 2\n")
	got := FieldChanges("producers.yaml", was, now)
	want := []FieldChange{
		{Key: "adapter", From: "oci://r/cnpg@sha256:1", To: "oci://r/rds@sha256:2"},
		{Key: "adapters.prod.values.deep", To: "[[1]]"},
		{Key: "adapters.prod.values.nested", To: `[{"a":1}]`},
		{Key: "adapters.prod.values.obj", To: "{}"},
		{Key: "adapters.prod.values.region", From: "eu-west-1", To: "eu-west-2"},
		{Key: "adapters.prod.values.securityGroups", From: "sg-1", To: "sg-1, sg-2"},
		{Key: "allowedAccounts", To: "123456789012"},
		{Key: "keep", From: "1", To: "2"},
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("changes = %+v", got)
	}
	if got := FieldChanges("docs/overview.md", []byte("# A\n\ntext"), []byte("# A\n\nmore")); !reflect.DeepEqual(got, []FieldChange{{Key: "docs/overview.md", From: "the published text", To: "a new text"}}) {
		t.Fatalf("prose = %+v", got)
	}
	if got := FieldChanges("docs/overview.md", nil, []byte("# A\n\nmore")); got[0].From != "" {
		t.Fatalf("new prose = %+v", got)
	}
	if got := FieldChanges("x", []byte("plain"), []byte("plain")); got != nil {
		t.Fatalf("same prose = %+v", got)
	}
}

// TestFieldsSaid (R16-14, RC22): the fields only a person changes read by
// their labels in a sentence, never as keys (only a person changes
// timezone, type).
func TestFieldsSaid(t *testing.T) {
	for _, c := range []struct {
		keys []string
		want string
	}{
		{nil, ""},
		{[]string{"timezone"}, "the timezone"},
		{[]string{"timezone", "type"}, "the timezone and the type"},
		{[]string{"approval.minApprovers", "log_level", "dry-run", "a.minApprovers"}, "the min approvers, the log level and the dry run"},
	} {
		if got := FieldsSaid(c.keys); got != c.want {
			t.Errorf("FieldsSaid(%q) = %q, want %q", c.keys, got, c.want)
		}
	}
}
