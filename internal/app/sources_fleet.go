package app

import (
	"cmp"
	"context"
	"errors"
	"net"
	"net/http"
	"net/url"
	"os"
	"path"
	"slices"
	"strings"
	"time"

	"github.com/trianalab/pacto/v5/internal/fleetsrc"
	"github.com/trianalab/pacto/v5/pkg/block"
	"github.com/trianalab/pacto/v5/pkg/contract"
	"github.com/trianalab/pacto/v5/pkg/delivery"
	"github.com/trianalab/pacto/v5/pkg/fleet"
	"github.com/trianalab/pacto/v5/pkg/netguard"
	"github.com/trianalab/pacto/v5/pkg/publish"
	"github.com/trianalab/pacto/v5/pkg/refusal"
)

// sourceKindDataSources is the kind of the fleet source whose rows are the
// data source instances an installation's registry holds.
const sourceKindDataSources = "data-sources"

// installedSources are the fleet sources the data source blocks under each
// --discover registry declare: one advisory source whose rows are the
// instances, an existing applier overlap an ApplierOverlap limitation on
// both rows, and one OpenCost source per cost instance and one child
// source per pacto-installation instance. A registry with no pacto-sources
// adds nothing; an unreadable one is an advisory source that says so,
// never an empty list.
//
// Only an instance whose signature verifies under the installation's trust
// (heldSources), whose URL the installation's sources.allowedHosts lists
// and whose federation token is bound to that host is read: anyone else is
// a row with the limitation that held it (p12-independent F22), since any
// writer to <registry>/pacto-sources could have put it there.
//
// ponytail: a registry cost source is read with no token (its secretKeyRef
// needs the operator to mount it); mount the Secret when an OpenCost behind
// auth matters.
func (s *Service) installedSources(ctx context.Context, opts FleetOptions) []fleet.Source {
	if len(opts.Discover) == 0 {
		return nil
	}
	facts, identity := BlockCallerOf(ctx).Facts, ""
	if cfg := s.InstallationConfig(opts.Detected); cfg != nil {
		d, st := cfg(ctx)
		if d != nil {
			identity = d.Identity
		}
		if !facts.Read {
			facts = InstallationFacts(d, st)
		}
	}
	var out []fleet.Source
	for i, registry := range opts.Discover {
		id := sourceID(sourceKindDataSources, i, len(opts.Discover))
		repo := path.Join(registry, sourcesRepo)
		all, _, err := s.sourceInstances(ctx, repo)
		at := s.env().now()
		col := &fleet.Collection{Advisory: true}
		switch {
		case err != nil:
			col.State = &fleet.SourceState{Status: fleet.SourceUnavailable, ObservedAt: &at,
				Error: &fleet.SourceError{Code: "SOURCES_UNREAD", Message: "the data sources in " + repo + " could not be read"}}
		case len(all) == 0:
			continue
		default:
			held := s.heldSources(ctx, opts, facts, repo, all)
			col.Providers = instanceRows(all, repo, at, held)
			out = append(out, s.costSources(all, opts.OpenCost, facts, held)...)
			out = append(out, s.childSources(all, identity, facts, held)...)
		}
		out = append(out, fleet.NewMemorySource(id, sourceKindDataSources, col))
	}
	return out
}

// ApplierSources reads the data source instances under each registry's
// pacto-sources (the --discover registries the fleet reads them from), for
// the applier overlaps a delivery status row names; nil with no registry.
func (s *Service) ApplierSources(registries []string) func(context.Context) ([]block.Source, error) {
	if len(registries) == 0 {
		return nil
	}
	return func(ctx context.Context) ([]block.Source, error) {
		var out []block.Source
		for _, registry := range registries {
			all, _, err := s.sourceInstances(ctx, path.Join(registry, sourcesRepo))
			if err != nil {
				return nil, err
			}
			out = append(out, all...)
		}
		return out, nil
	}
}

// heldSources are the instances of all this installation does not read,
// by name, each with why: a signature no person the installation signer
// policy allows and no publisher blocks.publishers names for kind source
// verifies (BlockSignatureUnverified), a URL sources.allowedHosts does not
// list (HostNotAllowed, also when the settings were not read), or a
// federation token not bound to the source's host.
func (s *Service) heldSources(ctx context.Context, opts FleetOptions, facts block.Facts, repo string, all []block.Source) map[string]fleet.Limitation {
	held := map[string]fleet.Limitation{}
	verified := s.sourceVerifier(ctx, opts, facts, repo)
	for _, src := range all {
		if !verified(src.Digest) {
			held[src.Name] = fleet.Limitation{Code: string(refusal.BlockSignatureUnverified), Message: "data source " + src.Name +
				" is not read: no signature on it verifies as a person the installation signer policy allows or a publisher blocks.publishers trusts for kind source"}
		} else if r := block.HostRefusal(src, facts); r != nil {
			held[src.Name] = fleet.Limitation{Code: string(r.Code), Message: "data source " + src.Name + " is not read: " + r.Message}
		} else if why := unboundToken(src); why != "" {
			held[src.Name] = fleet.Limitation{Code: string(refusal.HostNotAllowed), Message: "data source " + src.Name + " is not read: " + why}
		}
	}
	return held
}

