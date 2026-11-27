package app

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/trianalab/pacto/v4/internal/testutil"
	"github.com/trianalab/pacto/v4/pkg/contract"
	"github.com/trianalab/pacto/v4/pkg/refusal"
)

// conformanceDir holds the cross-layer conformance table and its fixtures.
const conformanceDir = "../../pkg/block/testdata"

// TestConformanceCheck: pacto check answers each row the check layer sees
// with the row's code, and only that parameter code; a value set inline
// and per environment gets the same code at both.
func TestConformanceCheck(t *testing.T) {
	raw, err := os.ReadFile(filepath.Join(conformanceDir, "conformance.yaml"))
	if err != nil {
		t.Fatal(err)
	}
	var doc struct {
		Rows []struct{ Name, Fixture, Check string }
	}
	if err := contract.DecodeYAML(raw, &doc); err != nil {
		t.Fatal(err)
	}
	svc := NewService(&testutil.MockBundleStore{}, nil)
	for _, row := range doc.Rows {
		if row.Check == "n/a" {
			continue
		}
		t.Run(row.Name, func(t *testing.T) {
			res, err := svc.Validate(t.Context(), ValidateOptions{Path: filepath.Join(conformanceDir, "conformance", row.Fixture)})
			if err != nil {
				t.Fatal(err)
			}
			var codes []string
			for _, e := range res.Errors {
				if _, ok := refusal.Parse(e.Code); ok || strings.HasPrefix(e.Code, "CONFIG_VALUES") || strings.HasPrefix(e.Code, "ENVIRONMENT_VALUES") {
					codes = append(codes, e.Code)
				}
			}
			if len(codes) == 0 || slices.ContainsFunc(codes, func(c string) bool { return c != row.Check }) {
				t.Fatalf("pacto check answered %v, the table says %s: %+v", codes, row.Check, res.Errors)
			}
		})
	}
}

// TestCheckOutOfRangeInlineAndPerEnvironment: the out-of-range fixture's
// inline value and its production value are refused with the same code,
// each naming the bound.
func TestCheckOutOfRangeInlineAndPerEnvironment(t *testing.T) {
	res, err := NewService(&testutil.MockBundleStore{}, nil).Validate(t.Context(), ValidateOptions{Path: filepath.Join(conformanceDir, "conformance", "out-of-range")})
	if err != nil {
		t.Fatal(err)
	}
	var at []string
	for _, e := range res.Errors {
		if e.Code == string(refusal.ParameterOutOfRange) && strings.Contains(e.Message, "storageGi is outside the parameters of offering postgresql 16.1.0") && strings.Contains(e.Message, "<= 500") {
			at = append(at, e.Path)
		}
	}
	if !slices.Equal(at, []string{"configurations[0].values", "environments[0].file"}) {
		t.Fatalf("got %v from %+v", at, res.Errors)
	}
}
