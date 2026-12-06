package block

import (
	"context"
	"errors"
	"fmt"
	"testing"

	"github.com/trianalab/pacto/v4/pkg/refusal"
)

// upgradeBlock is offering pg at version, its one configuration field size
// at tier, pinned by a digest named after the version.
func upgradeBlock(version, tier string) Block {
	decl := fmt.Sprintf("pactoVersion: \"2.5\"\nservice: {name: pg, version: %s, offering: pg}\n"+
		"configurations:\n  - {name: provisioning, schema: schema.json}\n", version)
	schema := `{"type":"object","additionalProperties":false,"properties":{"size":{"type":"integer","x-pacto-tier":"` + tier + `"}}}`
	return Block{Ref: Ref{Repo: "reg.io/acme/pg", Version: version, Digest: "sha256:" + version}, Kind: KindOffering, Name: "pg", Version: version,
		Files: map[string][]byte{"pacto.yaml": []byte(decl), "schema.json": []byte(schema)}}
}

// TestBlockTestUpgradeNeedsMajor: suite check 7 grades the change from the
// version before with pkg/diff, as the publisher grades it; a breaking
// change that keeps the major version fails with VersionBumpRequired, and a
// version before that cannot be read is not run, never passed.
func TestBlockTestUpgradeNeedsMajor(t *testing.T) {
	check := upgradeOn(t)
	v120 := upgradeBlock("1.2.0", "tunable")
	// A breaking change at a minor version fails, closest the next major.
	verdict, _, out := check((&fakeRegistry{}).add(v120), upgradeBlock("1.3.0", "contract"))
	if verdict != "" || len(out) != 1 || out[0].Code != refusal.VersionBumpRequired || out[0].Path != "service.version" || out[0].Closest != "2.0.0" {
		t.Fatalf("breaking minor: %q %+v", verdict, out)
	}
	for _, tc := range []struct {
		name string
		reg  *fakeRegistry
		b    Block
		want string
	}{
		{"breaking at a major", (&fakeRegistry{}).add(v120), upgradeBlock("2.0.0", "contract"), ""},
		{"compatible at a minor", (&fakeRegistry{}).add(upgradeBlock("1.2.0", "contract")), upgradeBlock("1.3.0", "tunable"), ""},
		{"first version", &fakeRegistry{}, upgradeBlock("1.0.0", "contract"), VerdictPassed},
		{"previous unlisted", &fakeRegistry{prevErr: errors.New("registry down")}, upgradeBlock("1.3.0", "contract"), VerdictNotRun},
		{"no semver", &fakeRegistry{}, Block{Ref: Ref{Repo: "reg.io/acme/pg", Digest: "sha256:x"}, Version: "latest"}, VerdictNotRun},
	} {
		if verdict, _, out := check(tc.reg, tc.b); verdict != tc.want || len(out) != 0 {
			t.Errorf("%s: %q %+v", tc.name, verdict, out)
		}
	}
	// Kernel.Test reports check 7.
	cur := upgradeBlock("1.3.0", "contract")
	rep := NewKernel(Options{Registry: (&fakeRegistry{}).add(v120).add(cur), Facts: func(context.Context) Facts { return Facts{} }}).Test(t.Context(), cur.Ref, TestOptions{})
	if c := rep.Checks[6]; c.Check != 7 || c.Verdict != VerdictFailed || c.Refusals[0].Code != refusal.VersionBumpRequired {
		t.Errorf("Kernel.Test: %+v", c)
	}
}

// upgradeOn runs check 7 on b with reg, b added to it.
func upgradeOn(t *testing.T) func(reg *fakeRegistry, b Block) (string, string, []refusal.Refusal) {
	return func(reg *fakeRegistry, b Block) (string, string, []refusal.Refusal) {
		return upgradeCheck(t.Context(), NewKernel(Options{Registry: reg.add(b)}), b)
	}
}

// TestBlockTestUpgradeUnknown: a version before that cannot be read, or
// declarations that cannot be graded, leave check 7 not run, never passed.
func TestBlockTestUpgradeUnknown(t *testing.T) {
	check := upgradeOn(t)
	v120 := upgradeBlock("1.2.0", "tunable")
	// A version before that is listed but cannot be read is not run, with why.
	gone := &fakeRegistry{}
	gone.add(v120)
	reg := &fakeRegistry{order: gone.order, blocks: map[string]Block{}}
	cur := upgradeBlock("1.3.0", "contract")
	reg.blocks[gone.order[0]] = Block{Ref: Ref{Repo: v120.Ref.Repo, Digest: "sha256:other"}, Version: "1.2.0"}
	if verdict, _, out := check(reg, cur); verdict != VerdictNotRun || len(out) != 1 || out[0].Code != refusal.NotFound {
		t.Errorf("unreadable previous: %q %+v", verdict, out)
	}
	// Declarations that do not parse, or a previous version that is no
	// semver, are unknown.
	bad := upgradeBlock("1.2.0", "tunable")
	bad.Files["pacto.yaml"] = []byte("service: [")
	if verdict, _, _ := check((&fakeRegistry{}).add(bad), cur); verdict != VerdictNotRun {
		t.Errorf("unparsed previous: %q", verdict)
	}
	odd := upgradeBlock("1.2.0", "tunable")
	odd.Version = "one"
	if verdict, _, _ := check((&fakeRegistry{}).add(odd), Block{Ref: cur.Ref, Version: "1.3.0", Files: cur.Files}); verdict != VerdictNotRun {
		t.Errorf("previous no semver: %q", verdict)
	}
	// Without a registry the version before is not read.
	if verdict, _, _ := upgradeCheck(t.Context(), NewKernel(Options{}), cur); verdict != VerdictNotRun {
		t.Errorf("no registry: %q", verdict)
	}
}
