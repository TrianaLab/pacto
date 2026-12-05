package ucond

import "testing"

func TestConditions(t *testing.T) {
	obj := map[string]any{
		"metadata": map[string]any{"generation": int64(3)},
		"status": map[string]any{"conditions": []any{
			map[string]any{"type": "Ready", "status": "False", "reason": "r", "message": "m", "observedGeneration": int64(2)},
			map[string]any{"type": "Synced", "status": "True"},
			map[string]any{"type": "Ready", "status": "True", "observedGeneration": int64(3)},
			"not a map",
		}},
	}
	l := List(obj)
	if len(l) != 4 || l[0] != (Condition{"Ready", "False", "r", "m", false}) || !l[1].Current || l[3] != (Condition{Current: true}) {
		t.Fatalf("list %+v", l)
	}
	by := ByType(obj)
	if by["Ready"].Status != "True" || !by["Ready"].Current || by["Synced"].Status != "True" {
		t.Fatalf("by type %+v", by)
	}
	if len(List(map[string]any{})) != 0 {
		t.Fatal("no conditions")
	}
}
