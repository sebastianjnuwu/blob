package auth

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"errors"
	"io"
	"strings"

	"blob/src/config"
)

const secretEncPrefix = "enc:v1:"

func encryptionKeyMaterial() ([]byte, bool) {
	if config.Env == nil {
		return nil, false
	}
	if config.Env.EncryptionKey != "" {
		sum := sha256.Sum256([]byte(config.Env.EncryptionKey))
		return sum[:], true
	}
	if config.Env.MasterToken != "" {
		sum := sha256.Sum256([]byte("blob:s3-secret:" + config.Env.MasterToken))
		return sum[:], true
	}
	return nil, false
}

// EncryptSecret encrypts an S3 secret at rest using AES-256-GCM with a key
// derived from BLOB_ENCRYPTION_KEY (or BLOB_MASTER_TOKEN as fallback).
// Returns plaintext unchanged if neither key is configured.
func EncryptSecret(plaintext string) (string, error) {
	if plaintext == "" || strings.HasPrefix(plaintext, secretEncPrefix) {
		return plaintext, nil
	}
	key, ok := encryptionKeyMaterial()
	if !ok {
		return plaintext, nil
	}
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
	sealed := gcm.Seal(nonce, nonce, []byte(plaintext), nil)
	return secretEncPrefix + base64.StdEncoding.EncodeToString(sealed), nil
}

// DecryptSecret decrypts an AES-256-GCM encrypted S3 secret. Legacy plaintext
// values (without the "enc:v1:" prefix) are returned unchanged for backward
// compatibility.
func DecryptSecret(stored string) (string, error) {
	if !strings.HasPrefix(stored, secretEncPrefix) {
		return stored, nil
	}
	key, ok := encryptionKeyMaterial()
	if !ok {
		return "", errors.New("encryption key not configured to decrypt S3 secret")
	}
	raw, err := base64.StdEncoding.DecodeString(strings.TrimPrefix(stored, secretEncPrefix))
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
	nonceSize := gcm.NonceSize()
	if len(raw) < nonceSize {
		return "", errors.New("invalid encrypted secret payload")
	}
	plain, err := gcm.Open(nil, raw[:nonceSize], raw[nonceSize:], nil)
	if err != nil {
		return "", err
	}
	return string(plain), nil
}
