/*
Copyright 2026.

Licensed under the MIT License.
See LICENSE file in the project root for full license text.
*/

package component

import (
	"errors"
	"fmt"
	"strings"
)

// Input is one flag or environment variable a workload needs, with the value
// the operator was given (empty when missing or malformed).
type Input struct{ Name, Value string }

// Workload is what an opt-in managed workload (the provider adapter, the
// producer installer) is turned on with: the flag that turns it on, the
// inputs it then needs, its image and its container resource overrides.
type Workload struct {
	// Name prefixes the image and resource errors ("crossplane adapter").
	Name string
	// Enabler is the flag that turns the workload on.
	Enabler  string
	Requires []Input
	Image    string
	Resources
}

// Requirements says what the workload needs, every input in order, when any
// of them is missing.
func (w Workload) Requirements() error {
	names := make([]string, len(w.Requires))
	missing := false
	for i, in := range w.Requires {
		names[i], missing = in.Name, missing || in.Value == ""
	}
	if !missing {
		return nil
	}
	list := names[0]
	if n := len(names); n > 1 {
		list = strings.Join(names[:n-1], ", ") + " and " + names[n-1]
	}
	return errors.New(w.Enabler + " needs " + list)
}

// Validate checks the requirements, then that the image is pinned to a
// version (no :latest, implied or not), then the resource overrides.
func (w Workload) Validate() error {
	if err := w.Requirements(); err != nil {
		return err
	}
	if HasLatestTag(w.Image) {
		return fmt.Errorf("%s image must not use 'latest' tag: %s", w.Name, w.Image)
	}
	return w.Resources.Validate(w.Name)
}
