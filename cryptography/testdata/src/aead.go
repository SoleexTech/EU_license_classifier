// Package src holds Go files that the cryptography tests scan. They are not
// compiled.
package src

import (
	"crypto/aes"
	"crypto/cipher"

	"golang.org/x/crypto/chacha20poly1305"
)

// sealAES256 uses AES-256-GCM: the key is 32 bytes.
func sealAES256(plaintext []byte) []byte {
	key := make([]byte, 32)
	block, err := aes.NewCipher(key)
	if err != nil {
		panic(err)
	}
	aead, err := cipher.NewGCM(block)
	if err != nil {
		panic(err)
	}
	return aead.Seal(nil, make([]byte, aead.NonceSize()), plaintext, nil)
}

// sealAES128 uses AES-128-GCM with a key written as a string.
func sealAES128(plaintext []byte) []byte {
	block, _ := aes.NewCipher([]byte("0123456789abcdef"))
	aead, _ := cipher.NewGCMWithRandomNonce(block)
	return aead.Seal(nil, nil, plaintext, nil)
}

// sealUnknownKey uses AES-GCM with a key whose size the file does not show.
func sealUnknownKey(key, plaintext []byte) []byte {
	block, _ := aes.NewCipher(key)
	aead, _ := cipher.NewGCM(block)
	return aead.Seal(nil, make([]byte, 12), plaintext, nil)
}

// sealChaCha uses ChaCha20-Poly1305 and XChaCha20-Poly1305.
func sealChaCha(key, plaintext []byte) ([]byte, []byte) {
	a, _ := chacha20poly1305.New(key)
	x, _ := chacha20poly1305.NewX(key)
	return a.Seal(nil, make([]byte, chacha20poly1305.NonceSize), plaintext, nil),
		x.Seal(nil, make([]byte, chacha20poly1305.NonceSizeX), plaintext, nil)
}
