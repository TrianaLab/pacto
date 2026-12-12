/*
Copyright 2026 TrianaLab.

Licensed under the MIT License.
See LICENSE file in the project root for full license text.
*/

package delivery

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"time"

	authorizationv1 "k8s.io/api/authorization/v1"
	"sigs.k8s.io/controller-runtime/pkg/client"

	"github.com/trianalab/pacto/v4/pkg/delivery"
	"github.com/trianalab/pacto/v4/pkg/deliveryrecord"
	"github.com/trianalab/pacto/v4/pkg/ocireferrer"
	"github.com/trianalab/pacto/v4/pkg/signing"

	"oras.land/oras-go/v2/registry/remote/errcode"
)

// ladderReads is what the ladder reads keep across passes: what each ladder record manifest names, the records
// that never count, and the last ladder read in full. The zero value is ready; the pass lock guards it.
type ladderReads struct {
	records deliveryrecord.Reader
	last    ladderRead
}

// ladderReader reads and verifies the ladder records of this cluster: the records repository, the approver
// signers, the declared ladder and the client the approve reviews go through, over the reads it keeps.
type ladderReader struct {
	client     client.Client
	repository string
	options    ocireferrer.Options
	policy     delivery.ClassPolicy
	clusterID  string
	ladder     []string // the declared ladder, EnvironmentReconciler.Ladder
	reads      *ladderReads
}

// ladderReader is the reconciler's ladder reader, over its own fields and the reads it keeps.
func (r *EnvironmentReconciler) ladderReader() ladderReader {
	return ladderReader{client: r.Client, repository: r.LadderRepository, options: r.RecordOptions, policy: r.Policy,
		clusterID: r.ClusterID, ladder: r.Ladder, reads: &r.ladderReads}
}

// ladderRead is the confirmed installation ladder one read of the ladder
// records gave: the confirmed rungs and the record they come from, notes on
// the records that did not count, and why the read is partial ("" when not).
type ladderRead struct {
	rungs  []delivery.LadderRung
	from   *delivery.VerifiedLadder
	notes  []string
	unread string
}

// readLadder reads the ladder records of this cluster from LadderRepository,
// verifies each under an approver signer, maps its certificate to a person and
// asks the apiserver whether that person may approve environmentladders. The
// newest counted record by verified signing time confirms the ladder. A
// listing or review that fails keeps the last ladder, partial, since an
// unread newer record may have dropped a rung. A record that can never count
// (it does not verify, is signed by an agent or another identity than it
// names, names another cluster or is older than the one that counts) is
// rejected, so it never takes the record bound again.
func (r ladderReader) readLadder(ctx context.Context) ladderRead {
	switch {
	case r.repository == "":
		return ladderRead{}
	case len(r.policy.Signers) == 0:
		return ladderRead{notes: []string{"no approver signer is configured (delivery.identities.signers), so no ladder record counts"}}
	}
	stream := delivery.LadderStream(r.clusterID)
	repo, err := ocireferrer.Open(r.repository, r.options)
	var recs []deliveryrecord.Fetched
	var cut bool
	var forks []string
	if err == nil {
		rctx, cancel := delivery.WithRegistryTimeout(ctx)
		defer cancel()
		recs, cut, forks, err = r.reads.records.ListLadder(rctx, repo, r.clusterID)
	}
	if nameUnknown(err) {
		err = nil // no ladder record was ever written: read in full, with none
	}
	if err != nil {
		return r.keepLast("the ladder records: " + err.Error())
	}
	var counted []delivery.VerifiedLadder
	notes := slices.Clone(forks)
	for _, f := range recs {
		v, why := r.openLadder(f)
		if why != "" {
			r.reads.records.Reject(stream, delivery.PredicateEnvironmentLadder, f.Manifest)
			notes = append(notes, why)
			continue
		}
		allowed, err := r.environmentLadderReview(ctx, v.User)
		if err != nil {
			return r.keepLast("whether " + v.User + " may approve environmentladders: " + err.Error())
		}
		if !allowed {
			notes = append(notes, "a ladder record by "+v.User+" was not counted: "+v.User+" may not approve environmentladders")
			continue
		}
		counted = append(counted, v)
	}
	lr := ladderRead{}
	var note string
	lr.rungs, lr.from, note = delivery.ConfirmedLadder(counted, r.clusterID, r.ladder)
	for _, v := range counted {
		if v.SignedAt.Before(lr.from.SignedAt) {
			r.reads.records.Reject(stream, delivery.PredicateEnvironmentLadder, v.Ref)
		}
	}
	lr.notes = slices.DeleteFunc(append(notes, note), func(s string) bool { return s == "" })
	r.reads.last = lr
	if cut {
		lr.unread = fmt.Sprintf("more than %d ladder records; the newest may not have been read", delivery.MaxLadderRecords)
	}
	return lr
}

