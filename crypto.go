package almanac

import (
	"crypto/rand"
	"crypto/sha256"
	"fmt"
	"io"

	casket "github.com/CarriedWorldUniverse/casket-go"
	"golang.org/x/crypto/hkdf"
)

// secretKeyInfoPrefix namespaces almanac's per-secret key derivation so the
// same org seed can feed independent derivations across pillars.
const secretKeyInfoPrefix = "almanac-secret-v1:"

// deriveSecretKey derives the 32-byte per-secret key from the org seed and the
// secret's path: HKDF-SHA256(orgSeed, info="almanac-secret-v1:"+path). Binding
// the key to the path means each SecureParameter is sealed under a distinct key
// — two secrets at different paths never share a key.
func deriveSecretKey(orgSeed []byte, path string) ([]byte, error) {
	if len(orgSeed) == 0 {
		return nil, fmt.Errorf("almanac: deriveSecretKey: empty org seed")
	}
	r := hkdf.New(sha256.New, orgSeed, nil, []byte(secretKeyInfoPrefix+path))
	key := make([]byte, 32)
	if _, err := io.ReadFull(r, key); err != nil {
		return nil, fmt.Errorf("almanac: deriveSecretKey: %w", err)
	}
	return key, nil
}

// sealSecret seals plaintext for (org, path) under the derived per-secret key.
// It returns the casket envelope and the opaque 16-byte KeyRef (both to be
// base64-stored). casket's path-bound AAD — RepoIdentity=org, ObjectPath=path —
// gives entry-swap protection: a sealed value only opens at its own path in its
// own org.
func sealSecret(orgSeed []byte, org, path string, plaintext []byte) (envelope []byte, keyRef [16]byte, err error) {
	key, err := deriveSecretKey(orgSeed, path)
	if err != nil {
		return nil, keyRef, err
	}
	if _, err := io.ReadFull(rand.Reader, keyRef[:]); err != nil {
		return nil, keyRef, fmt.Errorf("almanac: sealSecret: keyref: %w", err)
	}
	env, err := casket.Seal(key, plaintext, casket.SealOptions{
		KeyType:      casket.KeyTypeDerivedRepo,
		KeyRef:       keyRef,
		RepoIdentity: []byte(org),
		ObjectPath:   []byte(path),
	})
	if err != nil {
		return nil, keyRef, fmt.Errorf("almanac: sealSecret: %w", err)
	}
	return env, keyRef, nil
}

// openSecret decrypts a sealed envelope for (org, path). The AAD (org, path)
// must match what it was sealed under; a wrong org or path fails to open.
func openSecret(orgSeed []byte, org, path string, envelope []byte) ([]byte, error) {
	key, err := deriveSecretKey(orgSeed, path)
	if err != nil {
		return nil, err
	}
	plaintext, _, err := casket.Open(key, envelope, []byte(org), []byte(path))
	if err != nil {
		return nil, fmt.Errorf("almanac: openSecret: %w", err)
	}
	return plaintext, nil
}
