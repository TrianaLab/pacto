package ociindex

import (
	"maps"
	"testing"
)

// TestRecordStampsTheServedOwner: the one constructor of an audit record
// stamps the owner the resolver serves for its object at write time, keeps
// an owner the record already names, stamps none on a record with no object
// or for an object nobody owns (NoOwner), and drops every empty value.
func TestRecordStampsTheServedOwner(t *testing.T) {
	owners := func(o string) string { return map[string]string{"payments": "team:payments"}[o] }
	for _, tc := range []struct {
		owners Owners
		in     map[string]string
		want   map[string]string
	}{
		{owners, map[string]string{AnnAction: "promote", AnnObject: "payments", AnnActor: ""}, map[string]string{AnnAction: "promote", AnnObject: "payments", AnnOwner: "team:payments"}},
		{owners, map[string]string{AnnObject: "payments", AnnOwner: "team:old"}, map[string]string{AnnObject: "payments", AnnOwner: "team:old"}},
		{owners, map[string]string{AnnAction: "approve"}, map[string]string{AnnAction: "approve"}},
		{NoOwner, map[string]string{AnnObject: "payments"}, map[string]string{AnnObject: "payments"}},
	} {
		if got := Record(tc.owners, tc.in); !maps.Equal(got, tc.want) {
			t.Errorf("Record(%v) = %v, want %v", tc.in, got, tc.want)
		}
	}
}
