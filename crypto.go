// Copyright (C) by Ubaldo Porcheddu <ubaldo@eja.it>

package tai

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/pbkdf2"
	"crypto/rand"
	"crypto/sha256"
	"errors"
	"fmt"
	"io"
	"strings"
)

const (
	encryptedExt     = ".256"
	aesKeySize       = 32
	pbkdf2SaltSize   = 16
	pbkdf2Iterations = 600_000
)

var errDecryptFailed = errors.New("wrong password or corrupted file")

func isEncryptedPath(path string) bool {
	return strings.HasSuffix(strings.TrimSpace(path), encryptedExt)
}

func encryptAES256(plaintext []byte, password string) ([]byte, error) {
	salt := make([]byte, pbkdf2SaltSize)
	if _, err := io.ReadFull(rand.Reader, salt); err != nil {
		return nil, err
	}
	key, err := pbkdf2.Key(sha256.New, password, salt, pbkdf2Iterations, aesKeySize)
	if err != nil {
		return nil, err
	}
	defer clear(key)

	block, err := aes.NewCipher(key)
	if err != nil {
		return nil, err
	}
	gcm, err := cipher.NewGCM(block)
	if err != nil {
		return nil, err
	}
	nonce := make([]byte, gcm.NonceSize())
	if _, err := io.ReadFull(rand.Reader, nonce); err != nil {
		return nil, err
	}

	ciphertext := gcm.Seal(nil, nonce, plaintext, nil)
	out := make([]byte, 0, len(salt)+len(nonce)+len(ciphertext))
	out = append(out, salt...)
	out = append(out, nonce...)
	out = append(out, ciphertext...)
	return out, nil
}

func decryptAES256(data []byte, password string) ([]byte, error) {
	dummyKey := make([]byte, aesKeySize)
	block, err := aes.NewCipher(dummyKey)
	if err != nil {
		return nil, err
	}
	gcm, err := cipher.NewGCM(block)
	if err != nil {
		return nil, err
	}
	nonceSize := gcm.NonceSize()
	if len(data) < pbkdf2SaltSize+nonceSize+gcm.Overhead() {
		return nil, fmt.Errorf("%w", errDecryptFailed)
	}

	salt := data[:pbkdf2SaltSize]
	nonce := data[pbkdf2SaltSize : pbkdf2SaltSize+nonceSize]
	ciphertext := data[pbkdf2SaltSize+nonceSize:]

	key, err := pbkdf2.Key(sha256.New, password, salt, pbkdf2Iterations, aesKeySize)
	if err != nil {
		return nil, err
	}
	defer clear(key)

	block, err = aes.NewCipher(key)
	if err != nil {
		return nil, err
	}
	gcm, err = cipher.NewGCM(block)
	if err != nil {
		return nil, err
	}
	plaintext, err := gcm.Open(nil, nonce, ciphertext, nil)
	if err != nil {
		return nil, fmt.Errorf("%w", errDecryptFailed)
	}
	return plaintext, nil
}
