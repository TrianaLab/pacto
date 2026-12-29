// Command keylesssign plays a CI workflow signing its artifacts keylessly
// against a private Sigstore, so a kind scenario proves the promoter's
// registry watch on real Sigstore bundles without the network or a GitHub
// Actions token.
//
//	keylesssign -root FILE -registry HOST:PORT -subject URI -issuer URL \
//	    -repository URL [-ref REF] REPO@DIGEST...
//
// It starts a private Sigstore (pkg/signing/testutil: a certificate
// authority behind a Fulcio API and a timestamp authority), writes its
// trusted_root.json to FILE, and signs every REPO@DIGEST in the registry at
// HOST:PORT (plain HTTP) the way pacto publish does: a certificate whose URI
// SAN is -subject and whose extensions attest -issuer, -repository and -ref,
// as Fulcio issues a CI workload. The Sigstore lives only while the command
// runs, so every digest it should vouch for is signed in one call; the
// trusted root it wrote keeps verifying them afterwards.
//
//	keylesssign -serve FILE -root FILE [-person EMAIL:PASSWORD]
//
// keeps a private Sigstore running until it is stopped. With -person it runs
// beside the run's identity provider for one test person (person.go), whose
// verified login alone gets a person's certificate from its Fulcio; without
// it the Fulcio issues for the token's "sub" claim and checks no signature
// (the CI identities -fulcio signs as). It writes the
// trusted root, then FULCIO_URL, TSA_URL and (with -person) OIDC_ISSUER as
// shell assignments to the -serve FILE. -fulcio URL -tsa URL then sign the
// digests as the CI identity through that running Sigstore, whose root -root
// already holds.
//
//	keylesssign -as EMAIL:PASSWORD -login FILE CMD [ARGS...]
//
// runs CMD as the -person EMAIL:PASSWORD the served FILE names (login.go):
// the login address of OIDC_ISSUER the command prints is opened as the
// person's browser would, so `pacto block publish --oidc-issuer-url ...`
// signs as the person. A person signs only through such a login: an
// ambient SIGSTORE_ID_TOKEN is never a person, so what it signs is a draft.
// It exits with CMD's status.
//
// With -proof each REPO@DIGEST is an adapter: instead of a signature it gets
// a conformance proof (the kit's static leg, proof.go) attested by the CI
// identity, the attester an installation lists with attests: [adapter]. A
// proof:REPO@DIGEST argument gets that proof in a call that signs the
// others, attested by the -attester identity (by default -subject): one
// Sigstore then vouches for both, and an attester other than the adapter's
// publisher keeps the proof from being self-attested.
package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"log"
	"os"
	"strings"
	"testing"

	"github.com/google/go-containerregistry/pkg/authn"
	sgroot "github.com/sigstore/sigstore-go/pkg/root"

	"github.com/trianalab/pacto/v5/pkg/publish"
	"github.com/trianalab/pacto/v5/pkg/signing"
	"github.com/trianalab/pacto/v5/pkg/signing/testutil"
)

// tb is the testing.TB testutil.New asks for, outside a test: a fatal error
// ends the command, and the servers it starts stop when the command exits.
type tb struct{ testing.TB }

func (tb) Helper()                      {}
func (tb) Cleanup(func())               {} // ponytail: the process exit stops the servers
func (tb) Fatal(args ...any)            { log.Fatal(args...) }
func (tb) Fatalf(f string, args ...any) { log.Fatalf(f, args...) }

func main() {
	root := flag.String("root", "", "where to write the private Sigstore's trusted_root.json")
	host := flag.String("registry", "", "the registry (host:port, plain HTTP) holding the digests")
	subject := flag.String("subject", "", "the certificate's URI SAN: the CI workflow identity")
	issuer := flag.String("issuer", "https://token.actions.githubusercontent.com", "the OIDC issuer the certificate attests")
	repository := flag.String("repository", "", "the source repository the certificate attests")
	ref := flag.String("ref", "refs/heads/main", "the source ref the certificate attests")
	serveTo := flag.String("serve", "", "keep the Sigstore (and with -person the person's identity provider) running; write their URLs to this file")
	person := flag.String("person", "", "with -serve, the test person as EMAIL:PASSWORD; without it the Fulcio checks no token signature")
	fulcio := flag.String("fulcio", "", "sign through the served Fulcio at this URL, with the root -root holds")
	tsa := flag.String("tsa", "", "with -fulcio, the served timestamp authority")
	proof := flag.Bool("proof", false, "attest each adapter's conformance proof instead of signing it")
	attester := flag.String("attester", "", "the CI identity that attests the proof:REPO@DIGEST arguments (default -subject)")
	as := flag.String("as", "", "run the command after the flags as the person EMAIL:PASSWORD, opening the login it prints")
	login := flag.String("login", "", "with -as, the -serve FILE of the person's identity provider")
	flag.Parse()
	if *as != "" {
		code, err := asPerson(context.Background(), *login, *as, flag.Args(), os.Stdin, os.Stdout, os.Stderr)
		if err != nil {
			log.Fatal(err)
		}
		os.Exit(code)
	}
	if *serveTo != "" {
		if err := serve(*serveTo, *root, *person); err != nil {
			log.Fatal(err)
		}
		select {} // until the scenario stops it
	}
	ss, err := sigstore(*root, *fulcio, *tsa)
	if err == nil {
		err = run(context.Background(), ss, *root, *host, *subject, *issuer, *repository, *ref, *proof, *attester, flag.Args())
	}
	if err != nil {
		log.Fatal(err)
	}
}

