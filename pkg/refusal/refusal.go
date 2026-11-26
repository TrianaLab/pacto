// Package refusal is Pacto's one catalog of refusal codes: every refusal a
// Pacto MCP tool, CLI command, dashboard API or signed refusal record answers
// carries a code from it, the input it is about, what happened and the next
// step. Codes are append-only: testdata/codes.txt pins them. The package is a
// leaf (standard library only), so every layer imports it.
package refusal

import "slices"

// Code is a stable refusal code. Codes are never renamed or removed.
type Code string

// Family groups the codes by the surface that refuses.
type Family string

// The families, in the order the reference page lists them.
const (
	FamilyWrite      Family = "write"
	FamilyPublish    Family = "publish"
	FamilyApply      Family = "apply"
	FamilyProvision  Family = "provision"
	FamilyParameters Family = "parameters"
	FamilyDelivery   Family = "delivery"
	FamilyMember     Family = "member"
	FamilySignIn     Family = "sign-in"
	FamilyCall       Family = "call"
)

// Families are the families in reference order.
var Families = []Family{FamilyWrite, FamilyPublish, FamilyApply, FamilyProvision, FamilyParameters,
	FamilyDelivery, FamilyMember, FamilySignIn, FamilyCall}

// CatalogVersion names this catalog. It changes only when the catalog's
// format does; new codes keep it.
const CatalogVersion = "refusal-catalog/v1"

// Entry is one catalog code: its family, the check Pacto ran (Meaning), the
// next step a person takes (Next, a CLI command or one imperative step) and
// the MCP tool an agent calls about it. Person marks a code only a person
// clears (its MCP only reads or explains); NoClosest marks a code about
// scope, which never names a closest value the caller may not see.
type Entry struct {
	Code      Code
	Family    Family
	Meaning   string
	Next      string
	MCP       string
	Person    bool
	NoClosest bool
}

// Refusal is the one shape of a refusal on every surface: its code, the
// subject it refused, the input it is about (Path), what happened, the
// closest valid value when the caller may see one, the next CLI step and the
// MCP tool to call.
type Refusal struct {
	Code    Code   `json:"code"`
	Subject string `json:"subject,omitempty"`
	Path    string `json:"path"`
	Message string `json:"message"`
	Closest string `json:"closest,omitempty"`
	CLI     string `json:"cli"`
	MCP     string `json:"mcp,omitempty"`
}

// Error is "path: message", or the message alone when the refusal names no
// path.
func (r *Refusal) Error() string {
	if r.Path == "" {
		return r.Message
	}
	return r.Path + ": " + r.Message
}

// Catalog is every entry, in catalog order (a copy).
func Catalog() []Entry { return slices.Clone(catalog) }

// CodeSchema is the JSON Schema of a refusal code: the catalog's codes as an
// enum, in catalog order.
func CodeSchema() map[string]any {
	codes := make([]string, len(catalog))
	for i, e := range catalog {
		codes[i] = string(e.Code)
	}
	return map[string]any{"type": "string", "enum": codes,
		"description": "a code from " + CatalogVersion + "; meanings at pacto://refusals and docs/refusal-reference.md"}
}
