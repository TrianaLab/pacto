package validation

import "github.com/trianalab/pacto/v5/pkg/contract"

// ValidationResult aggregates errors and warnings from all validation layers.
type ValidationResult struct {
	Errors   []contract.ValidationError   `json:"errors"`
	Warnings []contract.ValidationWarning `json:"warnings"`
}

// IsValid returns true if there are no errors.
func (r *ValidationResult) IsValid() bool {
	return len(r.Errors) == 0
}

// AddError appends a validation error.
func (r *ValidationResult) AddError(path, code, message string) {
	r.Errors = append(r.Errors, contract.ValidationError{
		Path:    path,
		Code:    code,
		Message: message,
	})
}

// addFieldError appends a validation error about key field inside the values
// path names (R15-fields: every reader opens the field from here).
func (r *ValidationResult) addFieldError(path, code, message, field string) {
	r.AddError(path, code, message)
	r.Errors[len(r.Errors)-1].Field = field
}

// AddWarning appends a validation warning.
func (r *ValidationResult) AddWarning(path, code, message string) {
	r.Warnings = append(r.Warnings, contract.ValidationWarning{
		Path:    path,
		Code:    code,
		Message: message,
	})
}

// Report is a validation run told stage by stage, with the one command to run
// next.
type Report struct {
	ValidationResult
	Stages []Stage `json:"stages,omitempty"`
	Next   string  `json:"next,omitempty"`
}

// Merge combines another result into this one.
func (r *ValidationResult) Merge(other ValidationResult) {
	r.Errors = append(r.Errors, other.Errors...)
	r.Warnings = append(r.Warnings, other.Warnings...)
}
