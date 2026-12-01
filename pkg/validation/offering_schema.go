package validation

import (
	"encoding/json"
	"fmt"
	"io/fs"
	"slices"
	"strings"

	"github.com/trianalab/pacto/v4/pkg/contract"
	"github.com/trianalab/pacto/v4/pkg/refusal"
	"github.com/trianalab/pacto/v4/pkg/schemax"
)

// offeringSchemaDoc is the decoded parameter schema at path of an offering
// bundle and how to record a finding on it: an error, or a warning on an
// inferred offering, which describes what runs and which acceptance refuses
// while it breaks a rule. ok is false for a file that does not read or is
// no JSON, which the file checks report.
func offeringSchemaDoc(fsys fs.FS, path string, result *ValidationResult) (doc any, add func(path, code, message string), ok bool) {
	add = result.AddError
	if inferredOffering(fsys) {
		add = result.AddWarning
	}
	data, err := fs.ReadFile(fsys, path)
	return doc, add, err == nil && json.Unmarshal(data, &doc) == nil
}

// inferredOffering reports whether the bundle in fsys is an offering Pacto
// inferred: its inferred record infers service.offering and no person
// declared it. Every local contract at 2.5 or later carries a record of what
// its folder completed, so a record alone is no inferred offering, and an
// unreadable one never makes a finding milder.
func inferredOffering(fsys fs.FS) bool {
	rec, err := contract.ReadInferredRecord(fsys)
	return err == nil && undeclaredOffering(rec)
}

// UnacceptedOffering reports whether the bundle in fsys is an offering
// nobody accepted the parameters of: one Pacto inferred and no person
// declared, or one whose inferred record does not read. A declared
// offering keeps its record (state declared), so a record alone accepts or
// refuses nothing.
func UnacceptedOffering(fsys fs.FS) bool {
	rec, err := contract.ReadInferredRecord(fsys)
	return err != nil || undeclaredOffering(rec)
}

// undeclaredOffering reports whether rec infers service.offering and no
// person declared it (a draft is a proposal, not a declaration).
func undeclaredOffering(rec *contract.InferredRecord) bool {
	return rec != nil && (rec.Declaration == nil || rec.Declaration.State != contract.DeclarationDeclared) &&
		slices.ContainsFunc(rec.Fields, func(f contract.Inferred) bool { return f.Field == "service.offering" })
}

// validateOfferingBounds charges the size bounds (SchemaTooLarge) on the
// parameter schema at path of a contract that declares service.offering,
// before anything compiles it, and reports whether it may be compiled.
func validateOfferingBounds(fsys fs.FS, path, field string, result *ValidationResult) bool {
	doc, add, ok := offeringSchemaDoc(fsys, path, result)
	if !ok {
		return true
	}
	if breach := schemax.CheckBounds(doc); breach != nil {
		addOfferingFinding(add, field, refusal.SchemaTooLarge, "the parameter schema "+path+" is too large: "+breach[0])
		return false
	}
	return true
}

// OfferingSchemaRules judges the parameter schemas of c, when it declares
// service.offering, with the rules acceptance and the plan apply: a closed
// space (OfferingSchemaOpen) and every default inside its own node
// (DefaultOutOfRange). pacto check runs it; it is no rule of a published
// revision's validity, so the fleet keeps an open offering a provider and
// acceptance names it open. A schema past the size bounds is the
// cross-field stage's (SchemaTooLarge) and is not judged again.
func OfferingSchemaRules(c *contract.Contract, fsys fs.FS) ValidationResult {
	var result ValidationResult
	if c.Service.Offering == "" || fsys == nil {
		return result
	}
	for i, cfg := range c.Configurations {
		if cfg.Schema == "" {
			continue
		}
		doc, add, ok := offeringSchemaDoc(fsys, cfg.Schema, &result)
		if !ok || schemax.CheckBounds(doc) != nil {
			continue
		}
		field := fmt.Sprintf("configurations[%d].schema", i)
		if open := schemax.OpenPaths(doc); len(open) > 0 {
			addOfferingFinding(add, field, refusal.OfferingSchemaOpen, "the parameter schema "+cfg.Schema+" is open at "+strings.Join(open, ", "))
		}
		for _, at := range schemax.DefaultsOutOfRange(doc, ValueAccepted) {
			addOfferingFinding(add, field, refusal.DefaultOutOfRange, "the default at "+at+" of the parameter schema "+cfg.Schema+" is outside its own field")
		}
	}
	return result
}

// addOfferingFinding records, through add, the catalog refusal code at
// field, its message ending with the code's next step.
func addOfferingFinding(add func(path, code, message string), field string, code refusal.Code, msg string) {
	e, _ := refusal.Lookup(code)
	add(field, string(code), msg+". Next: "+e.Next)
}
