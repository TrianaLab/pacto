package block

import "github.com/trianalab/pacto/v4/pkg/validation"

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
}

// Kinds is one row per registered block kind, in the order they were
// added; stories append rows, never remove one.
func Kinds() []KindSpec {
	doc := validation.SchemaBytes()
	return []KindSpec{
		{Kind: KindService, Document: doc, Adapter: "promoter"},
		{Kind: KindOffering, Document: doc, Adapter: "crossplane", Consumed: true},
		{Kind: KindGoldenPath, Document: doc, Adapter: "none", Consumed: true},
	}
}
