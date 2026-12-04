package src

import (
	"crypto"
	"crypto/dsa"
	"crypto/ecdh"
	"crypto/ecdsa"
	"crypto/ed25519"
	"crypto/elliptic"
	"crypto/mldsa"
	"crypto/mlkem"
	"crypto/rand"
	"crypto/rsa"
	"crypto/sha256"
)

const rsaBits = 2048

// keys generates one key of each kind.
func keys() {
	priv, _ := rsa.GenerateKey(rand.Reader, rsaBits)
	digest := sha256.Sum256([]byte("message"))
	rsa.SignPSS(rand.Reader, priv, crypto.SHA256, digest[:], nil)
	rsa.SignPKCS1v15(rand.Reader, priv, crypto.SHA1, digest[:20])
	rsa.EncryptOAEP(sha256.New(), rand.Reader, &priv.PublicKey, []byte("secret"), nil)

	ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	ed25519.GenerateKey(rand.Reader)
	ecdh.X25519().GenerateKey(rand.Reader)

	mlkem.GenerateKey768()
	mldsa.GenerateKey(mldsa.MLDSA65())

	var params dsa.Parameters
	dsa.GenerateParameters(&params, rand.Reader, dsa.L2048N256)
}
