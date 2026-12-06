package mcp

import (
	"context"
	"strings"
	"testing"
)

// TestDay2ParamsOverMCP: a day-2 request's parameters travel; none is nil.
func TestDay2ParamsOverMCP(t *testing.T) {
	if (requestArgs{}).day2Params() != nil {
		t.Fatal("no parameters")
	}
	n := int32(2)
	if p := (requestArgs{Replicas: &n, ExpiresAt: "2026-12-02T12:00:00Z"}).day2Params(); p == nil || *p.Replicas != 2 || p.ExpiresAt == "" {
		t.Fatalf("%+v", p)
	}
}

// TestExportAnswerOverItsBoundIsAnObject: an answer over the bound that is
// no object cannot be trimmed to its file list, so it is an error.
func TestExportAnswerOverItsBoundIsAnObject(t *testing.T) {
	big := []string{strings.Repeat("x", maxExportAnswer)}
	h := exportHandler(func(context.Context, ExportArgs) (any, error) { return big, nil })
	if _, _, err := h(t.Context(), nil, ExportArgs{Format: "helm"}); err == nil {
		t.Fatal("a list over the bound was answered")
	}
}
