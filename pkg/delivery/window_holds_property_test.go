package delivery

import (
	"testing"
	"time"

	"github.com/trianalab/pacto/v5/pkg/block"
)

// TestEveryWindowThePlanAcceptsHoldsSomething (R16-08, RC05): a gate the
// plan check accepts can be used, so a change window whose gate block
// publishes holds a promotion at some moment of the week. Over generated
// windows (every set of days, hours that are empty, cover the day or part
// of it, with and without a freeze), the policy block's plan check
// (block.CheckDocument, what POST /api/block/plan and publish run) accepts
// one only when the gate's own judge (windowVerdict) closes it at some
// minute of a week; every window that never closes is refused at its days.
func TestEveryWindowThePlanAcceptsHoldsSomething(t *testing.T) {
	doc := block.DocumentOf(block.KindPolicy)
	days := []string{"mon", "tue", "wed", "thu", "fri", "sat", "sun"}
	week := time.Date(2026, 12, 28, 0, 0, 0, 0, time.UTC) // a Monday
	freeze := []any{map[string]any{"from": week.Add(50 * time.Hour).Format(time.RFC3339), "to": week.Add(52 * time.Hour).Format(time.RFC3339)}}
	refused := 0
	for mask := 0; mask < 1<<len(days); mask++ {
		var set []any
		for i, d := range days {
			if mask&(1<<i) != 0 {
				set = append(set, d)
			}
		}
		for _, hours := range []string{"", "00:00-00:00", "09:00-17:00", "22:00-06:00", "00:00-23:59"} {
			for _, fz := range [][]any{nil, freeze} {
				values := map[string]any{"type": "window", "timezone": "UTC"}
				if set != nil {
					values["days"] = set
				}
				if hours != "" {
					values["hours"] = hours
				}
				if fz != nil {
					values["freezes"] = fz
				}
				accepted := len(block.CheckDocument(t.Context(), doc, values)) == 0
				if !accepted {
					refused++
				}
				if holds := closesInWeek(values, week); accepted && !holds {
					t.Errorf("the plan accepts a change window that never closes: %v", values)
				} else if !accepted && holds {
					t.Errorf("the plan refuses a change window that holds a promotion: %v: %v", values, block.CheckDocument(t.Context(), doc, values))
				}
			}
		}
	}
	if refused == 0 {
		t.Fatal("no generated window was refused: the property must see a window that never closes")
	}
}

// closesInWeek says windowVerdict closes values at some minute of the week
// from monday (every half hour and the last minute of each hour).
func closesInWeek(values map[string]any, monday time.Time) bool {
	for at := monday; at.Before(monday.Add(7 * 24 * time.Hour)); at = at.Add(30 * time.Minute) {
		for _, m := range []time.Time{at, at.Add(29 * time.Minute)} {
			if windowVerdict(values, m).Result != Pass {
				return true
			}
		}
	}
	return false
}
