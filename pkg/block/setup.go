package block

import (
	"cmp"
	"fmt"
	"slices"
	"strings"

	"github.com/trianalab/pacto/v5/pkg/refusal"
	"github.com/trianalab/pacto/v5/pkg/words"
)

// SetupProviders are the providers a block can ship setup steps for, as
// docs/setup/<provider>.md in its bundle: a closed list.
var SetupProviders = []string{"aws", "azure", "cloudflare", "gcp", "generic", "hetzner", "oracle"}

// SetupGeneric is the provider of setup steps that fit any environment.
const SetupGeneric = "generic"

// MaxSetupFile is the most bytes one setup file may hold.
const MaxSetupFile = 64 << 10

// setupAgentPrompt is the bundle file holding the prompt that sets a block
// up through an agent.
const setupAgentPrompt = "docs/setup/agent-prompt.md"

// SetupDoc is how to set a block up on one provider: the copy-paste steps,
// the prompt that has an agent do them, and the readiness claims that check
// the setup once done.
type SetupDoc struct {
	Provider    string   `json:"provider"`
	Steps       string   `json:"steps"`
	AgentPrompt string   `json:"agentPrompt,omitempty"`
	Readiness   []string `json:"readiness,omitempty"`
}

// SetupProvider is the setup provider of an external system by its
// identity or name: the cloud its first path segment names
// (aws/rds/... is aws), generic for anything else.
func SetupProvider(identity string) string {
	first, _, _ := strings.Cut(identity, "/")
	if slices.Contains(SetupProviders, first) {
		return first
	}
	return SetupGeneric
}

// Setup is b's setup steps for provider, read from its bundle files: the
// one loader every surface serves. A provider outside SetupProviders, or
// one b ships no steps for, is ArgumentInvalid; a setup file over
// MaxSetupFile is ContractInvalid.
func Setup(b Block, provider string) (SetupDoc, error) {
	if !slices.Contains(SetupProviders, provider) {
		return SetupDoc{}, refusal.New(refusal.ArgumentInvalid, "provider",
			fmt.Sprintf("setup provider %q is none of %s", provider, strings.Join(SetupProviders, ", ")))
	}
	name := "docs/setup/" + provider + ".md"
	steps, ok := b.Files[name]
	if !ok || len(steps) == 0 {
		return SetupDoc{}, refusal.New(refusal.ArgumentInvalid, "provider", "The block "+b.Name+" ships no setup steps for "+provider+" ("+name+")")
	}
	for _, f := range []string{name, setupAgentPrompt} {
		if len(b.Files[f]) > MaxSetupFile {
			return SetupDoc{}, refusal.New(refusal.ContractInvalid, f, fmt.Sprintf("The file %s holds %s, more than the %d a setup file may", f, words.Count(len(b.Files[f]), "byte", "bytes"), MaxSetupFile))
		}
	}
	doc := SetupDoc{Provider: provider, Steps: string(steps), AgentPrompt: string(b.Files[setupAgentPrompt])}
	for _, q := range b.Requires {
		if q.Kind == RequirementExternal && q.Readiness != "" {
			doc.Readiness = append(doc.Readiness, q.Readiness)
		}
	}
	return doc, nil
}

// setupRefusals: every external requirement has setup steps for its
// provider (generic when it names none) and an agent prompt.
func setupRefusals(b Block) []refusal.Refusal {
	var out []refusal.Refusal
	for _, q := range b.Requires {
		if q.Kind != RequirementExternal {
			continue
		}
		doc, err := Setup(b, cmp.Or(q.Provider, SetupGeneric))
		if err == nil && doc.AgentPrompt == "" {
			err = fmt.Errorf("the bundle has no %s", setupAgentPrompt)
		}
		if err != nil {
			out = append(out, *refusal.New(refusal.ContractInvalid, "requires["+q.Name+"]", "external requirement "+q.Name+" has no setup steps: "+err.Error()))
		}
	}
	return out
}
