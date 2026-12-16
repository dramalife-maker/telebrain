// Package releasecmd groups the commands that sign a release for the self-update of the tray build.
package releasecmd

import (
	"bytes"
	"crypto/ed25519"
	"crypto/rand"
	"crypto/sha256"
	"crypto/x509"
	"encoding/base64"
	"encoding/pem"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"

	"telebrain/services/desktop/selfupdate"

	"github.com/spf13/cobra"
)

// pemType is the PEM block type of a private release key.
const pemType = "PRIVATE KEY"

// Command is the `release` command; without a subcommand it prints its help.
var Command = &cobra.Command{
	Use:   "release",
	Short: "sign releases for the self-update",
	RunE: func(command *cobra.Command, _ []string) error {
		return command.Help()
	},
}

var keygenCommand = &cobra.Command{
	Use:   "keygen <private-key-file>",
	Short: "write a new release key pair and print its public key",
	Args:  cobra.ExactArgs(1),
	RunE: func(command *cobra.Command, arguments []string) error {
		return Keygen(arguments[0], command.OutOrStdout())
	},
}

var signCommand = &cobra.Command{
	Use:   "sign --key <private-key-file> <file>...",
	Short: "write the signature sidecar <file>.sig of each file",
	Args:  cobra.MinimumNArgs(1),
	RunE: func(command *cobra.Command, arguments []string) error {
		keyPath, err := command.Flags().GetString("key")
		if err != nil {
			return err
		}
		key, err := readPrivateKey(keyPath)
		if err != nil {
			return err
		}
		pinned, err := selfupdate.ReleaseKey()
		if err != nil {
			return err
		}
		return Sign(key, pinned, arguments, command.OutOrStdout())
	},
}

func init() {
	signCommand.Flags().String("key", "", "the private key file that keygen wrote")
	_ = signCommand.MarkFlagRequired("key")
	Command.AddCommand(keygenCommand)
	Command.AddCommand(signCommand)
}

// Keygen writes a new private release key to path, which must not exist, and prints its public key.
func Keygen(path string, out io.Writer) error {
	public, private, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		return fmt.Errorf("generate the release key: %w", err)
	}
	encoded, err := x509.MarshalPKCS8PrivateKey(private)
	if err != nil {
		return fmt.Errorf("encode the release key: %w", err)
	}
	file, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600)
	if err != nil {
		return fmt.Errorf("create %s: %w", path, err)
	}
	if err := pem.Encode(file, &pem.Block{Type: pemType, Bytes: encoded}); err != nil {
		_ = file.Close()
		return fmt.Errorf("write %s: %w", path, err)
	}
	if err := file.Close(); err != nil {
		return fmt.Errorf("write %s: %w", path, err)
	}
	_, err = fmt.Fprintf(out, "private key: %s\npublic key (releasePublicKey in services/desktop/selfupdate/release_key.go): %s\n", path, base64.StdEncoding.EncodeToString(public))
	return err
}

// Sign writes <file>.sig beside each file, signed with key. A pinned public key that is not the one of key refuses
// every file.
func Sign(key ed25519.PrivateKey, pinned ed25519.PublicKey, files []string, out io.Writer) error {
	public, _ := key.Public().(ed25519.PublicKey)
	if pinned != nil && !bytes.Equal(pinned, public) {
		return errors.New("this private key is not the release key the build pins")
	}
	for _, path := range files {
		content, err := os.ReadFile(path)
		if err != nil {
			return fmt.Errorf("read %s: %w", path, err)
		}
		digest := sha256.Sum256(content)
		name := filepath.Base(path)
		if err := os.WriteFile(path+selfupdate.SignatureSuffix, []byte(selfupdate.Sign(key, name, digest[:])), 0o644); err != nil {
			return fmt.Errorf("write the signature of %s: %w", path, err)
		}
		if _, err := fmt.Fprintf(out, "signed %s\n", name+selfupdate.SignatureSuffix); err != nil {
			return err
		}
	}
	return nil
}

func readPrivateKey(path string) (ed25519.PrivateKey, error) {
	content, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("read %s: %w", path, err)
	}
	block, _ := pem.Decode(content)
	if block == nil || block.Type != pemType {
		return nil, fmt.Errorf("%s is not a release key", path)
	}
	parsed, err := x509.ParsePKCS8PrivateKey(block.Bytes)
	if err != nil {
		return nil, fmt.Errorf("parse %s: %w", path, err)
	}
	key, isEd25519 := parsed.(ed25519.PrivateKey)
	if !isEd25519 {
		return nil, fmt.Errorf("%s is not an ed25519 key", path)
	}
	return key, nil
}
