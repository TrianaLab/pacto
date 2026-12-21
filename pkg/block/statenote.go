package block

import (
	"bytes"
	"context"

	mmsemver "github.com/Masterminds/semver/v3"

	"github.com/trianalab/pacto/v5/pkg/contract"
	"github.com/trianalab/pacto/v5/pkg/refusal"
)

// stateStillStateless is the note of service plan p whose contract still
// declares a stateless service with ephemeral durability while one of its
// configurations claims an offering whose own contract keeps data (a
// database, a bucket or a volume), nil otherwise (cold test r14 M26).
func (k *Kernel) stateStillStateless(ctx context.Context, p Plan) *Note {
	if p.Kind != KindService {
		return nil
	}
	c := declaredContract(p)
	if c.State == nil || c.State.Type != contract.StateStateless || c.State.Persistence.Durability != contract.DurabilityEphemeral {
		return nil
	}
	for _, cfg := range c.Configurations {
		b, r := k.resolve(ctx, ParseRef(contract.TrimOCIScheme(cfg.Ref)))
		if r != nil {
			continue
		}
		o, err := contract.Parse(bytes.NewReader(b.Files["pacto.yaml"]))
		if err != nil || o.State == nil || o.State.Type != contract.StateStateful {
			continue
		}
		return &Note{Code: refusal.StateStillStateless, Path: "state.type",
			Message: "configuration " + cfg.Name + " claims " + cmpName(b) + ", which keeps data, while state still declares a stateless service with ephemeral durability" + majorAfter(c.Service.Version),
			Next:    stateStillStatelessNext}
	}
	return nil
}

// stateStillStatelessNext is the catalog's next step for the note, so
// every surface says the same.
var stateStillStatelessNext = func() string { e, _ := refusal.Lookup(refusal.StateStillStateless); return e.Next }()

// majorAfter says which version the state fix publishes as, from v, the
// version this plan publishes: a state change is breaking (cold test r15
// M18), so a plan already on a major keeps it and any other moves to the
// next one; "" when v is no version.
func majorAfter(v string) string {
	sv, err := mmsemver.NewVersion(v)
	if err != nil {
		return ""
	}
	if sv.Minor() == 0 && sv.Patch() == 0 && sv.Prerelease() == "" {
		return "; saying it keeps data is breaking, which " + sv.String() + ", a major, already allows"
	}
	return "; saying it keeps data is breaking, so this change would publish as " + sv.IncMajor().String() + " instead of " + sv.String()
}

// cmpName is how a note names block b: its name, else its kind.
func cmpName(b Block) string {
	if b.Name != "" {
		return b.Name
	}
	return string(b.Kind)
}
