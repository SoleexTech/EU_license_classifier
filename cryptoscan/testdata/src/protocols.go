package src

import (
	"crypto/tls"
	"crypto/x509"

	"golang.org/x/crypto/ssh"
)

// tlsConfig allows TLS 1.0, an insecure cipher suite and no certificate
// verification.
func tlsConfig() *tls.Config {
	cfg := &tls.Config{
		MinVersion: tls.VersionTLS10,
		MaxVersion: tls.VersionTLS13,
		CipherSuites: []uint16{
			tls.TLS_RSA_WITH_RC4_128_SHA,
			tls.TLS_ECDHE_RSA_WITH_AES_128_GCM_SHA256,
		},
		CurvePreferences:   []tls.CurveID{tls.X25519MLKEM768, tls.X25519},
		InsecureSkipVerify: true,
	}
	cfg.InsecureSkipVerify = true
	return cfg
}

// certificateTemplate signs with SHA-1.
var certificateTemplate = x509.Certificate{SignatureAlgorithm: x509.SHA1WithRSA}

// sshConfig accepts any host key and allows an insecure cipher.
func sshConfig() *ssh.ClientConfig {
	return &ssh.ClientConfig{
		HostKeyCallback: ssh.InsecureIgnoreHostKey(),
		Config: ssh.Config{
			Ciphers:      []string{ssh.InsecureCipherAES128CBC, ssh.CipherAES256GCM},
			KeyExchanges: []string{ssh.KeyExchangeMLKEM768X25519},
		},
	}
}
