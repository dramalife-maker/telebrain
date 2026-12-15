package selfupdate

import (
	"bytes"
	"context"
	"crypto/ed25519"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"
)

const (
	// SignatureSuffix ends the name of the sidecar of a release asset that holds its signature.
	SignatureSuffix = ".sig"
	// signatureLimit bounds the sidecar that is read.
	signatureLimit = 1024
)

// errUnsigned is a release whose executable has no signature of the release key, or a wrong one.
var errUnsigned = errors.New("the release has no valid signature of the release key")

// SignedLine is what the release key signs for the file name of the SHA256 digest: its line of checksums.txt.
func SignedLine(name string, digest []byte) []byte {
	return []byte(hex.EncodeToString(digest) + "  " + name)
}

// Sign is the content of the signature sidecar of the file name of the SHA256 digest.
func Sign(key ed25519.PrivateKey, name string, digest []byte) string {
	return base64.StdEncoding.EncodeToString(ed25519.Sign(key, SignedLine(name, digest))) + "\n"
}

// ParsePublicKey reads a release public key written as base64.
func ParsePublicKey(text string) (ed25519.PublicKey, error) {
	raw, err := base64.StdEncoding.DecodeString(strings.TrimSpace(text))
	if err != nil {
		return nil, fmt.Errorf("decode the release public key: %w", err)
	}
	if len(raw) != ed25519.PublicKeySize {
		return nil, fmt.Errorf("the release public key has %d bytes, want %d", len(raw), ed25519.PublicKeySize)
	}
	return ed25519.PublicKey(raw), nil
}

// verifySignature checks the content of a signature sidecar against the file name of the SHA256 digest.
func verifySignature(key ed25519.PublicKey, name string, digest []byte, content []byte) error {
	signature, err := base64.StdEncoding.DecodeString(string(bytes.TrimSpace(content)))
	if err != nil || len(signature) != ed25519.SignatureSize {
		return errUnsigned
	}
	if !ed25519.Verify(key, SignedLine(name, digest), signature) {
		return errUnsigned
	}
	return nil
}

// fetchSignature downloads the signature sidecar at the API URL of a release asset.
func fetchSignature(ctx context.Context, client *http.Client, url string) ([]byte, error) {
	request, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return nil, err
	}
	request.Header.Set("Accept", "application/octet-stream")
	response, err := client.Do(request)
	if err != nil {
		return nil, fmt.Errorf("download the signature: %w", err)
	}
	defer func() { _ = response.Body.Close() }()
	if response.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("download the signature: HTTP %d", response.StatusCode)
	}
	content, err := io.ReadAll(io.LimitReader(response.Body, signatureLimit+1))
	if err != nil {
		return nil, fmt.Errorf("read the signature: %w", err)
	}
	if len(content) > signatureLimit {
		return nil, errUnsigned
	}
	return content, nil
}
