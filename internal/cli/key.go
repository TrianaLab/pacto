package cli

import (
	"crypto"
	"crypto/ecdsa"
	"crypto/ed25519"
	"crypto/elliptic"
	"crypto/mldsa"
	"crypto/rand"
	"crypto/x509"
	"encoding/pem"
	"errors"
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/spf13/cobra"

	"github.com/trianalab/pacto/v4/pkg/delivery"
	"github.com/trianalab/pacto/v4/pkg/signing"
)

// keyAlgorithms are the keys pacto key generate creates, each a key every
// Pacto verifier accepts. The ML-DSA keys are post-quantum (FIPS 204).
var keyAlgorithms = map[string]func() (crypto.Signer, error){
	"ml-dsa-44": func() (crypto.Signer, error) { return mldsa.GenerateKey(mldsa.MLDSA44()) },
	"ml-dsa-65": func() (crypto.Signer, error) { return mldsa.GenerateKey(mldsa.MLDSA65()) },
	"ml-dsa-87": func() (crypto.Signer, error) { return mldsa.GenerateKey(mldsa.MLDSA87()) },
	"ecdsa-p256": func() (crypto.Signer, error) {
		return ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	},
	"ed25519": func() (crypto.Signer, error) {
		_, k, err := ed25519.GenerateKey(rand.Reader)
		return k, err
	},
}

func newKeyCommand() *cobra.Command {
	cmd := &cobra.Command{
		Use:   "key",
		Short: "Create signing keys Pacto verifies",
	}
	cmd.AddCommand(newKeyGenerateCommand())
	return cmd
}

func newKeyGenerateCommand() *cobra.Command {
	names := slices.Sorted(maps.Keys(keyAlgorithms))
	cmd := &cobra.Command{
		Use:   "generate <name>",
		Short: "Create a signing key pair: <name>.key (PKCS#8, 0600) and <name>.pub",
		Long: "Creates a signing key pair in --out: <name>.key, the PKCS#8 PEM private key (mode 0600), and <name>.pub, " +
			"the PEM public key a trust config lists as publicKey. Pass the private key to --sign-key or --key. " +
			"--algorithm ml-dsa-44, ml-dsa-65 or ml-dsa-87 creates a post-quantum ML-DSA key (FIPS 204), which a trust " +
			"config with requirePostQuantum requires; Flux and cosign verify ML-DSA only experimentally, so sign what " +
			"Flux verifies with ecdsa-p256 (the default). An existing file is never overwritten.",
		Example: `  # A post-quantum key for records under requirePostQuantum
  pacto key generate recorder --algorithm ml-dsa-65`,
		Args: cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			alg, _ := cmd.Flags().GetString("algorithm")
			gen, ok := keyAlgorithms[alg]
			if !ok {
				return fmt.Errorf("--algorithm %q is not one of %s", alg, strings.Join(names, ", "))
			}
			if filepath.Base(args[0]) != args[0] || args[0] == ".." {
				return fmt.Errorf("the key name %q is a file name, not a path: use --out for the directory", args[0])
			}
			dir, _ := cmd.Flags().GetString("out")
			key, _ := gen() // crypto/rand never fails
			der, _ := x509.MarshalPKCS8PrivateKey(key)
			pub, _ := delivery.PublicKeyPEM(key.Public()) // every algorithm above marshals
			priv, pubPath := filepath.Join(dir, args[0]+".key"), filepath.Join(dir, args[0]+".pub")
			if err := writeNew(priv, pem.EncodeToMemory(&pem.Block{Type: "PRIVATE KEY", Bytes: der}), 0o600); err != nil {
				return err
			}
			if err := writeNew(pubPath, []byte(pub), 0o644); err != nil {
				_ = os.Remove(priv)
				return err
			}
			kp, _ := signing.FromPrivateKey(key)
			_, _ = fmt.Fprintf(cmd.OutOrStdout(), "Wrote %s and %s (%s, hint %s)\n", priv, pubPath, kp.GetKeyAlgorithm(), signing.Hint(key.Public()))
			return nil
		},
	}
	cmd.Flags().String("algorithm", "ecdsa-p256", "key algorithm: "+strings.Join(names, ", "))
	cmd.Flags().String("out", ".", "directory the key files are written to")
	return cmd
}

// writeNew writes data to a file that must not exist yet.
func writeNew(path string, data []byte, mode os.FileMode) error {
	f, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, mode)
	if err != nil {
		return err
	}
	_, err = f.Write(data)
	return errors.Join(err, f.Close())
}
