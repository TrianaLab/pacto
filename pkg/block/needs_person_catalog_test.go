package block

import (
	"maps"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"

	"github.com/trianalab/pacto/v5/pkg/refusal"
)

// TestNeedsPersonCodesArePersonInTheCatalog: every refusal code a planner
// of this package puts in a plan's needsPerson is marked person in the
// catalog, so pacto://refusals and the plan never disagree on who clears it
// (unified audit W25: AdapterNotConformant was person:false while every
// plan held it for a person). It reads the source: a code named on, or on
// the line before, a NeedsPerson append.
func TestNeedsPersonCodesArePersonInTheCatalog(t *testing.T) {
	// SecretInBlock is the author's to fix; only an exception a person
	// holds puts it in needsPerson.
	authorFixes := map[refusal.Code]bool{refusal.SecretInBlock: true}
	files, _ := filepath.Glob("*.go")
	code := regexp.MustCompile(`refusal\.([A-Z]\w+)`)
	seen := 0
	for _, f := range files {
		if strings.HasSuffix(f, "_test.go") {
			continue
		}
		raw, err := os.ReadFile(f)
		if err != nil {
			t.Fatal(err)
		}
		lines := strings.Split(string(raw), "\n")
		for i, l := range lines {
			if !strings.Contains(l, "NeedsPerson = append(") {
				continue
			}
			for _, m := range code.FindAllStringSubmatch(lines[max(i-1, 0)]+l, -1) {
				c := refusal.Code(m[1])
				e, ok := refusal.Lookup(c)
				if !ok || e.Family == refusal.FamilyInfo || authorFixes[c] {
					continue
				}
				seen++
				if !e.Person {
					t.Errorf("%s:%d puts %s in needsPerson, but the catalog marks it person: false", f, i+1, c)
				}
			}
		}
	}
	if seen == 0 {
		t.Fatal("no needsPerson code read: the scan no longer matches the source")
	}
}

// TestUnpinnedNextNeverNamesADotRegistry: a bare name with no registry
// leaves the registry placeholder, never --registry . (unified audit W24).
func TestUnpinnedNextNeverNamesADotRegistry(t *testing.T) {
	for _, ref := range []string{"producer", "offering/postgresql", "postgresql"} {
		cli, _ := UnpinnedNext(ParseRef(ref))
		if strings.Contains(cli, "--registry .") || !strings.Contains(cli, "--registry "+refusal.RegistryPlaceholder) {
			t.Errorf("%s: %s", ref, cli)
		}
	}
}

// TestProducerByNameReadsItsRepository: producer/<name> resolves to the
// newest version of <registry>/platform/producers/<name>, which no index
// lists, so a level 5 read of a producer runs as the task writes it
// (unified audit W24).
func TestProducerByNameReadsItsRepository(t *testing.T) {
	reg := (&fakeRegistry{}).add(Block{Ref: Ref{Repo: "reg.io/acme/platform/producers/provider-aws", Version: "1.0.0", Digest: "sha256:p"}, Kind: KindProducer, Name: "provider-aws"})
	k := NewKernel(Options{Registry: reg})
	r, err := k.RefOf(t.Context(), "reg.io/acme", "producer/provider-aws")
	if err != nil || r.Repo != "reg.io/acme/platform/producers/provider-aws" || r.Digest != "sha256:p" {
		t.Fatalf("%+v %v", r, err)
	}
	if _, err := k.RefOf(t.Context(), "reg.io/acme", "producer/none"); err == nil {
		t.Fatal("a producer the registry does not hold resolved")
	}
}

// TestFieldDetailNamesOwnerAndTier: a field's schema detail says who sets
// it and its tier, as pacto block get --detail schema prints them (unified
// audit W25).
func TestFieldDetailNamesOwnerAndTier(t *testing.T) {
	fields, _ := walkFields(map[string]any{"required": []any{"size"}, "properties": map[string]any{
		"size": map[string]any{"type": "integer", "x-pacto-owner": "consumer", "x-pacto-tier": "tunable"}}}, "none")
	if len(fields) != 1 || !fields[0].Required || fields[0].Owner != "consumer" || fields[0].Tier != "tunable" {
		t.Fatalf("%+v", fields)
	}
}

// TestWalkFieldsTaggedUnion: a oneOf whose branches fix one property to a
// const is walked branch by branch, each field naming its branch; a oneOf
// with a branch fixing none is skipped, never walked (unified audit R9-33).
func TestWalkFieldsTaggedUnion(t *testing.T) {
	branch := func(tag string, extra map[string]any) map[string]any {
		props := map[string]any{"type": map[string]any{"const": tag}}
		maps.Copy(props, extra)
		return map[string]any{"properties": props}
	}
	doc := map[string]any{"oneOf": []any{
		branch("http", map[string]any{"url": map[string]any{"type": "string"}}),
		branch("exec", map[string]any{"args": map[string]any{"anyOf": []any{}}}),
	}}
	fields, skipped := walkFields(doc, "none")
	if len(fields) != 3 || fields[0].Path != "type" || len(fields[0].Enum) != 2 || fields[1].Path != "url" || fields[1].When != "type: http" ||
		fields[2].Path != "args" || fields[2].When != "type: exec" || !slices.Equal(skipped, []string{"args"}) {
		t.Fatalf("%+v %v", fields, skipped)
	}
	doc["oneOf"] = append(doc["oneOf"].([]any), map[string]any{"properties": map[string]any{"x": map[string]any{}}})
	if fields, skipped = walkFields(doc, "none"); len(fields) != 0 || !slices.Equal(skipped, []string{""}) {
		t.Fatalf("an untagged branch: %+v %v", fields, skipped)
	}
}
