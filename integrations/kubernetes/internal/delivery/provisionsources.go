/*
Copyright 2026 TrianaLab.

Licensed under the MIT License.
See LICENSE file in the project root for full license text.
*/

package delivery

import (
	"context"
	"fmt"
	"io"
	"net/http"
	"slices"
	"strings"

	"github.com/trianalab/pacto/v4/pkg/contract"
	"github.com/trianalab/pacto/v4/pkg/delivery"
	"github.com/trianalab/pacto/v4/pkg/evidenceingest"
	"github.com/trianalab/pacto/v4/pkg/fleet"
	"github.com/trianalab/pacto/v4/pkg/publish"
	"github.com/trianalab/pacto/v4/pkg/signing"
)

// maxTargetsBody bounds one read of the Evidence Server's targets
// projection.
const maxTargetsBody = 16 << 20

// Offerings is Cluster.Offerings: who signed the offering each reference
// names, judged as NewestAccepted judges a version (the rule or the verified
// policy). A reference with no digest is not checked; a signature that
// cannot be read is unknown, never refused.
//
// ponytail: no service is named, so a person's per-service pin never
// accepts an offering; name the offering's service if pinned offerings are
// needed.
func (p *Publishers) Offerings(ctx context.Context, refs []string) []delivery.OfferingRevision {
	reg := p.Reg()
	b := p.basisFor(ctx, reg, "", delivery.ServiceRef{}, nil)
	tm, rootErr := p.root()
	out := make([]delivery.OfferingRevision, 0, len(refs))
	for _, ref := range refs {
		o := delivery.OfferingRevision{Ref: ref}
		repo, digest, ok := strings.Cut(contract.TrimOCIScheme(ref), "@")
		switch {
		case !ok:
			o.Err = ref + " pins no digest"
		case rootErr != nil:
			o.Digest = digest
			o.Signature = &fleet.BundleProvenance{Signature: fleet.BundleSignature{Status: fleet.SignatureUnknown,
				Reason: "Sigstore's trusted root could not be fetched (" + rootErr.Error() + ")"}}
		default:
			o.Digest = digest
			signers, err := p.signersOf(ctx, reg, tm, repo, digest)
			signers = slices.Clone(signers)
			for i := range signers {
				signers[i] = delivery.Classified(signers[i], b.classes)
			}
			v := b.unknownIfDegraded(publish.JudgeRead(digest, signers, err, delivery.ServiceRef{}, "", b.rules, b.source, b.pins, nil))
			sig := signing.BundleSignatureFor(v, "")
			sig.Reason = v.Reason
			o.Signature = &fleet.BundleProvenance{Signature: sig}
		}
		out = append(out, o)
	}
	return out
}

// EvidenceProvisioned is a Cluster.Provisioned reading the provisioning
// reports of the Evidence Server at url from its targets projection. A
// server it cannot read, or one that reads in part, says why: the reports
// are then unread or partial, never a complete empty answer.
func EvidenceProvisioned(url string, c *http.Client) func(ctx context.Context) ([]fleet.RawProvisioning, string) {
	return func(ctx context.Context) ([]fleet.RawProvisioning, string) {
		data, err := getTargets(ctx, c, strings.TrimRight(url, "/")+evidenceingest.TargetsPath)
		if err != nil {
			return nil, "the Evidence Server " + url + " could not be read (" + err.Error() + ")"
		}
		col, err := evidenceingest.TargetsCollection("evidence", data)
		if err != nil {
			return nil, "the Evidence Server " + url + " answered what Pacto cannot read (" + err.Error() + ")"
		}
		why := make([]string, 0, len(col.Limitations))
		for _, l := range col.Limitations {
			why = append(why, l.Message)
		}
		return col.Provisioning, strings.Join(why, "; ")
	}
}

// getTargets GETs u and returns its body, bounded; any status but 200 is an
// error.
func getTargets(ctx context.Context, c *http.Client, u string) ([]byte, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u, nil)
	if err != nil {
		return nil, err
	}
	resp, err := c.Do(req)
	if err != nil {
		return nil, err
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("status %d", resp.StatusCode)
	}
	return io.ReadAll(io.LimitReader(resp.Body, maxTargetsBody))
}
