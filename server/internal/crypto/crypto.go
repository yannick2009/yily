package crypto

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"encoding/base64"
	"errors"
	"fmt"
	"io"
	"strings"

	"github.com/yannick2009/yily/internal/id"
)

const (
	versionPrefix = "v1"
	keySize       = 32
	nonceSize     = 12
)

var (
	ErrInvalidKeyLength   = errors.New("master key must be exactly 32 bytes")
	ErrMalformedPayload   = errors.New("malformed encrypted payload")
	ErrUnsupportedVersion = errors.New("unsupported encryption envelope version")
	ErrDecryptionFailed   = errors.New("decryption failed: invalid ciphertext or authentication tag")
)

// Encrypt encrypts a variable value using AES-256-GCM and returns a versioned envelope.
func Encrypt(plaintext string, masterKey []byte, variableID id.ID, version int) (string, error) {
	return EncryptWithAAD(plaintext, masterKey, buildAAD(variableID, version))
}

// EncryptWithAAD encrypts plaintext using AES-256-GCM with caller-provided
// additional authenticated data and returns a versioned envelope. The AAD binds
// the ciphertext to its purpose, so a payload cannot be moved to another
// record or field without failing authentication.
func EncryptWithAAD(plaintext string, masterKey, aad []byte) (string, error) {
	if len(masterKey) != keySize {
		return "", ErrInvalidKeyLength
	}

	block, err := aes.NewCipher(masterKey)
	if err != nil {
		return "", err
	}

	gcm, err := cipher.NewGCM(block)
	if err != nil {
		return "", err
	}

	nonce := make([]byte, nonceSize)
	if _, err := io.ReadFull(rand.Reader, nonce); err != nil {
		return "", err
	}

	ciphertext := gcm.Seal(nil, nonce, []byte(plaintext), aad)

	nonceB64 := base64.StdEncoding.EncodeToString(nonce)
	ciphertextB64 := base64.StdEncoding.EncodeToString(ciphertext)

	return fmt.Sprintf("%s:%s:%s", versionPrefix, nonceB64, ciphertextB64), nil
}

// Decrypt authenticates and decrypts a variable value envelope using AES-256-GCM.
func Decrypt(payload string, masterKey []byte, variableID id.ID, version int) (string, error) {
	return DecryptWithAAD(payload, masterKey, buildAAD(variableID, version))
}

// DecryptWithAAD authenticates and decrypts an envelope using AES-256-GCM with
// caller-provided additional authenticated data.
func DecryptWithAAD(payload string, masterKey, aad []byte) (string, error) {
	if len(masterKey) != keySize {
		return "", ErrInvalidKeyLength
	}

	parts := strings.Split(payload, ":")
	if len(parts) != 3 {
		return "", ErrMalformedPayload
	}

	if parts[0] != versionPrefix {
		return "", fmt.Errorf("%w: %q", ErrUnsupportedVersion, parts[0])
	}

	nonce, err := base64.StdEncoding.DecodeString(parts[1])
	if err != nil || len(nonce) != nonceSize {
		return "", ErrMalformedPayload
	}

	ciphertext, err := base64.StdEncoding.DecodeString(parts[2])
	if err != nil {
		return "", ErrMalformedPayload
	}

	block, err := aes.NewCipher(masterKey)
	if err != nil {
		return "", err
	}

	gcm, err := cipher.NewGCM(block)
	if err != nil {
		return "", err
	}

	if len(ciphertext) < gcm.Overhead() {
		return "", ErrMalformedPayload
	}

	plaintext, err := gcm.Open(nil, nonce, ciphertext, aad)
	if err != nil {
		return "", ErrDecryptionFailed
	}

	return string(plaintext), nil
}

// buildAAD constructs the authenticated data bound to a variable and its version.
// e.g., "yily:<variableID>:<version>"
func buildAAD(variableID id.ID, version int) []byte {
	return fmt.Appendf(nil, "yily:%s:%d", variableID, version)
}
