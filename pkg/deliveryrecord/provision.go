package deliveryrecord

import (
	"cmp"
	"context"
	"fmt"
	"slices"

	"oras.land/oras-go/v2/registry/remote"

	"github.com/trianalab/pacto/v4/pkg/delivery"
	"github.com/trianalab/pacto/v4/pkg/ocireferrer/capabilities"
	"github.com/trianalab/pacto/v4/pkg/refusal"
)

// Provision intents live on one stream per cluster
// ([delivery.ProvisionIntentStream]), what a member hands a hub on one stream
// per member ([delivery.ProvisionHandoffStream]) and provision refusals on one stream
// per service ([delivery.ProvisionRefusalStream]), in the recorder's streams
// repository, written like apply refusals.

// MaxProvisionIntents bounds how many provision intents ListProvisionIntents
// returns at once.
const MaxProvisionIntents = 50

// MaxProvisionRefusals bounds how many provision refusals of a service
// ListProvisionRefusals reads.
const MaxProvisionRefusals = 20

// PushProvisionIntent writes bundle, a signed provision intent
// (delivery.SignProvisionIntent), on its stream (Stream) in repo in mode,
// and returns where it is. The stream's anchor must exist.
func PushProvisionIntent(ctx context.Context, repo *remote.Repository, mode capabilities.ReferrersMode, bundle []byte) (string, error) {
	st, _, err := delivery.OpenProvisionIntent(bundle, func(string, int64, []byte) error { return nil }) // its own signer made it
	if err != nil {
		return "", err
	}
	return Push(ctx, repo, st.Predicate.Stream(), mode, delivery.PredicateProvisionIntent, bundle,
		map[string]string{AnnUID: st.Predicate.Record})
}

// SignedProvisionIntent is one provision intent read back and verified.
type SignedProvisionIntent struct {
	// ID is the intent's id: the sha256 of its signed payload.
	ID string `json:"id"`
	// Manifest is the digest of the manifest that carried it.
	Manifest string                   `json:"manifest"`
	Intent   delivery.ProvisionIntent `json:"intent"`
}

// ListProvisionIntents reads the provision intents of stream (an intent
// stream or a hand-off stream) from repo with a seq above afterSeq: oldest first, at most MaxProvisionIntents, and
// only the run with no seq missing from the oldest on. An intent is read
// only when verify accepts it as a record of that stream at its seq
// and its changes hash to its plan digest; any other, and any at or below
// afterSeq, is rejected and never takes the bound again, so afterSeq must
// only grow for one Reader. gap is true when the oldest one read is past
// afterSeq + 1: an intent is missing, or the listing bound hid it. A listing
// or fetch failure is an error, never no intent.
func (r *Reader) ListProvisionIntents(ctx context.Context, repo *remote.Repository, stream string, verify delivery.Verifier, afterSeq int64) (intents []SignedProvisionIntent, gap bool, err error) {
	for {
		fetched, cut, err := r.ListPredicate(ctx, repo, stream, delivery.PredicateProvisionIntent, "", MaxProvisionIntents)
		if err != nil {
			return nil, false, err
		}
		for _, f := range fetched {
			st, id, err := delivery.OpenProvisionIntent(f.Bundle, verify)
			if err != nil || st.Predicate.Stream() != stream || st.Predicate.Seq <= afterSeq {
				r.Reject(stream, delivery.PredicateProvisionIntent, f.Manifest)
				continue
			}
			intents = append(intents, SignedProvisionIntent{ID: id, Manifest: f.Manifest, Intent: st.Predicate})
		}
		if len(intents) > 0 || !cut {
			break
		}
	}
	slices.SortFunc(intents, func(a, b SignedProvisionIntent) int { return cmp.Compare(a.Intent.Seq, b.Intent.Seq) })
	for i := 1; i < len(intents); i++ {
		if intents[i].Intent.Seq != intents[i-1].Intent.Seq+1 {
			intents = intents[:i]
			break
		}
	}
	return intents, len(intents) > 0 && intents[0].Intent.Seq > afterSeq+1, nil
}

