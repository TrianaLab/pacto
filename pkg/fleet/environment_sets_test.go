package fleet

import (
	"fmt"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/trianalab/pacto/v4/pkg/contract"
)

func TestWithEnvironmentSets(t *testing.T) {
	var wide strings.Builder
	wide.WriteString("api:\n")
	for i := range MaxDetailPreview + 5 {
		fmt.Fprintf(&wide, "  k%03d: 1\n", i)
	}
	rev := schemaRev(fstest.MapFS{
		"values/prod.yaml": {Data: []byte("api:\n  db:\n    url: postgres://x\n  port: 8080\nworker:\n  batch: 3\n")},
		"values/bad.yaml":  {Data: []byte("api: [")},
		"values/wide.yaml": {Data: []byte(wide.String())},
	})
	rs := []EnvironmentResult{
		{Name: "prod", File: "values/prod.yaml"},
		{Name: "dev"},
		{Name: "lost", File: "values/missing.yaml"},
		{Name: "bad", File: "values/bad.yaml"},
		{Name: "wide", File: "values/wide.yaml"},
	}
	withEnvironmentSets(rev, rs)
	want := []EnvironmentSet{{"api", "db.url"}, {"api", "port"}, {"worker", "batch"}}
	if fmt.Sprint(rs[0].Sets) != fmt.Sprint(want) || rs[0].SetsTotal != 0 || rs[0].SetsUnread != "" {
		t.Errorf("prod = %+v", rs[0])
	}
	if strings.Contains(fmt.Sprint(rs[0]), "postgres") {
		t.Error("a value reached the answer; only paths may")
	}
	if rs[1].Sets != nil || rs[1].SetsUnread != "" {
		t.Errorf("an environment with no file sets nothing: %+v", rs[1])
	}
	if !strings.Contains(rs[2].SetsUnread, "could not be read") || !strings.Contains(rs[3].SetsUnread, "could not be parsed") {
		t.Errorf("unread = %q, %q", rs[2].SetsUnread, rs[3].SetsUnread)
	}
	if len(rs[4].Sets) != MaxDetailPreview || rs[4].SetsTotal != MaxDetailPreview+5 {
		t.Errorf("wide: %d sets of %d", len(rs[4].Sets), rs[4].SetsTotal)
	}
}

func TestValuePathsScalarRoot(t *testing.T) {
	if got := valuePaths("", "x"); got != nil {
		t.Errorf("a scalar configuration sets no path: %v", got)
	}
}

func TestReadinessHistory(t *testing.T) {
	if h, n := readinessHistory(nil); h != nil || n != 0 {
		t.Errorf("no declaration = %v, %d", h, n)
	}
	h, n := readinessHistory(&contract.Readiness{History: []contract.ReadinessRevision{{Date: "2026-01-02", Version: "1", Author: "a", Description: "d"}}})
	if len(h) != 1 || n != 0 || h[0].Author != "a" {
		t.Errorf("history = %v, %d", h, n)
	}
	h, n = readinessHistory(&contract.Readiness{History: make([]contract.ReadinessRevision, MaxDetailPreview+1)})
	if len(h) != MaxDetailPreview || n != MaxDetailPreview+1 {
		t.Errorf("long history: %d of %d", len(h), n)
	}
}
