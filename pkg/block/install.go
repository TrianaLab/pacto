package block

import (
	"cmp"
	"context"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/trianalab/pacto/v5/pkg/producer"
	"github.com/trianalab/pacto/v5/pkg/refusal"
)

// The states of a producer on one member.
const (
	InstallInstalled = "installed"
	InstallMissing   = "missing"
	InstallUnread    = "unread"
)

// The levels of an installation (Decision 7): what installing a producer
// takes there.
const (
	// LevelPlatform: the producer installer applies a published producer.
	LevelPlatform = "platform"
	// LevelGovern: a person applies the manifests with the member's own
	// credentials.
	LevelGovern = "govern"
	// LevelObserve: Pacto writes nothing; an agent follows the prompt.
	LevelObserve = "observe"
)

// LevelOf is the level the installation facts f describe: platform when
// the profile names platform, observe when the facts were read whole under
// profile observe (no delivery, no write path) and govern otherwise. The
// profile is the chart's comma-separated list; idp and hardened, the
// spellings before 511-S9 an older member may still report, read as
// platform and observe.
func LevelOf(f Facts) string {
	p := strings.Split(f.Profile, ",")
	switch {
	case slices.Contains(p, LevelPlatform) || slices.Contains(p, "idp"):
		return LevelPlatform
	case f.Read && (slices.Contains(p, LevelObserve) || slices.Contains(p, "hardened")):
		return LevelObserve
	}
	return LevelGovern
}

// InstallDetail is what installing a producer takes on each member it
// names, as pacto block get --detail install, pacto_block_get {detail:
// install} and GET /api/block/get?detail=install answer it: whether the
// member holds it, the manifests the installer applies there (pinned,
// dependency resolution off; at the govern level only), the cloud identity
// it runs under (a principal and the least-privilege policy generated from
// the offerings that use it) and the prompt an agent follows. It never
// holds a credential.
type InstallDetail struct {
	Producer     string           `json:"producer" doc:"The producer read, pinned to its digest"`
	Name         string           `json:"name"`
	Version      string           `json:"version"`
	Type         string           `json:"type" doc:"provider, function, configuration, chart or hosted"`
	Package      string           `json:"package,omitempty" doc:"The package or chart, pinned to its digest; absent for a hosted producer"`
	Signer       string           `json:"signer,omitempty" doc:"Who signed the declaration, when its signature verified"`
	UsedBy       []string         `json:"usedBy" doc:"The offerings whose producers file names the producer"`
	Level        string           `json:"level" enum:"platform,govern,observe" doc:"What installing takes here: platform (the producer installer applies a published producer), govern (a person applies the manifests) or observe (an agent prompt only)"`
	Clusters     []ClusterInstall `json:"clusters" doc:"One entry per member the producer installs on, or the one cluster names"`
	Suggestions  []string         `json:"suggestions,omitempty" doc:"Who to install the producer on next: the members the placements put an environment the offerings name it in on that do not hold it or whose inventory was not read; with no placements read, the members the producer names that do"`
	Claims       []ClaimPlace     `json:"claims,omitempty" doc:"Where each claim on an offering the producer makes renders, from the fleet's uses of each offering and the placements"`
	AsOf         string           `json:"asOf"`
	Completeness string           `json:"completeness" enum:"complete,partial" doc:"partial when a member's inventory or the offerings that use the producer were not read"`
	Partial      string           `json:"partial,omitempty" doc:"What was not read, when completeness is partial"`
}

// ClusterInstall is what installing a producer takes on one member.
type ClusterInstall struct {
	Member    string         `json:"member"`
	State     string         `json:"state" enum:"installed,missing,unread" doc:"installed, missing or unread when the member's inventory was not read"`
	Code      string         `json:"code,omitempty" doc:"ProducerNotInstalled when the member's inventory was read and lacks the producer"`
	Next      string         `json:"next" doc:"The command that reads this member's install detail"`
	Manifests string         `json:"manifests,omitempty" doc:"At the govern level, the objects to apply on this member, as YAML"`
	Identity  *CloudIdentity `json:"identity,omitempty" doc:"The cloud identity the producer runs under on this member; absent when it names none or at the observe level"`
	Prompt    string         `json:"prompt" doc:"What an agent does to install the producer on this member"`
}

