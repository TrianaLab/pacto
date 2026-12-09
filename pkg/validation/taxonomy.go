package validation

import (
	"encoding/json"
	"slices"
	"sync"
)

// InterfaceTaxonomy is the closed table of interface categories and the
// families each allows (MQ7), read from the newest contract schema, the
// one table the schema check, the fleet filters and their surfaces share.
// The caller must not change it.
var InterfaceTaxonomy = sync.OnceValue(func() map[string][]string {
	var doc struct {
		Properties struct {
			Interface struct {
				AllOf []struct {
					If struct {
						Properties struct {
							Category struct {
								Const string `json:"const"`
							} `json:"category"`
						} `json:"properties"`
					} `json:"if"`
					Then struct {
						Properties struct {
							Family struct {
								Enum []string `json:"enum"`
							} `json:"family"`
						} `json:"properties"`
					} `json:"then"`
				} `json:"allOf"`
			} `json:"interface"`
		} `json:"properties"`
	}
	_ = json.Unmarshal(SchemaBytes(), &doc) // the embedded schema compiled at init
	out := map[string][]string{}
	for _, a := range doc.Properties.Interface.AllOf {
		out[a.If.Properties.Category.Const] = a.Then.Properties.Family.Enum
	}
	return out
})

// KnownFamily reports whether family is one some category allows.
func KnownFamily(family string) bool {
	for _, fams := range InterfaceTaxonomy() {
		if slices.Contains(fams, family) {
			return true
		}
	}
	return false
}
