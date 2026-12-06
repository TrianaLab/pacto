package main

import (
	"context"
	"fmt"
	"strings"

	"github.com/trianalab/pacto/v4/pkg/adapterkit"
	"github.com/trianalab/pacto/v4/pkg/contract"
	"github.com/trianalab/pacto/v4/pkg/publish"
)

// attachProof attaches, signed by s, the conformance proof of the adapter
// repo@digest in the registry at host: the kit's static leg over the
// adapter and the interface its implements ref pins, read through host
// whatever registry host the ref names, as a CI workflow that tests an
// adapter attests it. A static leg that refuses the adapter attaches
// nothing.
func attachProof(ctx context.Context, reg *publish.Client, s publish.Signer, host, repo, digest string) error {
	ab, err := reg.Pull(ctx, host+"/"+repo+"@"+digest)
	if err != nil {
		return err
	}
	if ab.Contract.Service.Implements == nil {
		return fmt.Errorf("%s implements no interface", repo)
	}
	iref := contract.TrimOCIScheme(ab.Contract.Service.Implements.Ref)
	irepo, _, idigest := contract.SplitOCIRef(iref)
	if idigest == "" {
		return fmt.Errorf("%s: its implements ref %s pins no digest", repo, iref)
	}
	_, path, _ := strings.Cut(irepo, "/") // the ref's own registry host, read through host
	ib, err := reg.Pull(ctx, host+"/"+path+"@"+idigest)
	if err != nil {
		return err
	}
	rep := adapterkit.Static(adapterkit.Bundle{Ref: irepo + "@" + idigest, Contract: ib.Contract, Files: adapterkit.FilesOf(ib.FS)},
		adapterkit.Bundle{Ref: host + "/" + repo + "@" + digest, Contract: ab.Contract, Files: adapterkit.FilesOf(ab.FS)})
	if len(rep.Refusals) > 0 {
		r := rep.Refusals[0]
		return fmt.Errorf("%s: the static leg refuses it: [%s] %s %s", repo, r.Code, r.Path, r.Message)
	}
	return publish.AttachConformance(ctx, reg, s, host+"/"+repo, digest, adapterkit.Proof{Interface: rep.Interface, Core: rep.Core,
		Adapter: rep.Adapter, Kit: adapterkit.KitVersion, Serves: rep.Serves, Narrows: rep.Narrows, Guarantees: rep.Guarantees})
}
