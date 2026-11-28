package block

import (
	"github.com/trianalab/pacto/v4/pkg/refusal"
	"github.com/trianalab/pacto/v4/pkg/validation"
)

// KindSpec is one block kind: the closed JSON Schema of its document, who
// applies it and whether other services consume it.
type KindSpec struct {
	Kind Kind
	// Document is the closed JSON Schema of the kind's document: the
	// newest contract schema for the kinds a contract describes.
	Document []byte
	// Adapter is who applies the kind: "promoter", "crossplane" or "none".
	Adapter  string
	Consumed bool
	// Person is the codes a change of the kind always needs a person for.
	Person func(Change) []refusal.Code
}

// Kinds is one row per registered block kind, in the order they were
// added; stories append rows, never remove one.
func Kinds() []KindSpec {
	doc := validation.SchemaBytes()
	return []KindSpec{
		{Kind: KindService, Document: doc, Adapter: "promoter", Person: destructive},
		{Kind: KindOffering, Document: doc, Adapter: "crossplane", Consumed: true, Person: destructive},
		{Kind: KindGoldenPath, Document: doc, Adapter: "none", Consumed: true, Person: destructive},
	}
}

// destructive is the person rule every kind shares: deleting or retiring a
// block needs a person.
func destructive(c Change) []refusal.Code {
	if c.Action == ActionDelete || c.Action == ActionRetire {
		return []refusal.Code{refusal.DestructiveNeedsPerson}
	}
	return nil
}
