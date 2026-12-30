package block

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"path"
	"strconv"
	"time"

	mmsemver "github.com/Masterminds/semver/v3"

	"github.com/trianalab/pacto/v5/pkg/refusal"
	"github.com/trianalab/pacto/v5/pkg/semver"
	"github.com/trianalab/pacto/v5/pkg/words"
)

// Consumer is one place that uses a block, as the consumers detail names
// it: a service (in an environment) or a place named otherwise, the
// revision of the block it was made from when the kind records one, and
// whether that revision is older than the one read.
type Consumer struct {
	Service     string `json:"service,omitempty"`
	Environment string `json:"environment,omitempty"`
	Place       string `json:"place,omitempty"`
	Revision    string `json:"revision,omitempty" doc:"The block's version the consumer was made from, when the kind records it (a golden path's service.origin)"`
	Behind      bool   `json:"behind,omitempty" doc:"The consumer's revision is older than the block's version read"`
}

// ConsumersDetail is one page of what uses a block, as pacto block get
// --detail consumers, pacto_block_get {detail: consumers} and GET
// /api/block/get?detail=consumers answer it. A use the caller may not see
// is counted in Hidden, never named; uses that could not be read make it
// partial with no consumer listed, never "nothing uses it", and uses read
// in part list those read, partial with the reason.
type ConsumersDetail struct {
	Consumers    []Consumer `json:"consumers"`
	Hidden       int        `json:"hidden" doc:"The uses you may not see, counted and never named"`
	Next         string     `json:"next,omitempty" doc:"The cursor of the next page; absent on the last one"`
	AsOf         string     `json:"asOf"`
	Completeness string     `json:"completeness" enum:"complete,partial" doc:"partial when what uses the block could not be read: the list is then unknown, never empty"`
	Partial      string     `json:"partial,omitempty" doc:"What was not read, when completeness is partial"`
}

// Consumers is one page of what uses the block r pins, in every revision
// of its repository, read by its kind's in-use rule. visible, when set,
// says whether the caller may see a service or a place: a use it may not
// see is counted, never named.
func (k *Kernel) Consumers(ctx context.Context, r Ref, page Page, visible func(Use) bool, now time.Time) (ConsumersDetail, error) {
	b, rerr := k.resolve(ctx, r)
	if rerr != nil {
		return ConsumersDetail{}, rerr
	}
	out := ConsumersDetail{Consumers: []Consumer{}, AsOf: now.UTC().Format(time.RFC3339), Completeness: completenessComplete}
	uses, partial, read := k.consumerUses(ctx, b.Kind, r.Repo)
	if partial != "" {
		out.Completeness, out.Partial = completenessPartial, partial
	}
	if !read {
		return out, nil
	}
	var all []Consumer
	for _, u := range uses {
		if u.Hidden || visible != nil && !visible(u) {
			out.Hidden++
			continue
		}
		all = append(all, Consumer{Service: u.Service, Environment: u.Environment, Place: u.Place, Revision: u.Revision,
			Behind: u.Revision != "" && semver.Compare(u.Revision, b.Ref.Version) < 0})
	}
	start, err := strconv.Atoi(cmp.Or(page.Cursor, "0"))
	if err != nil || start < 0 || start > len(all) {
		return ConsumersDetail{}, refusal.New(refusal.ArgumentInvalid, "cursor",
			fmt.Sprintf("The argument cursor %q is no position in these %s: pass the next a page answered", page.Cursor, words.Count(len(all), "consumer", "consumers")))
	}
	if page.Limit <= 0 || page.Limit > MaxListPage {
		page.Limit = MaxListPage
	}
	out.Consumers = append(out.Consumers, all[start:min(start+page.Limit, len(all))]...)
	if end := start + page.Limit; end < len(all) {
		out.Next = strconv.Itoa(end)
	}
	return out, nil
}

// consumerUses is what uses any revision of repo (no version: who uses any
// revision, not who would break on a retire) by kind's in-use rule, what
// was not read ("" when whole), and whether any use was read.
func (k *Kernel) consumerUses(ctx context.Context, kind Kind, repo string) ([]Use, string, bool) {
	spec := specOf(kind)
	if spec.InUse == nil {
		return nil, "Pacto cannot read what uses a " + string(kind) + " block yet", false
	}
	uses, err := spec.InUse(ctx, k, Ref{Repo: repo})
	var pu *PartialUses
	switch {
	case errors.As(err, &pu):
		return pu.Uses, "what uses " + repo + " was read in part: " + pu.Reason, true
	case err != nil:
		return nil, "what uses " + repo + " could not be read: " + err.Error(), false
	}
	return uses, "", true
}

