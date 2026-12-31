package contract

import "fmt"

// ParseError represents an error encountered during YAML parsing.
type ParseError struct {
	Path    string
	Message string
	Err     error // underlying cause, if any
}

// Error returns a "parse error" message, including the path when set.
func (e *ParseError) Error() string {
	if e.Path != "" {
		return fmt.Sprintf("parse error at %s: %s", e.Path, e.Message)
	}
	return fmt.Sprintf("parse error: %s", e.Message)
}

// Unwrap returns the underlying cause, enabling errors.Is and errors.As.
func (e *ParseError) Unwrap() error {
	return e.Err
}

// ValidationError represents a validation failure that makes a contract invalid.
type ValidationError struct {
	Path    string `json:"path"`
	Code    string `json:"code"`
	Message string `json:"message"`
	// Line and Column locate the failure in the contract's pacto.yaml, 1-based,
	// when the reporter knows where it is.
	Line   int `json:"line,omitempty"`
	Column int `json:"column,omitempty"`
	// File is the bundle file the failure is in, with Line and Column pointing
	// into it, when that file is not pacto.yaml.
	File string `json:"file,omitempty"`
	// Field is the key inside the configuration's values the failure is
	// about (egressCIDRs.0), when Path names only the values (R15-fields).
	Field string `json:"field,omitempty"`
}

// Error formats the failure as "[CODE] path: message".
func (e *ValidationError) Error() string {
	return fmt.Sprintf("[%s] %s: %s", e.Code, e.Path, e.Message)
}

// ValidationWarning represents a validation concern that does not invalidate the contract.
type ValidationWarning struct {
	Path    string `json:"path"`
	Code    string `json:"code"`
	Message string `json:"message"`
}

// String formats the warning as "[CODE] path: message".
func (w *ValidationWarning) String() string {
	return fmt.Sprintf("[%s] %s: %s", w.Code, w.Path, w.Message)
}