// PushProvisionRefusal writes bundle, a signed provision refusal
// (delivery.SignProvisionRefusal), on its service's stream in repo in mode,
// and returns where it is. The stream's anchor must exist.
func PushProvisionRefusal(ctx context.Context, repo *remote.Repository, mode capabilities.ReferrersMode, bundle []byte) (string, error) {
	st, _, err := delivery.OpenProvisionRefusal(bundle, func([]byte) error { return nil }) // its own signer made it
	if err != nil {
		return "", err
	}
	return Push(ctx, repo, delivery.ProvisionRefusalStream(st.Predicate.Service), mode, delivery.PredicateProvisionRefusal, bundle, nil)
}

// ProvisionRefusal is one provision refusal read back and verified.
type ProvisionRefusal struct {
	// ID is the refusal's id: the sha256 of its signed payload.
	ID string `json:"id"`
	// Manifest is the digest of the manifest that carried it.
	Manifest string                    `json:"manifest"`
	Refusal  delivery.ProvisionRefusal `json:"refusal"`
}

// Refusals are the refusals p records, one per code.
func (p ProvisionRefusal) Refusals() []*refusal.Refusal { return p.Refusal.Refusals() }

// ProvisionRefusalListing is a service's provision refusals, newest first,
// one per operation. Unreadable names every refusal that could not be used,
// with why; Cut says more were attached than MaxProvisionRefusals.
type ProvisionRefusalListing struct {
	Refusals   []ProvisionRefusal `json:"refusals"`
	Unreadable []string           `json:"unreadable,omitempty"`
	Cut        bool               `json:"cut,omitempty"`
}

// ListProvisionRefusals reads the newest MaxProvisionRefusals provision
// refusals of svc from repo and keeps the newest per operation. A refusal is
// listed only when verify accepts its signature and it names svc; any other
// is unreadable and never takes the bound again. A listing or fetch failure
// is an error: the registry could not be read, which is never the same as no
// refusal.
func (r *Reader) ListProvisionRefusals(ctx context.Context, repo *remote.Repository, svc delivery.ServiceRef, verify func([]byte) error) (ProvisionRefusalListing, error) {
	stream := delivery.ProvisionRefusalStream(svc)
	fetched, cut, err := r.ListPredicate(ctx, repo, stream, delivery.PredicateProvisionRefusal, "", MaxProvisionRefusals)
	if err != nil {
		return ProvisionRefusalListing{}, err
	}
	out := ProvisionRefusalListing{Refusals: []ProvisionRefusal{}, Cut: cut}
	for _, f := range fetched {
		st, id, err := delivery.OpenProvisionRefusal(f.Bundle, verify)
		why := ""
		switch {
		case err != nil:
			why = err.Error()
		case st.Predicate.Service != svc:
			why = fmt.Sprintf("names service %q, read from the provision refusals of %q", st.Predicate.Service.Name, svc.Name)
		}
		if why != "" {
			r.Reject(stream, delivery.PredicateProvisionRefusal, f.Manifest)
			out.Unreadable = append(out.Unreadable, f.Manifest+": "+why)
			continue
		}
		out.Refusals = append(out.Refusals, ProvisionRefusal{ID: id, Manifest: f.Manifest, Refusal: st.Predicate})
	}
	slices.SortStableFunc(out.Refusals, func(a, b ProvisionRefusal) int { return cmp.Compare(b.Refusal.At, a.Refusal.At) })
	seen := map[[3]string]bool{}
	out.Refusals = slices.DeleteFunc(out.Refusals, func(a ProvisionRefusal) bool {
		k := [3]string{a.Refusal.Namespace, a.Refusal.Stage, a.Refusal.Operation}
		dup := seen[k]
		seen[k] = true
		return dup
	})
	return out, nil
}
