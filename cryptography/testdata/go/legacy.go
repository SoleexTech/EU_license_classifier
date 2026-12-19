package src

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/des"
	"crypto/md5"
	"crypto/rc4"
	"crypto/sha1"
)

// fingerprint uses MD5 and SHA-1, which the Go documentation calls
// cryptographically broken.
func fingerprint(data []byte) ([16]byte, []byte) {
	h := sha1.New()
	h.Write(data)
	return md5.Sum(data), h.Sum(nil)
}

// tripleDES encrypts with 3DES in CBC mode.
func tripleDES(key, iv, data []byte) {
	block, _ := des.NewTripleDESCipher(key)
	cipher.NewCBCEncrypter(block, iv).CryptBlocks(data, data)
}

// streams uses RC4 and AES in CFB mode, which is deprecated.
func streams(key, iv, data []byte) {
	c, _ := rc4.NewCipher(key)
	c.XORKeyStream(data, data)
	var k [24]byte
	block, _ := aes.NewCipher(k[:])
	cipher.NewCFBEncrypter(block, iv).XORKeyStream(data, data)
}
