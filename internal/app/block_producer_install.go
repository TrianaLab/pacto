package app

import (
	"context"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/trianalab/pacto/v4/pkg/block"
	"github.com/trianalab/pacto/v4/pkg/fleet"
	"github.com/trianalab/pacto/v4/pkg/producer"
	"github.com/trianalab/pacto/v4/pkg/refusal"
)

// The states of a producer on one member.
const (
	installInstalled = "installed"
	installMissing   = "missing"
	installUnread    = "unread"
)

// InstallDetail is what installing a producer takes on each member it
// names: whether the member holds it, the manifests the installer applies
// there (pinned, dependency resolution off), the cloud identity it runs
// under (a principal, never a credential) and the prompt an agent follows.
// It never holds a credential.
type InstallDetail struct {
	Producer     string             `json:"producer" doc:"The producer read, pinned to its digest"`
	Clusters     []ClusterInstall   `json:"clusters" doc:"One entry per member the producer installs on, or the one --cluster names"`
	Suggestions  []string           `json:"suggestions,omitempty" doc:"The members the producer names that do not hold it or whose inventory was not read"`
	AsOf         string             `json:"asOf"`
	Completeness fleet.Completeness `json:"completeness" doc:"partial when a member's inventory was not read, so its state is unknown"`
}

// ClusterInstall is what installing a producer takes on one member.
type ClusterInstall struct {
	Member    string `json:"member"`
	State     string `json:"state" enum:"installed,missing,unread" doc:"installed, missing, or unread when the member's inventory was not read"`
	Code      string `json:"code,omitempty" doc:"ProducerNotInstalled when the member's inventory was read and lacks the producer"`
	Next      string `json:"next,omitempty" doc:"The command that reads this member's install detail"`
	Manifests string `json:"manifests,omitempty" doc:"The objects the producer installer applies on this member, as YAML; under profile idp it applies them once the producer is published"`
	Identity  string `json:"identity,omitempty" doc:"The cloud identity the producer runs under on this member: cloud, source and principal, never a credential"`
	Prompt    string `json:"prompt" doc:"What an agent does to install the producer on this member"`
}

// ProducerInstallDetail reads the producer ref pins and answers, per member
// it names (only cluster when set), what installing it takes. Which
// packages each member holds comes from the members' producer inventory;
// until it is read every member is unread, never installed.
func (s *Service) ProducerInstallDetail(ctx context.Context, ref, cluster string) (InstallDetail, error) {
	r := block.ParseRef(ref)
	if !producer.IsRepository(r.Repo) || r.Digest == "" {
		return InstallDetail{}, refusal.New(refusal.ArgumentInvalid, "ref", ref+" is no producer pinned to a digest: pass oci://<registry>/platform/producers/<name>:<version>@sha256:<digest>")
	}
	b, err := blockRegistry{s}.Resolve(ctx, r)
	if err != nil {
		return InstallDetail{}, err
	}
	d, _ := producer.Parse(b.Files[producer.File]) // Resolve parsed it already
	return installDetail(d, b.Files, r, nil, cluster, time.Now().UTC())
}

// installDetail is the install detail of d, read at r, against what each
// member holds (nil when the inventory was not read).
func installDetail(d producer.Doc, files map[string][]byte, r block.Ref, installed map[string][]block.InstalledProducer, cluster string, now time.Time) (InstallDetail, error) {
	objs, err := producer.Manifests(d, files, r.Repo+"@"+r.Digest)
	if err != nil {
		return InstallDetail{}, refusal.New(refusal.ContractInvalid, "spec.hosted.files", err.Error())
	}
	manifests := producer.ManifestsYAML(objs)
	out := InstallDetail{Producer: r.String(), AsOf: now.Format(time.RFC3339), Completeness: fleet.CompletenessComplete}
	for _, in := range d.Spec.Install {
		if cluster != "" && in.Member != cluster {
			continue
		}
		c := ClusterInstall{Member: in.Member, State: memberState(d, installed, in.Member), Manifests: manifests,
			Identity: identityOf(d, in.Member), Next: fmt.Sprintf("pacto block get %s --detail install --cluster %s", r, in.Member)}
		c.Prompt = fmt.Sprintf("Producer %s %s installs on %s. Publishing it installs it there under profile idp; otherwise apply these manifests on %s with that cluster's own credentials, then read this detail again.", d.Name, d.Version, in.Member, in.Member)
		switch c.State {
		case installMissing:
			c.Code = string(refusal.ProducerNotInstalled)
			out.Suggestions = append(out.Suggestions, in.Member)
		case installUnread:
			out.Completeness = fleet.CompletenessPartial
			out.Suggestions = append(out.Suggestions, in.Member)
		}
		out.Clusters = append(out.Clusters, c)
	}
	if cluster != "" && len(out.Clusters) == 0 {
		return InstallDetail{}, refusal.New(refusal.NotAMember, "--cluster", "producer "+d.Name+" does not install on "+cluster)
	}
	return out, nil
}

// memberState is whether member holds d's package: unread when its
// inventory was not read, installed when it lists the package's digest (a
// hosted producer, which has none, by name).
func memberState(d producer.Doc, installed map[string][]block.InstalledProducer, member string) string {
	held, read := installed[member]
	if !read {
		return installUnread
	}
	_, digest, _ := strings.Cut(d.Spec.Package, "@")
	if slices.ContainsFunc(held, func(p block.InstalledProducer) bool {
		return digest != "" && p.Digest == digest || digest == "" && p.Name == d.Name
	}) {
		return installInstalled
	}
	return installMissing
}

// identityOf is the cloud identity d runs under on member, never its
// secrets-store reference's content.
func identityOf(d producer.Doc, member string) string {
	for _, id := range d.Spec.Identity {
		if id.Member == member {
			return strings.TrimSpace(id.Cloud + " " + id.Source + " " + id.Principal)
		}
	}
	return ""
}
