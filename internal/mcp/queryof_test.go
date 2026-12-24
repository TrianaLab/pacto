package mcp

import "testing"

// TestQueryOfCarriesEveryJSONType: a tool's string, number, boolean and array
// arguments each reach the route as its query.
func TestQueryOfCarriesEveryJSONType(t *testing.T) {
	q := queryOf(map[string]any{"service": "payments", "limit": float64(5), "blocked": true, "teams": []any{"a", "b"}, "skip": map[string]any{}})
	if q.Get("service") != "payments" || q.Get("limit") != "5" || q.Get("blocked") != "true" || len(q["teams"]) != 2 || q.Has("skip") {
		t.Fatalf("query %v", q)
	}
}
