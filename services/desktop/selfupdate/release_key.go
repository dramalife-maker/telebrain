package selfupdate

import "crypto/ed25519"

// releasePublicKey is the base64 public key whose signature a release must carry. It is never blank: the default
// source of a build without the updatetest tag carries it. `telebrain release keygen` writes a key pair and prints
// this value.
const releasePublicKey = "LiWXTjJJnDPUC4Bw2u/MfuU7utvilVw+svAAknrTqLA="

// ReleaseKey is the public key of releasePublicKey, nil when it is blank.
func ReleaseKey() (ed25519.PublicKey, error) {
	if releasePublicKey == "" {
		return nil, nil
	}
	return ParsePublicKey(releasePublicKey)
}

// releaseKey is ReleaseKey; a malformed releasePublicKey stops the program at start.
var releaseKey = func() ed25519.PublicKey {
	key, err := ReleaseKey()
	if err != nil {
		panic(err)
	}
	return key
}()