// sigstore is a throwaway private Sigstore, or with fulcio set the served one
// whose trusted root is the file root.
func sigstore(root, fulcio, tsa string) (*testutil.Sigstore, error) {
	if fulcio == "" {
		return testutil.New(tb{}), nil
	}
	raw, err := os.ReadFile(root)
	if err != nil {
		return nil, err
	}
	tr, err := sgroot.NewTrustedRootFromJSON(raw)
	if err != nil {
		return nil, err
	}
	return &testutil.Sigstore{Fulcio: fulcio, TSA: tsa, Root: tr, RootJSON: raw}, nil
}

// serve starts a private Sigstore whose Fulcio, with person set, issues a
// person's certificate only for a login the person's identity provider
// verifies (without it, for any token's sub), writes its root
// to root, then the URLs to env (renamed into place, so a reader never sees
// half of it).
func serve(env, root, person string) error {
	email, password, ok := strings.Cut(person, ":")
	if root == "" || person != "" && (!ok || email == "" || password == "") {
		return errors.New("usage: keylesssign -serve FILE -root FILE [-person EMAIL:PASSWORD]")
	}
	ss := testutil.New(tb{})
	vars := fmt.Sprintf("FULCIO_URL=%s\nTSA_URL=%s\n", ss.Fulcio, ss.TSA)
	if person != "" {
		idp := newIdentityProvider(email, password)
		ss.Person = idp.verify
		vars += "OIDC_ISSUER=" + idp.URL + "\n"
	}
	if err := os.WriteFile(root, ss.RootJSON, 0o600); err != nil {
		return err
	}
	if err := os.WriteFile(env+".tmp", []byte(vars), 0o600); err != nil {
		return err
	}
	return os.Rename(env+".tmp", env)
}

// run writes ss's trusted root to root and signs each repo@digest of refs in
// the registry at host as the CI identity subject; with proof, attests
// each adapter's conformance proof instead. A proof:repo@digest ref gets
// its proof attested by attester (subject when empty) whatever proof says.
func run(ctx context.Context, ss *testutil.Sigstore, root, host, subject, issuer, repository, ref string, proof bool, attester string, refs []string) error {
	if root == "" || host == "" || subject == "" || repository == "" || len(refs) == 0 {
		return errors.New("usage: keylesssign -root FILE -registry HOST:PORT -subject URI -repository URL REPO@DIGEST")
	}
	if err := os.WriteFile(root, ss.RootJSON, 0o600); err != nil {
		return err
	}
	signer := func(subject string) (signing.Signer, error) {
		token := testutil.CIToken(subject, issuer, repository, ref)
		return signing.Keyless(ss.Fulcio, ss.TSA, "", func(context.Context) (string, error) { return token, nil }, ss.Root)
	}
	s, err := signer(subject)
	if err != nil {
		return err
	}
	as := s
	if attester != "" {
		if as, err = signer(attester); err != nil {
			return err
		}
	}
	reg := publish.NewClient(authn.DefaultKeychain, host)
	for _, r := range refs {
		r, proved := strings.CutPrefix(r, "proof:")
		repo, digest, ok := strings.Cut(r, "@")
		if !ok {
			return fmt.Errorf("%s: want REPO@DIGEST", r)
		}
		switch {
		case proved:
			err = attachProof(ctx, reg, as, host, repo, digest)
		case proof:
			err = attachProof(ctx, reg, s, host, repo, digest)
		default:
			err = publish.SignDigest(ctx, reg, s, host+"/"+repo, digest)
		}
		if err != nil {
			return fmt.Errorf("signing %s: %w", r, err)
		}
	}
	return nil
}