// CloudIdentity is the cloud identity a producer runs under on one member:
// its principal and the policy generated for it, never a credential.
type CloudIdentity struct {
	Source    string `json:"source" doc:"IRSA, PodIdentity, InjectedIdentity, OIDCTokenFile or Secret"`
	Principal string `json:"principal,omitempty"`
	CloudPolicy
	Check string `json:"check" doc:"The command that compares the policy you exported from the identity with the generated one"`
}

// Install is what installing the producer r pins takes on each member it
// names (only cluster when set), at the level of the installation facts.
// Which packages each member holds is the facts' producer inventory; a
// member it does not list is unread, never installed.
func (k *Kernel) Install(ctx context.Context, r Ref, cluster string, now time.Time) (InstallDetail, error) {
	if !producer.IsRepository(r.Repo) || r.Digest == "" {
		return InstallDetail{}, refusal.New(refusal.ArgumentInvalid, "ref", r.String()+" is no producer pinned to a digest: pass oci://<registry>/platform/producers/<name>:<version>@sha256:<digest>")
	}
	b, rerr := k.resolve(ctx, r)
	if rerr != nil {
		return InstallDetail{}, rerr
	}
	d, err := producer.Parse(b.Files[producer.File])
	if err != nil {
		return InstallDetail{}, refusal.New(refusal.ContractInvalid, producer.File, "the producer declaration at "+r.String()+" does not parse").WithCause(err)
	}
	f := k.installFacts(ctx)
	offerings, listErr := offeringsNaming(ctx, k, r.Repo)
	out, err := installDetail(d, b.Files, r, f.Producers, cluster, now)
	if err != nil {
		return InstallDetail{}, err
	}
	out.Signer, out.Level, out.UsedBy = b.Provenance.Signer, LevelOf(f), []string{}
	for _, o := range offerings {
		out.UsedBy = append(out.UsedBy, o.Name)
	}
	var why []string
	if listErr != nil {
		why = append(why, "the offerings that use the producer: "+listErr.Error())
	}
	if f.Placements != nil && cluster == "" {
		out.Suggestions = placedSuggestions(d, r.Repo+"@"+r.Digest, f.Producers, producerEnvironments(offerings, r.Repo), f.Placements)
	}
	var unread []string
	var uses func(context.Context, Kind, Ref) ([]Use, error) // nil reads no claims (claimPlaces)
	if k.o.Uses != nil {
		uses = k.readUses
	}
	out.Claims, unread = claimPlaces(ctx, uses, offerings, f.Placements)
	if why = append(why, unread...); len(why) > 0 {
		out.Completeness, out.Partial = completenessPartial, strings.Join(why, "; ")
	}
	for i := range out.Clusters {
		atLevel(&out.Clusters[i], d, out.Level, offerings, listErr)
	}
	return out, nil
}

// installFacts are the caller's installation facts, each of the producer
// inventory, the profile and the placements they do not hold read from the
// live installation.
func (k *Kernel) installFacts(ctx context.Context) Facts {
	f := k.facts(ctx)
	if k.o.Installation == nil || f.Producers != nil && f.Profile != "" {
		return f
	}
	live := k.o.Installation(ctx)
	if f.Producers == nil {
		f.Producers = live.Producers
	}
	f.Profile = cmp.Or(f.Profile, live.Profile)
	if f.Placements == nil {
		f.Placements = live.Placements
	}
	return f
}

// The completeness of an install detail.
const (
	completenessComplete = "complete"
	completenessPartial  = "partial"
)

