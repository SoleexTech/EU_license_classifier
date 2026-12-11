package src

import (
	"crypto/hkdf"
	"crypto/hmac"
	"crypto/sha256"
	"crypto/sha512"
	"hash"

	"golang.org/x/crypto/argon2"
	"golang.org/x/crypto/bcrypt"
	"golang.org/x/crypto/pbkdf2"
	"golang.org/x/crypto/sha3"
)

// macs computes HMAC-SHA-256 and HMAC-SHA-512.
func macs(key, msg []byte) ([]byte, []byte) {
	a := hmac.New(sha256.New, key)
	a.Write(msg)
	b := hmac.New(func() hash.Hash { return sha512.New() }, key)
	b.Write(msg)
	return a.Sum(nil), b.Sum(nil)
}

// derive derives keys from a secret and from a password.
func derive(secret, salt []byte, password string) {
	hkdf.Key(sha256.New, secret, salt, "info", 32)
	pbkdf2.Key([]byte(password), salt, 600000, 32, sha3.New256)
	argon2.IDKey([]byte(password), salt, 1, 64*1024, 4, 32)
	bcrypt.GenerateFromPassword([]byte(password), bcrypt.DefaultCost)
}
