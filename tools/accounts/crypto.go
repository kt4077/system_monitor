package accounts

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/base64"
	"errors"
	"io"
	"math/big"

	"golang.org/x/crypto/pbkdf2"
)

// The password never touches the disk: what is kept is its salt and a hash of
// the key derived from it, and the accounts are sealed with that key, so a
// copy of the database alone opens nothing.

const (
	keyLen     = 32
	saltLen    = 16
	iterations = 120000
)

// newSalt is a random salt, as base64.
func newSalt() (string, error) {
	b := make([]byte, saltLen)
	if _, err := io.ReadFull(rand.Reader, b); err != nil {
		return "", err
	}
	return base64.RawStdEncoding.EncodeToString(b), nil
}

// deriveKey is the key a password makes with the salt: PBKDF2-SHA256.
func deriveKey(password, salt string) []byte {
	raw, err := base64.RawStdEncoding.DecodeString(salt)
	if err != nil || len(raw) == 0 {
		raw = []byte(salt)
	}
	return pbkdf2.Key([]byte(password), raw, iterations, keyLen, sha256.New)
}

// hashKey is what proves a password: the key, hashed, so the key itself is
// not on the disk either.
func hashKey(key []byte) string {
	sum := sha256.Sum256(key)
	return base64.RawStdEncoding.EncodeToString(sum[:])
}

// sameHash compares in constant time, so a wrong password takes as long to
// find as the right one.
func sameHash(a, b string) bool {
	return subtle.ConstantTimeCompare([]byte(a), []byte(b)) == 1
}

// seal encrypts a secret with the key: AES-256-GCM, the nonce before the
// ciphertext.
func seal(key []byte, plain string) (string, error) {
	block, err := aes.NewCipher(key)
	if err != nil {
		return "", err
	}
	gcm, err := cipher.NewGCM(block)
	if err != nil {
		return "", err
	}
	nonce := make([]byte, gcm.NonceSize())
	if _, err := io.ReadFull(rand.Reader, nonce); err != nil {
		return "", err
	}
	out := gcm.Seal(nonce, nonce, []byte(plain), nil)
	return base64.RawStdEncoding.EncodeToString(out), nil
}

// open decrypts what seal wrote.
func open(key []byte, sealed string) (string, error) {
	raw, err := base64.RawStdEncoding.DecodeString(sealed)
	if err != nil {
		return "", err
	}
	block, err := aes.NewCipher(key)
	if err != nil {
		return "", err
	}
	gcm, err := cipher.NewGCM(block)
	if err != nil {
		return "", err
	}
	if len(raw) < gcm.NonceSize() {
		return "", errors.New("short secret")
	}
	nonce, body := raw[:gcm.NonceSize()], raw[gcm.NonceSize():]
	plain, err := gcm.Open(nil, nonce, body, nil)
	if err != nil {
		return "", err
	}
	return string(plain), nil
}

// randomPassword draws a password of twenty characters from the sets a site
// wants: lower, upper, digits and a few signs, without repeats that make it
// easier to guess.
func randomPassword() string {
	const sets = "abcdefghijkmnopqrstuvwxyzABCDEFGHJKLMNPQRSTUVWXYZ23456789!@#$%^&*"
	out := make([]byte, 20)
	for i := range out {
		n, err := rand.Int(rand.Reader, big.NewInt(int64(len(sets))))
		if err != nil {
			return ""
		}
		out[i] = sets[n.Int64()]
	}
	return string(out)
}
