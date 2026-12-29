package app

import (
	"context"
	"errors"
	"fmt"
	"maps"
	"strconv"
	"strings"
	"time"

	"github.com/trianalab/pacto/v5/pkg/block"
	"github.com/trianalab/pacto/v5/pkg/delivery"
	"github.com/trianalab/pacto/v5/pkg/refusal"
	"github.com/trianalab/pacto/v5/pkg/schemax"
)

// BlockSandbox is where a sandbox instance a test starts lands: the Stage
// namespace/name, proposed through Delivery with the caller's own identity,
// and the class it asks for when the offering declares no default one.
type BlockSandbox struct {
	Delivery         *Delivery
	Namespace, Stage string
	Class            string
}

// blockSandbox starts a sandbox instance of an offering as a provision
// operation on the Stage the caller names (BlockCaller.Sandbox): the
// promoter plans it through the provision gates, the recorder hands its
// intent to the provider's adapter and the adapter deletes it once it
// expires.
type blockSandbox struct{}

// Start proposes the sandbox of b with values until expires and answers
// the Operation's name. A plan the promoter would reject is refused here
// with its first code, and nothing is proposed.
func (blockSandbox) Start(ctx context.Context, b block.Block, values map[string]any, expires time.Time) (string, error) {
	t := BlockCallerOf(ctx).Sandbox
	switch {
	case b.Kind != block.KindOffering:
		return "", refusal.New(refusal.ArgumentInvalid, "sandbox", "only an offering has a sandbox instance, and "+b.Ref.String()+" is a "+string(b.Kind))
	case b.Ref.Digest == "":
		return "", refusal.New(refusal.ArgumentInvalid, "sandbox", "a sandbox starts from a published offering: publish "+b.Name+", then test its pinned reference")
	case t.Delivery == nil || t.Stage == "":
		return "", errors.New("name the Stage the sandbox runs on with --stage <namespace>/<name>")
	}
	values, err := sandboxClass(b, values, t.Class)
	if err != nil {
		return "", err
	}
	sb := &delivery.SandboxParams{Offering: b.Name, OfferingRepository: b.Ref.Repo, OfferingDigest: b.Ref.Digest,
		Configuration: "sandbox-" + b.Name + "-" + strconv.FormatInt(expires.Unix(), 36), Values: values, Expires: expires.UTC().Format(time.RFC3339)}
	req := delivery.Request{Namespace: t.Namespace, Stage: t.Stage, Type: delivery.TypeProvision, Sandbox: sb,
		Reason: "a sandbox instance of " + b.Ref.String() + " for pacto block test"}
	plan, _, _, _, err := t.Delivery.plan(ctx, req)
	if err != nil {
		return "", err
	}
	if plan.Predicted == delivery.PredictRejected {
		return "", rejected(plan.Plan)
	}
	op, _, err := t.Delivery.Propose(ctx, req)
	if err != nil {
		return "", err
	}
	return op.Metadata.Name, nil
}

// sandboxClass is values with the class asked for set over the offering's
// default; with neither, an offering that declares classes is refused
// naming them, since Pacto picks no size for the caller.
func sandboxClass(b block.Block, values map[string]any, class string) (map[string]any, error) {
	if class != "" {
		values = maps.Clone(values)
		if values == nil {
			values = map[string]any{}
		}
		values[schemax.ClassProperty] = class
		return values, nil
	}
	props, _ := b.Params["properties"].(map[string]any)
	prop, declared := props[schemax.ClassProperty].(map[string]any)
	if _, set := values[schemax.ClassProperty]; set || !declared {
		return values, nil
	}
	var names []string
	for _, v := range asSlice(prop["enum"]) {
		names = append(names, fmt.Sprint(v))
	}
	return nil, refusal.New(refusal.ArgumentInvalid, "--class", "offering "+b.Name+" declares no default class; name one with --class ("+strings.Join(names, ", ")+")")
}

// asSlice is v as a list, nil when it is none.
func asSlice(v any) []any {
	l, _ := v.([]any)
	return l
}

// rejected is the refusal of a plan the promoter would reject: its first
// failed gate's first code, else why it was refused before any gate ran.
func rejected(p delivery.Plan) *refusal.Refusal {
	for _, v := range p.Verdicts {
		cited, _, _ := strings.Cut(v.Citation["code"], ",")
		code, ok := refusal.Parse(cited)
		if e, _ := refusal.Lookup(code); v.Result == delivery.Fail && ok && e.Family != refusal.FamilyInfo {
			return refusal.New(code, "sandbox", "The gate "+v.Gate+" refuses: "+v.Message)
		}
	}
	return refusal.New(refusal.Refused, "sandbox", strings.Join(p.Conflicts, "; "))
}
