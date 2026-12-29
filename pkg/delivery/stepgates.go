package delivery

import (
	"strings"

	"github.com/trianalab/pacto/v5/pkg/refusal"
)

// StepGate is one gate on a promotion step (a ladder segment, the step
// into a Stage): the gate block's name and its type ("" when unread).
type StepGate struct{ Name, Type string }

// GateOncePerStep refuses a step that holds two gates of one type:
// GateAlreadyOnStep at path, naming the gate already there to edit. A gate
// whose type was not read is never counted as a duplicate.
func GateOncePerStep(path string, gates []StepGate) *refusal.Refusal {
	first := map[string]string{}
	for _, g := range gates {
		if g.Type == "" {
			continue
		}
		if was, ok := first[g.Type]; ok {
			article := "a"
			if strings.ContainsRune("aeiou", rune(g.Type[0])) { // ponytail: by the first letter, right for every gate type
				article = "an"
			}
			return refusal.New(refusal.GateAlreadyOnStep, path, "The gate "+g.Name+" is "+article+" "+g.Type+" gate and "+was+
				" is already the "+g.Type+" gate on this step: a step holds one gate of each type, so edit "+was+".")
		}
		first[g.Type] = g.Name
	}
	return nil
}
