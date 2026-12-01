package dashboard

import (
	"context"
	"net/http"

	"github.com/danielgtaylor/huma/v2"

	"github.com/trianalab/pacto/v4/pkg/fleet"
)

// ProducerList is what makes this installation's offerings: every producer
// declaration with its state on each member it installs on, and the
// producer each offering names per environment. Declared (the producer
// declarations and the offerings' producers files) and observed (each
// member's inventory) stay apart: a member whose inventory was not read is
// unread, never installed.
type ProducerList struct {
	Producers    []ProducerView      `json:"producers" doc:"Every producer declaration the registry holds, by name"`
	Offerings    []OfferingProducers `json:"offerings" doc:"The offerings that name producers, with the producer per environment"`
	Level        string              `json:"level" enum:"platform,govern,observe" doc:"What installing takes here: platform (the producer installer applies a published producer), govern (a person applies the manifests) or observe (an agent prompt only)"`
	AsOf         string              `json:"asOf"`
	Completeness fleet.Completeness  `json:"completeness" doc:"partial when a member's inventory was not read, so its state is unknown"`
}

// ProducerView is one producer declaration and where it stands.
type ProducerView struct {
	Ref      string            `json:"ref" doc:"The producer declaration, pinned to its digest"`
	Name     string            `json:"name"`
	Version  string            `json:"version"`
	Type     string            `json:"type" doc:"provider, function, configuration, chart or hosted"`
	Package  string            `json:"package,omitempty" doc:"The package or chart, pinned to its digest; absent for a hosted producer"`
	Signer   string            `json:"signer,omitempty" doc:"Who signed the declaration, when its signature verified"`
	UsedBy   []string          `json:"usedBy" doc:"The offerings whose producers file names it"`
	Clusters []ProducerCluster `json:"clusters" doc:"One entry per member the producer installs on"`
}

// ProducerCluster is a producer on one member: its state, what installing
// it takes and the cloud identity it runs under there.
type ProducerCluster struct {
	Member   string         `json:"member"`
	State    string         `json:"state" enum:"installed,missing,unread" doc:"installed, missing, or unread when the member's inventory was not read"`
	Needed   bool           `json:"needed,omitempty" doc:"An offering available in an environment this member hosts names the producer"`
	Code     string         `json:"code,omitempty" doc:"ProducerNotInstalled when the member's inventory was read and lacks the producer"`
	Next     string         `json:"next" doc:"The command that reads this member's install detail, as pacto block get --detail install prints it"`
	Prompt   string         `json:"prompt" doc:"What an agent does to install the producer on this member"`
	Identity *CloudIdentity `json:"identity,omitempty" doc:"The cloud identity the producer runs under on this member; absent when it names none"`
}

// CloudIdentity is the cloud identity a provider runs under on one member:
// a principal and the least-privilege policy generated from the offerings
// that use it, never a credential.
type CloudIdentity struct {
	Cloud          string   `json:"cloud" doc:"aws, gcp or azure"`
	Source         string   `json:"source" doc:"IRSA, PodIdentity, InjectedIdentity, OIDCTokenFile or Secret"`
	Principal      string   `json:"principal,omitempty"`
	Policy         string   `json:"policy,omitempty" doc:"The generated least-privilege policy, as JSON; absent when a kind has no action row"`
	Unknown        []string `json:"unknown,omitempty" doc:"The kinds with no action row: no policy is generated and the check fails closed"`
	ProviderConfig string   `json:"providerConfig" doc:"The ProviderConfig the provider reads this identity from, as YAML"`
	Terraform      string   `json:"terraform,omitempty"`
	CLI            string   `json:"cli,omitempty"`
	Export         string   `json:"export,omitempty" doc:"The command that exports the policy the identity holds"`
	Check          string   `json:"check" doc:"The command that compares the exported policy with the generated one"`
}

// OfferingProducers is the producer an offering names per environment.
type OfferingProducers struct {
	Offering  string                `json:"offering"`
	RendersOn string                `json:"rendersOn" enum:"workload,control-plane" doc:"Where its claims render: the consumer's cluster or the hub"`
	Producers []EnvironmentProducer `json:"producers"`
}

// EnvironmentProducer is the producer an offering names in one environment.
type EnvironmentProducer struct {
	Environment string `json:"environment"`
	Producer    string `json:"producer" doc:"The producer ref, pinned to its digest"`
}

type producerListOutput struct{ Body ProducerList }

// registerProducerOperations registers the producer list when this host
// reads producers.
func (s *Server) registerProducerOperations(api huma.API) {
	if s.opts.Producers == nil {
		return
	}
	huma.Register(api, huma.Operation{
		OperationID: "get-fleet-producers",
		Method:      http.MethodGet,
		Path:        "/api/fleet/producers",
		Summary:     "List what makes the offerings",
		Description: "Every producer declaration with its state on each member it installs on, what installing it takes there and the " +
			"cloud identity it runs under (a principal and the generated least-privilege policy, never a credential), and the producer " +
			"each offering names per environment. A member whose inventory was not read is unread, never installed. Read only: " +
			"installing is pacto block plan producer/<name>, and pacto block get <ref> --detail install --cluster <member> reads one member.",
		Tags:   []string{"Fleet"},
		Errors: []int{http.StatusBadGateway},
	}, func(ctx context.Context, _ *struct{}) (*producerListOutput, error) {
		l, err := s.opts.Producers(ctx)
		if err != nil {
			return nil, huma.Error502BadGateway("the producers could not be read: " + err.Error())
		}
		return &producerListOutput{Body: l}, nil
	})
}