// Published is one published version of a block, pinned to its digest.
type Published struct {
	Version string `json:"version"`
	Digest  string `json:"digest"`
	Ref     string `json:"ref"`
}

// HistoryDetail is one page of the published versions of a block's
// repository, newest first from the block read, and the digest of the
// repository's newest version, as pacto block get --detail history,
// pacto_block_get {detail: history} and GET /api/block/get?detail=history
// answer it.
type HistoryDetail struct {
	Versions     []Published `json:"versions"`
	Head         string      `json:"head,omitempty" doc:"The digest of the repository's newest version; differs from the block's when a newer one is published"`
	Next         string      `json:"next,omitempty" doc:"The cursor of the next page; absent on the last one"`
	AsOf         string      `json:"asOf"`
	Completeness string      `json:"completeness" enum:"complete,partial" doc:"partial when the registry could not be read whole: older versions are then unknown"`
	Partial      string      `json:"partial,omitempty" doc:"What was not read, when completeness is partial"`
}

// MaxHistoryPage is the most versions one history page reads.
// ponytail: each version is one registry tag listing and one manifest read
// (Resolver.Previous); a Resolver that lists versions with digests in one
// read lifts this.
const MaxHistoryPage = 20

// History is one page of the published versions of the repository of the
// block r pins: from the block itself, or below the version page.Cursor
// names, newest first.
func (k *Kernel) History(ctx context.Context, r Ref, page Page, now time.Time) (HistoryDetail, error) {
	b, rerr := k.resolve(ctx, r)
	if rerr != nil {
		return HistoryDetail{}, rerr
	}
	if page.Cursor != "" {
		if _, err := mmsemver.NewVersion(page.Cursor); err != nil {
			return HistoryDetail{}, refusal.New(refusal.ArgumentInvalid, "cursor", fmt.Sprintf("The argument cursor %q is no version: pass the next a page answered", page.Cursor))
		}
	}
	if page.Limit <= 0 || page.Limit > MaxHistoryPage {
		page.Limit = MaxHistoryPage
	}
	out := HistoryDetail{Versions: []Published{}, AsOf: now.UTC().Format(time.RFC3339), Completeness: completenessComplete}
	partial := func(what string, err error) {
		out.Completeness, out.Partial = completenessPartial, cmp.Or(out.Partial, what+": "+err.Error())
	}
	head, err := k.o.Registry.Head(ctx, r.Repo)
	if err != nil {
		partial("the newest version of "+r.Repo, err)
	}
	out.Head = head
	at := Ref{Repo: r.Repo, Version: b.Ref.Version, Digest: cmp.Or(b.Ref.Digest, r.Digest)}
	if page.Cursor != "" {
		if at, err = k.o.Registry.Previous(ctx, Ref{Repo: r.Repo, Version: page.Cursor}); err != nil {
			partial("the versions below "+page.Cursor, err)
			return out, nil
		}
	}
	for at.Digest != "" {
		if len(out.Versions) == page.Limit {
			out.Next = out.Versions[len(out.Versions)-1].Version
			break
		}
		out.Versions = append(out.Versions, Published{Version: at.Version, Digest: at.Digest, Ref: at.String()})
		if at, err = k.o.Registry.Previous(ctx, at); err != nil {
			partial("the versions below "+out.Versions[len(out.Versions)-1].Version, err)
			break
		}
	}
	return out, nil
}

// UseIn says whether a use is in a caller's view, given the bundle
// repositories that view holds: a service whose repository is one of them.
// A place, or a service no such repository is named after, is not: it is
// counted, never named.
// ponytail: matches a service by its repository's last segment, the name
// Pacto publishes a service under; a use carrying its repository lifts it.
func UseIn(repos map[string]bool) func(Use) bool {
	names := map[string]bool{}
	for repo := range repos {
		names[path.Base(repo)] = true
	}
	return func(u Use) bool { return u.Service != "" && names[u.Service] }
}
