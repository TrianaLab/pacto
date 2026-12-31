package fleet

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"maps"
	"regexp"
	"slices"
	"strings"
	"time"

	"github.com/trianalab/pacto/v5/pkg/contract"
	"github.com/trianalab/pacto/v5/pkg/diff"
	"github.com/trianalab/pacto/v5/pkg/validation"
)

// notServiceName matches every character a service name may not hold.
var notServiceName = regexp.MustCompile(`[^a-z0-9-]`)

// ServiceName is the service name k's own contract takes when no contract
// stands for it (its inferred contract, a first claim): the last identity
// segment, every character outside [a-z0-9-] replaced by "-", trimmed of
// dashes and capped at 63 characters.
func (k ExternalKey) ServiceName() string {
	seg := string(k)[strings.LastIndexByte(string(k), '/')+1:]
	name := strings.Trim(notServiceName.ReplaceAllString(seg, "-"), "-")
	if len(name) > 63 {
		name = strings.TrimRight(name[:63], "-")
	}
	return name
}

// Standing is the contract that already stands for the outside system k in
// s: the service whose claim s shows, else its vendor's contract, else the
// first by key that its identity or a catalog alias names (see
// [aliasServices]); nil when none does or s holds no record of k. A claim of
// k continues it: one entity, one name, one version series.
func (s *FleetSnapshot) Standing(k ExternalKey) *ServiceRecord {
	if s == nil || s.Externals[k] == nil {
		return nil
	}
	rec := s.Externals[k]
	keys := slices.Sorted(maps.Keys(aliasServices(s, rec)))
	keys = append([]ServiceKey{claimService(rec), vendorService(rec)}, keys...)
	for _, key := range keys {
		if svc := s.Services[key]; svc != nil {
			return svc
		}
	}
	return nil
}

// ClaimName is the service name a claim of k publishes under when the
// person names none: the contract that stands for k ([FleetSnapshot.Standing]),
// else k's own name ([ExternalKey.ServiceName]).
func (s *FleetSnapshot) ClaimName(k ExternalKey) string {
	if svc := s.Standing(k); svc != nil {
		return svc.Name
	}
	return k.ServiceName()
}

// ClaimContinuation is a claim that continues the contract standing for an
// outside system ([ContinueClaim]).
type ClaimContinuation struct {
	// Raw is the claim's pacto.yaml, still at the baseline's version, and
	// Contract its parse.
	Raw      []byte
	Contract *contract.Contract
	// Version is the version the claim publishes as: the next over the
	// baseline ([diff.NextVersion], the one version rule).
	Version string
	// Note says in plain words that the claim migrates the baseline to the
	// current pactoVersion; "" when the baseline is current.
	Note string
}

// ContinueClaim is the claim of the outside system k for owner that
// continues base, the newest revision of the contract standing for k: base's
// pacto.yaml raised to the current pactoVersion by the migration pacto
// migrate runs ([contract.Upgrade], judged by [validation.UpgradeCheck] at
// now), describing k and owned by owner. A baseline the migration cannot
// raise is an error: a claim never publishes below the current pactoVersion.
func ContinueClaim(ctx context.Context, base *contract.Bundle, k ExternalKey, owner contract.Owner, now time.Time) (ClaimContinuation, error) {
	svc := base.Contract.Service
	up, err := contract.Upgrade(base.RawYAML, contract.Current(), validation.UpgradeCheck(ctx, base.FS, nil, now))
	if err == nil && up.Kept != nil {
		err = errors.New(up.Change())
	}
	if err != nil {
		return ClaimContinuation{}, fmt.Errorf("the baseline %s %s cannot be migrated to pactoVersion %s: %w", svc.Name, svc.Version, contract.Current(), err)
	}
	// ponytail: base parsed as a contract, so its service is a mapping and
	// the edited document still parses.
	raw, _ := contract.SetServiceExternal(up.Raw, string(k))
	raw, _ = contract.SetServiceOwner(raw, owner)
	c, _ := contract.Parse(bytes.NewReader(raw))
	out := ClaimContinuation{Raw: raw, Contract: c}
	out.Version, _, _ = diff.NextVersion(ctx, base, &contract.Bundle{Contract: c, RawYAML: raw, FS: base.FS}, svc.Version)
	if up.To != up.From {
		out.Note = fmt.Sprintf("the baseline %s %s is at pactoVersion %s; this claim migrates it to %s", svc.Name, svc.Version, up.From, up.To)
	}
	return out, nil
}

// ServedOwners is the owner key (contract.Owner.KeyString) s serves for each
// service by name: the one owner lookup every writer of an audit record that
// holds a fleet stamps a record's owner with (ociindex.Record).
func (s *FleetSnapshot) ServedOwners() map[string]string {
	out := map[string]string{}
	if s == nil {
		return out
	}
	for _, sv := range s.Services {
		if k := sv.Owner.KeyString(); k != "" {
			out[sv.Name] = k
		}
	}
	return out
}
