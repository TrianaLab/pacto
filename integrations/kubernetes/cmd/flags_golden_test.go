package main

import (
	"flag"
	"testing"

	"github.com/trianalab/pacto/integrations/kubernetes/v7/internal/goldentest"
)

// TestOperatorFlagsGolden (452-R1, operator-14 precondition) pins every
// operator flag as fs.VisitAll lists it: name, default and usage. A wiring
// change that drops, renames or rewords a flag shows here before the chart
// renders it.
func TestOperatorFlagsGolden(t *testing.T) {
	fs := flag.NewFlagSet("pacto-operator", flag.ContinueOnError)
	bindFlags(fs, &options{})
	got := map[string][2]string{}
	fs.VisitAll(func(f *flag.Flag) { got[f.Name] = [2]string{f.DefValue, f.Usage} })
	goldentest.Assert(t, "testdata/operator-flags.json", got)
}
