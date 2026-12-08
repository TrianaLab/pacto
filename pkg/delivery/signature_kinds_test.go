package delivery_test

import (
	"crypto/ed25519"
	"crypto/rand"
	"encoding/json"
	"strings"
	"testing"
	"time"

	"github.com/trianalab/pacto/v4/pkg/delivery"
	"github.com/trianalab/pacto/v4/pkg/signing"
)

// TestEverySignedRecordKindIsVerifiedBeforeUse: each record kind Pacto signs
// and later reads back is opened only through a verify path, and that path
// holds an unsigned bundle and one a key it does not trust signed. The
// contract bundle's own signature is pkg/publish (TestVerifyDigest*), and the
// target snapshot and request outcome, whose keys come from the trust config,
// are TestOpenTargetSnapshot* and TestOpenRequestOutcome*.
func TestEverySignedRecordKindIsVerifiedBeforeUse(t *testing.T) {
	_, signer, _ := ed25519.GenerateKey(rand.Reader)
	other, _, _ := ed25519.GenerateKey(rand.Reader)
	kp, _ := signing.FromPrivateKey(signer)
	pub, _ := delivery.PublicKeyPEM(other)
	untrusted, err := signing.OpenKey(delivery.TrustedKey{PublicKey: pub})
	if err != nil {
		t.Fatal(err)
	}
	plain := func(open func([]byte, func([]byte) error) error) func([]byte, func([]byte) error) error { return open }
	kinds := map[string]struct {
		predicate string
		open      func(bundle []byte, verify func([]byte) error) error
	}{
		"acceptance": {delivery.PredicateAcceptance, plain(func(b []byte, v func([]byte) error) error { _, _, err := delivery.OpenAcceptance(b, v); return err })},
		"approval":   {delivery.PredicateApproval, plain(func(b []byte, v func([]byte) error) error { _, _, err := delivery.OpenApproval(b, v); return err })},
		"intent": {delivery.PredicateIntent, func(b []byte, v func([]byte) error) error {
			_, _, err := delivery.OpenIntent(b, func(_ string, _ int64, b []byte) error { return v(b) })
			return err
		}},
		"operation record": {delivery.PredicateOperation, func(b []byte, v func([]byte) error) error {
			_, _, err := delivery.OpenRecord(b, func(_ string, _ int64, b []byte) error { return v(b) })
			return err
		}},
		"cluster join": {delivery.PredicateClusterJoin, plain(func(b []byte, v func([]byte) error) error { _, err := delivery.OpenClusterJoin(b, v); return err })},
		"group mapping": {delivery.PredicateClusterGroupMapping, plain(func(b []byte, v func([]byte) error) error {
			_, err := delivery.OpenClusterGroupMapping(b, v)
			return err
		})},
		"member request": {delivery.PredicateOperationRequest, plain(func(b []byte, v func([]byte) error) error { _, err := delivery.OpenOperationRequest(b, v); return err })},
		"placement":      {delivery.PredicatePlacement, plain(func(b []byte, v func([]byte) error) error { _, err := delivery.OpenPlacementPolicy(b, v); return err })},
		"provision intent": {delivery.PredicateProvisionIntent, func(b []byte, v func([]byte) error) error {
			_, _, err := delivery.OpenProvisionIntent(b, func(_ string, _ int64, b []byte) error { return v(b) })
			return err
		}},
		"provision refusal": {delivery.PredicateProvisionRefusal, plain(func(b []byte, v func([]byte) error) error {
			_, _, err := delivery.OpenProvisionRefusal(b, v)
			return err
		})},
		"identity pin":     {delivery.PredicateIdentityPin, plain(func(b []byte, v func([]byte) error) error { _, _, err := delivery.OpenPin(b, v); return err })},
		"publisher policy": {delivery.PredicatePublisherPolicy, plain(func(b []byte, v func([]byte) error) error { _, err := delivery.OpenPolicy(b, v); return err })},
		"publish refusal":  {delivery.PredicatePublishRefusal, plain(func(b []byte, v func([]byte) error) error { _, _, err := delivery.OpenRefusal(b, v); return err })},
		"apply refusal":    {delivery.PredicateApplyRefusal, plain(func(b []byte, v func([]byte) error) error { _, _, err := delivery.OpenApplyRefusal(b, v); return err })},
		"ladder": {delivery.PredicateEnvironmentLadder, func(b []byte, v func([]byte) error) error {
			_, _, err := delivery.OpenLadderRecord(b, func(b []byte) (time.Time, error) { return time.Now(), v(b) })
			return err
		}},
		"settings declaration": {delivery.PredicateSettings, plain(func(b []byte, v func([]byte) error) error {
			_, err := delivery.OpenDeclaration(b, "", v)
			return err
		})},
		"eval answer": {delivery.PredicateEval, func(b []byte, v func([]byte) error) error {
			_, _, err := delivery.OpenEvalAnswer(b, func(b []byte) (string, error) { return "runner", v(b) })
			return err
		}},
	}
	for name, k := range kinds {
		payload, _ := json.Marshal(map[string]any{"_type": delivery.StatementType, "predicateType": k.predicate, "subject": []any{}, "predicate": map[string]any{}})
		signed, err := signing.Keyed(kp, "").Sign(t.Context(), delivery.PayloadType, payload)
		if err != nil {
			t.Fatal(err)
		}
		if err := k.open(signed, untrusted); err == nil || !strings.Contains(err.Error(), "signature") {
			t.Errorf("%s: a record a key it does not trust signed opened: %v", name, err)
		}
		var b map[string]any
		_ = json.Unmarshal(signed, &b)
		b["dsseEnvelope"].(map[string]any)["signatures"] = []any{}
		unsigned, _ := json.Marshal(b)
		if err := k.open(unsigned, func([]byte) error { return nil }); err == nil || !strings.Contains(err.Error(), "0 signatures") {
			t.Errorf("%s: an unsigned record opened: %v", name, err)
		}
	}
}