// installDetail is the install detail of d, read at r, against what each
// member holds (nil when the inventory was not read), at the govern level
// and with no identity: Install sets both.
func installDetail(d producer.Doc, files map[string][]byte, r Ref, installed map[string][]InstalledProducer, cluster string, now time.Time) (InstallDetail, error) {
	objs, err := producer.Manifests(d, files, r.Repo+"@"+r.Digest)
	if err != nil {
		return InstallDetail{}, refusal.New(refusal.ContractInvalid, "spec.hosted.files", err.Error())
	}
	manifests := producer.ManifestsYAML(objs)
	out := InstallDetail{Producer: r.String(), Name: d.Name, Version: d.Version, Type: d.Spec.Type, Package: d.Spec.Package, Level: LevelGovern,
		AsOf: now.UTC().Format(time.RFC3339), Completeness: completenessComplete}
	for _, in := range d.Spec.Install {
		if cluster != "" && in.Member != cluster {
			continue
		}
		c := ClusterInstall{Member: in.Member, State: memberState(d, r.Repo+"@"+r.Digest, installed, in.Member), Manifests: manifests,
			Next: fmt.Sprintf("pacto block get %s --detail install --cluster %s", r, in.Member)}
		switch c.State {
		case InstallMissing:
			c.Code = string(refusal.ProducerNotInstalled)
			out.Suggestions = append(out.Suggestions, in.Member)
		case InstallUnread:
			out.Completeness = completenessPartial
			out.Suggestions = append(out.Suggestions, in.Member)
		}
		out.Clusters = append(out.Clusters, c)
	}
	if cluster != "" && len(out.Clusters) == 0 {
		return InstallDetail{}, refusal.New(refusal.NotAMember, "--cluster", "producer "+d.Name+" does not install on "+cluster)
	}
	return out, nil
}

// atLevel fills c with what level asks for: platform the plan that
// publishes (the installer applies it), govern the manifests to apply,
// observe the prompt only. The cloud identity, generated from offerings,
// shows at platform and govern.
func atLevel(c *ClusterInstall, d producer.Doc, level string, offerings []Block, listErr error) {
	switch level {
	case LevelPlatform:
		c.Manifests = ""
		c.Prompt = fmt.Sprintf("Producer %s %s installs on %s. Publishing it installs it there through the producer installer: pacto block plan producer/%s, then pacto block publish with the plan's intent.",
			d.Name, d.Version, c.Member, d.Name)
	case LevelObserve:
		c.Manifests = ""
		c.Prompt = fmt.Sprintf("Producer %s %s installs on %s. This installation lets Pacto write nothing: ask the person who runs %s to install it, then read this detail again.",
			d.Name, d.Version, c.Member, c.Member)
		return
	default:
		c.Prompt = fmt.Sprintf("Producer %s %s installs on %s. Apply these manifests on %s with that cluster's own credentials, then read this detail again.",
			d.Name, d.Version, c.Member, c.Member)
	}
	c.Identity = identityOn(d, c.Member, offerings, listErr)
}

// identityOn is the cloud identity d runs under on member with the policy
// generated from offerings (unknown when they were not read), nil when d
// names none there. Its secrets-store reference never shows.
func identityOn(d producer.Doc, member string, offerings []Block, listErr error) *CloudIdentity {
	i := slices.IndexFunc(d.Spec.Identity, func(id producer.Identity) bool { return id.Member == member })
	if i < 0 {
		return nil
	}
	id := d.Spec.Identity[i]
	return &CloudIdentity{Source: id.Source, Principal: id.Principal, CloudPolicy: cloudPolicy(id, member, offerings, listErr),
		Check: fmt.Sprintf("pacto block test producer/%s --cluster %s --attached-policy attached.json", d.Name, member)}
}

// memberState is whether member holds d's package: unread when its
// inventory was not read, installed when it lists the package's digest. A
// hosted producer, which has none, is installed only when the inventory
// lists it with src, the artifact r pins, as its Source: its XRDs and
// Compositions hold that artifact's content (HostedInstalled), the rule
// the promoter applies, never by name.
func memberState(d producer.Doc, src string, installed map[string][]InstalledProducer, member string) string {
	held, read := installed[member]
	if !read {
		return InstallUnread
	}
	_, digest, _ := strings.Cut(d.Spec.Package, "@")
	if slices.ContainsFunc(held, func(p InstalledProducer) bool {
		return digest != "" && p.Digest == digest || digest == "" && p.Source == src
	}) {
		return InstallInstalled
	}
	return InstallMissing
}
