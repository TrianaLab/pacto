package fleet

import "testing"

func TestBudgetsParse(t *testing.T) {
	b := Budgets()
	d := b.Defaults
	if d.AnswerBytes != 8192 || d.FullAnswerBytes != 65536 || d.PageSize != 50 || d.MaxPageSize != 500 || d.AnswerBytesMeasures == "" {
		t.Errorf("defaults = %+v", d)
	}
	if b.Reference.Micros <= 0 || b.Reference.Workload == "" {
		t.Errorf("reference = %+v", b.Reference)
	}
	if b.Reads == nil {
		t.Error("reads must be a list")
	}
}

func TestParseBudgetsGarbage(t *testing.T) {
	for _, in := range []string{"", "{", `{"defaults":{"answerBytes":"x"}}`, `{"unknown":1}`} {
		if _, err := parseBudgets([]byte(in)); err == nil {
			t.Errorf("%q: want an error", in)
		}
	}
}

func TestBudgetsPanicsOnBadEmbedded(t *testing.T) {
	saved := budgetsJSON
	t.Cleanup(func() { budgetsJSON = saved })
	budgetsJSON = []byte("{")
	defer func() {
		if recover() == nil {
			t.Error("a broken embedded table must panic")
		}
	}()
	loadBudgets()
}