// sourceVerifier reports whether the instance at repo@digest is signed by
// someone the installation trusts to publish data sources: a publisher
// blocks.publishers names with kind source (its key or keyless identity),
// or a person the installation signer policy takes through an entry whose
// repositories name repo (team ownership never covers a data source).
// Nothing read trusts nobody: unknown is never positive.
func (s *Service) sourceVerifier(ctx context.Context, opts FleetOptions, facts block.Facts, repo string) func(digest string) bool {
	caller := BlockCallerOf(ctx)
	caller.Facts = facts
	var policy *fleet.DeclarationSignerPolicy
	if opts.Provenance != nil {
		caller.Declare.Signing.TrustedRoot = cmp.Or(caller.Declare.Signing.TrustedRoot, opts.Provenance.TrustedRoot)
		policy = s.declarationSigners(ctx, opts)
	}
	var verifiers []publish.BundleVerifier
	if facts.Read && facts.Trust != nil {
		for _, p := range facts.Trust.Publishers {
			if slices.Contains(p.Kinds, block.KindSource) {
				if _, v, err := publisherVerifier(caller, p); err == nil {
					verifiers = append(verifiers, v)
				}
			}
		}
	}
	reg := s.store(caller.Declare)
	return func(digest string) bool {
		if slices.ContainsFunc(verifiers, func(v publish.BundleVerifier) bool { return verifyDigest(ctx, reg, v, repo, digest) == nil }) {
			return true
		}
		if policy == nil || policy.Unread != "" || len(policy.Signers) == 0 {
			return false
		}
		tm, err := declareRoot(caller.Declare.Signing.TrustedRoot)
		if err != nil {
			return false
		}
		signers, _ := publish.SignersOf(ctx, reg, tm, caller.Declare.Signing.TrustedRoot == "", repo, digest)
		// A data source has no owner team: only a signer entry whose
		// repositories name the repository it was verified at covers it,
		// so the entries naming none, which the owner policy's team
		// ownership would scope, are left out.
		named := *policy
		named.Signers = slices.DeleteFunc(slices.Clone(policy.Signers), func(e fleet.PersonSigner) bool { return len(e.Repositories) == 0 })
		return slices.ContainsFunc(signers, func(id delivery.PublisherIdentity) bool {
			return named.Covers(contract.InferredSigner{Subject: id.Subject, Issuer: id.Issuer}, fleet.DeclarationScope{Repository: contract.OCIRepository(repo)}) == ""
		})
	}
}

// instanceRows are one provider row per instance, as of at; an instance
// held is partial with the limitation that held it.
func instanceRows(all []block.Source, repo string, at time.Time, held map[string]fleet.Limitation) []fleet.Provider {
	rows := make([]fleet.Provider, len(all))
	for i, src := range all {
		rows[i] = fleet.Provider{ID: "source:" + src.Name, Name: src.Type(), Status: fleet.SourceAvailable, AsOf: &at,
			Evidence: "data source " + src.Name + " in " + repo + " at " + src.Digest, UsedFor: []string{"data-source"}}
		if l, ok := held[src.Name]; ok {
			rows[i].Status, rows[i].Limitations = fleet.SourcePartial, []fleet.Limitation{l}
		}
	}
	overlaps := block.Overlaps(all)
	for i := range rows {
		for _, r := range overlaps[all[i].Name] {
			rows[i].Status = fleet.SourcePartial
			rows[i].Limitations = append(rows[i].Limitations, fleet.Limitation{Code: string(r.Code), Message: r.Message})
		}
	}
	return rows
}