// nameUnknown reports whether err is the registry answering that the
// repository does not exist (NAME_UNKNOWN): nothing was ever written there.
// Any other not found, such as a blob, stays an error.
func nameUnknown(err error) bool {
	var resp *errcode.ErrorResponse
	return errors.As(err, &resp) && slices.ContainsFunc(resp.Errors, func(e errcode.Error) bool { return e.Code == errcode.ErrorCodeNameUnknown })
}

// keepLast is the last ladder read in full, partial because of why.
func (r ladderReader) keepLast(why string) ladderRead {
	lr := r.reads.last
	lr.unread = why
	return lr
}

// openLadder opens f, a ladder record, under the approver signer whose issuer
// its certificate names, and maps the certificate to the user it speaks for.
// why says why the record can never count: it does not verify, names another
// cluster, is signed by an agent or by another identity than the one it
// names; "" when it may.
func (r ladderReader) openLadder(f deliveryrecord.Fetched) (delivery.VerifiedLadder, string) {
	var signer delivery.PublisherIdentity
	st, at, err := delivery.OpenLadderRecord(f.Bundle, func(b []byte) (time.Time, error) {
		var errs []error
		for _, s := range r.policy.Signers {
			id, t, err := signing.VerifyPerson(b, s.Issuer, s.TrustedRoot)
			if err == nil {
				signer = id
				return t, nil
			}
			errs = append(errs, err)
		}
		return time.Time{}, errors.Join(errs...)
	})
	if err != nil {
		return delivery.VerifiedLadder{}, "a ladder record was not counted: " + err.Error()
	}
	id, source, err := delivery.ApproverIdentity(signer.Issuer, signer.Subject, r.policy)
	if code, why := delivery.KeylessRefusal(id, source); err == nil && code != "" {
		err = errors.New(why)
	}
	switch {
	case err != nil:
	case st.Predicate.ClusterID != r.clusterID:
		err = fmt.Errorf("it confirms the installation ladder of cluster %s", st.Predicate.ClusterID)
	case st.Predicate.Signer.Issuer != signer.Issuer || st.Predicate.Signer.Subject != signer.Subject:
		err = fmt.Errorf("it names the signer %s but is signed by %s", st.Predicate.Signer.Subject, signer.Subject)
	}
	if err != nil {
		return delivery.VerifiedLadder{}, "a ladder record signed by " + signer.Subject + " was not counted: " + err.Error()
	}
	return delivery.VerifiedLadder{Record: st.Predicate, User: id.User, Ref: f.Manifest, SignedAt: at}, ""
}

// environmentLadderResource is the virtual resource a person needs approve on
// to confirm the installation ladder: no CRD serves it.
var environmentLadderResource = authorizationv1.ResourceAttributes{
	Group: "delivery.pacto.trianalab.io", Resource: "environmentladders", Verb: "approve"}

// environmentLadderReview asks the apiserver whether user, with no groups (a
// certificate names none, and a record's claims are never asked), may approve
// environmentladders. A review the authorizers could not evaluate is an
// error, never a refusal or a grant. No answer is cached.
// ponytail: one review per counted record per pass, at most
// MaxLadderRecords; cache by user for a minute if reviews load the apiserver.
func (r ladderReader) environmentLadderReview(ctx context.Context, user string) (bool, error) {
	return reviewUser(ctx, r.client, user, environmentLadderResource)
}
