package block

import (
	"errors"
	"strings"
	"testing"

	"github.com/trianalab/pacto/v5/pkg/refusal"
)

// TestRefusalsKeepTheCauseApart: a refusal the kernel builds from a parse
// or a registry or cluster call says its own words and keeps the error
// apart, so a remote caller reads fixed words for it and the person running
// Pacto reads it (sec-c p12 fixF item 2).
func TestRefusalsKeepTheCauseApart(t *testing.T) {
	cause := errors.New("dial tcp 10.0.0.1:5000: connect: connection refused")
	parse := (&Kernel{}).producersOf(t.Context(), &Plan{Files: map[string][]byte{ProducersFile: []byte("producers: [\n")}})
	bad := Block{Files: map[string][]byte{ProducersFile: []byte("producers: [\n"), "producer.yaml": []byte("kind: [\n")}}
	for name, r := range map[string]refusal.Refusal{
		"producers parse": parse[0],
		"outputs check":   outputsCheck(t.Context(), nil, bad)[0],
		"producer doc":    producerDocCheck(t.Context(), nil, bad)[0],
		"in use":          *unreadUses(refusal.BlockInUse, Ref{Repo: "reg.io/acme/db", Digest: "sha256:1"}, cause),
	} {
		served := r.Served()
		if served.Message == r.Message || !strings.HasSuffix(served.Message, refusal.CauseHidden+".") || strings.Contains(served.Message, "10.0.0.1") {
			t.Errorf("%s: %q served %q", name, r.Message, served.Message)
		}
	}
}
