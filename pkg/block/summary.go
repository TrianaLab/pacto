package block

import (
	"strings"

	"github.com/trianalab/pacto/v5/pkg/contract"
	"github.com/trianalab/pacto/v5/pkg/prereq"
	"github.com/trianalab/pacto/v5/pkg/words"
)

// SummaryRows are the rows a block's card and its page read (spec 7.1),
// from data alone, so a user-made block gets the rows a starter does:
// "Needs: a postgresql, 2 buckets and a http-route" (each offering its
// needs name, counted, in the order they first appear) and "Serves: otlp
// (to services you allow) · ui"; nil for a block that needs and serves
// nothing.
func SummaryRows(needs []string, serves []contract.InterfaceServe) []string {
	var order []string
	by := map[string]int{}
	for _, o := range needs {
		if o == "" {
			continue
		}
		if by[o] == 0 {
			order = append(order, o)
		}
		by[o]++
	}
	var out []string
	if len(order) > 0 {
		said := make([]string, len(order))
		for i, o := range order {
			switch n := by[o]; {
			case n > 1: // an offering's name is no noun to pluralize: its instances are counted
				said[i] = words.Count(n, "instance of "+o, "instances of "+o)
			default:
				said[i] = withArticle(o)
			}
		}
		out = append(out, "Needs: "+prereq.AndList(said))
	}
	if len(serves) > 0 {
		said := make([]string, len(serves))
		for i, s := range serves {
			switch {
			case s.Allow == contract.ServeAllowAny:
				said[i] = s.Name + " (to any service)"
			case s.Allow != "":
				said[i] = s.Name + " (to services you allow)"
			default:
				said[i] = s.Name
			}
		}
		out = append(out, "Serves: "+strings.Join(said, " · "))
	}
	return out
}

// withArticle is o with its indefinite article: "an otlp", "a bucket".
func withArticle(o string) string {
	if strings.ContainsAny(strings.ToLower(o[:1]), "aeiou") {
		return "an " + o
	}
	return "a " + o
}

// NeedOfferings are the offerings needs name, in order.
func NeedOfferings(needs []Need) []string {
	out := make([]string, len(needs))
	for i, n := range needs {
		out[i] = n.Offering
	}
	return out
}
