package src

import (
	stdaes "crypto/aes"
	_ "crypto/sha512"
	"crypto/subtle"
)

type hasher struct{}

func (hasher) Sum(b []byte) []byte { return b }

// names uses an import alias, a blank import, a package the scanner
// excludes, and a variable that shadows a package name.
func names(key []byte) {
	stdaes.NewCipher(key)
	subtle.ConstantTimeCompare(key, key)
	sha1 := hasher{}
	sha1.Sum(key)
}
