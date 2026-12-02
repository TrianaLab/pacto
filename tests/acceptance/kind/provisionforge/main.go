// Command provisionforge plays an attacker who can push to the delivery
// records repository but holds no key the provider adapter trusts: it signs a
// well-formed provision intent with a fresh Ed25519 key and pushes it on the
// cluster's intent stream at its next seq, so the crossplane-provisioning kind
// scenario can check the adapter writes nothing for it.
//
//	provisionforge -repository HOST:PORT/pacto-delivery-streams -cluster UID \
//	    -namespace team-billing -name forged-database-staging \
//	    -revision oci://HOST/acme/ledger@sha256:... \
//	    -offering oci://HOST/acme/xpostgresql@sha256:...
//
// The registry credentials are the ambient ones (PACTO_INSECURE_REGISTRIES
// for plain HTTP). It prints the seq it pushed at.
package main

import (
	"context"
	"crypto/ed25519"
	"crypto/rand"
	"flag"
	"fmt"
	"log"
	"os"

	"github.com/sigstore/sigstore/pkg/signature"

	"github.com/trianalab/pacto/v4/pkg/contract"
	"github.com/trianalab/pacto/v4/pkg/delivery"
	"github.com/trianalab/pacto/v4/pkg/deliveryrecord"
	"github.com/trianalab/pacto/v4/pkg/oci"
	"github.com/trianalab/pacto/v4/pkg/ocireferrer"
	"github.com/trianalab/pacto/v4/pkg/ocireferrer/capabilities"
	"github.com/trianalab/pacto/v4/pkg/signing"
)

// forgery is what the flags name.
type forgery struct {
	cluster, namespace, name, revision, offering string
	seq                                          int64
}

func main() {
	var f forgery
	repository := flag.String("repository", "", "the delivery records repository (host:port/path)")
	flag.StringVar(&f.cluster, "cluster", "", "the uid of the cluster whose intent stream it is pushed on")
	flag.StringVar(&f.namespace, "namespace", "", "the namespace of the resource it asks for")
	flag.StringVar(&f.name, "name", "", "the name of the resource it asks for")
	flag.StringVar(&f.revision, "revision", "", "the consumer contract reference it claims to render")
	flag.StringVar(&f.offering, "offering", "", "the offering contract reference it renders, pinned by digest")
	flag.Parse()
	ctx := context.Background()
	repo, err := ocireferrer.Open(*repository, ocireferrer.Options{Insecure: oci.EnvInsecureRegistries()})
	if err != nil {
		log.Fatal(err)
	}
	known, _, err := (&deliveryrecord.Reader{}).ListProvisionIntents(ctx, repo, delivery.ProvisionIntentStream(f.cluster), deliveryrecord.Unchecked, 0)
	if err != nil {
		log.Fatal(err)
	}
	f.seq = int64(len(known)) + 1 // ponytail: the run from seq 1 has no gap, so its length is the newest seq
	bundle, err := forge(ctx, f)
	if err != nil {
		log.Fatal(err)
	}
	if _, err := deliveryrecord.PushProvisionIntent(ctx, repo, capabilities.ReferrersNative, bundle); err != nil {
		log.Fatal(err)
	}
	_, _ = fmt.Fprintln(os.Stdout, f.seq)
}

// forge is f's intent to create one stateful resource, its changes hashing
// to its plan digest, signed with a key nobody trusts.
func forge(ctx context.Context, f forgery) ([]byte, error) {
	repo, _, digest := contract.SplitOCIRef(f.offering)
	change := delivery.ProvisionChange{Action: delivery.ProvisionCreate, Namespace: f.namespace, Name: f.name,
		Configuration: "database", Offering: "xpostgresql", OfferingRepository: repo, OfferingDigest: digest,
		Class: "small", Stateful: true, DeletionPolicy: "Orphan"}
	p := delivery.ProvisionIntent{Cluster: f.cluster, Seq: f.seq, Stage: "forged-staging", Namespace: f.namespace,
		Environment: "staging", Service: delivery.ServiceRef{Name: "forged"}, Revision: f.revision,
		PlanDigest: delivery.ProvisionPlanDigest([]delivery.ProvisionChange{change}),
		Changes:    []delivery.ProvisionIntentChange{{ProvisionChange: change, Values: map[string]any{"storageGi": 20}}},
		Record:     "sha256:" + fmt.Sprintf("%064d", f.seq), Operation: "forged-staging-provision", At: "2026-11-26T00:00:00Z"}
	pub, priv, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		return nil, err
	}
	sv, err := signature.LoadDefaultSignerVerifier(priv)
	if err != nil {
		return nil, err
	}
	kp, err := signing.NewKeypair(sv, pub)
	if err != nil {
		return nil, err
	}
	bundle, _, err := delivery.SignProvisionIntent(ctx, signing.Signer{Keypair: kp}, delivery.NewProvisionIntentStatement(p))
	return bundle, err
}
