package block

import (
	"bytes"
	"context"
	"fmt"
	"testing/fstest"

	"github.com/trianalab/pacto/v5/pkg/contract"
	"github.com/trianalab/pacto/v5/pkg/diff"
	"github.com/trianalab/pacto/v5/pkg/refusal"
	"github.com/trianalab/pacto/v5/pkg/semver"
)

// upgradeCheck (7): pkg/diff grades the change from the newest version of
// b's repository below b's, as the publisher grades it, and a breaking
// change that keeps the major version fails with VersionBumpRequired. A
// first version passes; a version before that cannot be read, or
// declarations that do not parse, leave the check not run, never passed.
func upgradeCheck(ctx context.Context, k *Kernel, b Block) (string, string, []refusal.Refusal) {
	if k.o.Registry == nil {
		return VerdictNotRun, "no registry is configured to read the version before", nil
	}
	cur, err := semver.Parse(b.Version, semver.Strict)
	if err != nil {
		return VerdictNotRun, fmt.Sprintf("%s declares version %q, which is no semver version", b.Ref, b.Version), nil
	}
	prev, err := k.o.Registry.Previous(ctx, Ref{Repo: b.Ref.Repo, Version: b.Version})
	if err != nil {
		return VerdictNotRun, "reading the version before " + b.Ref.String() + ": " + err.Error(), nil
	}
	if prev.Digest == "" {
		return VerdictPassed, b.Ref.String() + " is the first version, with nothing to grade against", nil
	}
	old, rerr := k.resolve(ctx, prev)
	if rerr != nil {
		return VerdictNotRun, "the version before could not be read", []refusal.Refusal{*rerr}
	}
	oc, oerr := contract.Parse(bytes.NewReader(old.Files["pacto.yaml"]))
	nc, nerr := contract.Parse(bytes.NewReader(b.Files["pacto.yaml"]))
	if oerr != nil || nerr != nil {
		return VerdictNotRun, "the declarations of " + prev.String() + " or " + b.Ref.String() + " do not parse", nil
	}
	if diff.Compare(ctx, oc, nc, filesFS(old.Files), filesFS(b.Files)).Classification != diff.Breaking {
		return "", "", nil
	}
	was, err := semver.Parse(old.Version, semver.Strict)
	if err != nil {
		return VerdictNotRun, fmt.Sprintf("the version before, %s, declares version %q, which is no semver version", prev, old.Version), nil
	}
	if cur.Major() > was.Major() {
		return "", "", nil
	}
	next := cur.IncMajor()
	return "", "", []refusal.Refusal{*refusal.New(refusal.VersionBumpRequired, "service.version",
		fmt.Sprintf("The version %s breaks consumers of %s and keeps major version %d", b.Version, old.Version, cur.Major())).WithClosest(next.String())}
}

// filesFS is a bundle's files by path as a file system.
func filesFS(files map[string][]byte) fstest.MapFS {
	out := fstest.MapFS{}
	for name, data := range files {
		out[name] = &fstest.MapFile{Data: data}
	}
	return out
}