// costSources are the OpenCost sources of the cost instances in all. A
// --opencost source of the same name wins, and a URL the fleet would refuse
// or an instance held is left out (its row still lists it).
func (s *Service) costSources(all []block.Source, flags []fleetsrc.OpenCostSpec, facts block.Facts, held map[string]fleet.Limitation) []fleet.Source {
	var out []fleet.Source
	for _, src := range all {
		url, _ := src.Doc["url"].(string)
		currency, _ := src.Doc["currency"].(string)
		if _, h := held[src.Name]; h || src.Type() != "cost" || fleetsrc.CheckSourceURL("opencost", url) != nil ||
			slices.ContainsFunc(flags, func(f fleetsrc.OpenCostSpec) bool { return f.Name == src.Name }) {
			continue
		}
		out = append(out, fleetsrc.NewOpenCostSource(fleetsrc.OpenCostSpec{Name: src.Name, URL: url, Currency: currency}, guardedSourceClient(url, facts), s.env().now))
	}
	return out
}

// federationTokenEnv prefixes the env var that holds the fleet-read token a
// child installation minted for this parent: PACTO_FEDERATION_TOKEN_<NAME>,
// the instance name upper-cased with dashes as underscores. Never a flag or
// a registry value, so the token stays out of argv and the registry.
// federationHostEnv, PACTO_FEDERATION_HOST_<NAME>, is the host[:port] the
// person who set the token approved it for: the token goes to that host
// only, whatever the registry's document says.
const (
	federationTokenEnv = "PACTO_FEDERATION_TOKEN_"
	federationHostEnv  = "PACTO_FEDERATION_HOST_"
)

// federationSuffix is the env suffix of instance name.
func federationSuffix(name string) string {
	return strings.ToUpper(strings.ReplaceAll(name, "-", "_"))
}

// unboundToken is why a pacto-installation instance's federation token may
// not go to the URL it names: "" when there is no token, or it is bound to
// that URL's host.
func unboundToken(src block.Source) string {
	sfx := federationSuffix(src.Name)
	if src.Type() != fleet.SourceKindInstallation || os.Getenv(federationTokenEnv+sfx) == "" {
		return ""
	}
	raw, _ := src.Doc["url"].(string)
	u, err := url.Parse(raw)
	bound := os.Getenv(federationHostEnv + sfx)
	if err == nil && bound != "" && strings.EqualFold(bound, u.Host) {
		return ""
	}
	return "the token in " + federationTokenEnv + sfx + " is bound to host " + cmp.Or(bound, "none") + " (" + federationHostEnv + sfx +
		"), not the host its URL names: set " + federationHostEnv + sfx + " to the host the child answers on"
}

// childSources are the child installation sources of the pacto-installation
// instances in all, each read on behalf of this installation's identity
// (none when it advertises none). A URL the fleet would refuse, or an
// instance held, is left out (its row still lists it).
//
// ponytail: the token comes from the env of the process; read the Secret
// directly when a dashboard serves several parents.
func (s *Service) childSources(all []block.Source, identity string, facts block.Facts, held map[string]fleet.Limitation) []fleet.Source {
	var path []string
	if identity != "" {
		path = []string{identity}
	}
	var out []fleet.Source
	for _, src := range all {
		url, _ := src.Doc["url"].(string)
		if _, h := held[src.Name]; h || src.Type() != fleet.SourceKindInstallation || fleetsrc.CheckSourceURL(fleet.SourceKindInstallation, url) != nil {
			continue
		}
		token := os.Getenv(federationTokenEnv + federationSuffix(src.Name))
		out = append(out, fleetsrc.NewInstallationSource(fleetsrc.InstallationSpec{Name: src.Name, URL: url, Token: token}, path, guardedSourceClient(url, facts), s.env().now))
	}
	return out
}

// errInternalSource is what a data source dial to an internal address the
// installation did not name answers.
var errInternalSource = errors.New("the data source's address is internal and sources.allowedHosts does not name its host exactly")

// guardedSourceClient reads a data source's URL: 10 s timeout, redirects
// refused, and an internal address (loopback, private, link-local,
// metadata) dialed only for the host:port a sources.allowedHosts entry
// names exactly. A host a *.<domain> entry allows is dialed on public
// addresses only, so a name under an allowed domain that resolves inside
// the cluster is refused at dial time.
func guardedSourceClient(raw string, facts block.Facts) *http.Client {
	var open []string
	if u, err := url.Parse(raw); err == nil && facts.Trust != nil {
		exact := block.SourceSettings{AllowedHosts: slices.DeleteFunc(slices.Clone(facts.Trust.Sources.AllowedHosts),
			func(e string) bool { return strings.HasPrefix(e, "*.") })}
		if exact.Allows(u.Host) {
			open = []string{net.JoinHostPort(u.Hostname(), cmp.Or(u.Port(), map[string]string{"http": "80"}[u.Scheme], "443"))}
		}
	}
	return &http.Client{
		Timeout:       10 * time.Second,
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
		Transport:     netguard.Transport(nil, errInternalSource, open),
	}
}
