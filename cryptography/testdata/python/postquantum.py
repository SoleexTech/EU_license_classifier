"""Post-quantum and hybrid cryptography with pyca/cryptography."""

from cryptography.hazmat.primitives import hpke
from cryptography.hazmat.primitives.asymmetric import mldsa, mlkem, x25519
from cryptography.hazmat.primitives.asymmetric.mldsa import MLDSA87PublicKey, MLDSAMuHasher
from cryptography.hazmat.primitives.hpke import AEAD, KDF, KEM, Suite
from cryptography.hazmat.primitives.serialization import (
    MLDSA44Ed25519PrivateKey,
    load_ssh_private_key,
)


def key_encapsulation(seed, peer):
    private_key = mlkem.MLKEM768PrivateKey.generate()
    strong = mlkem.MLKEM1024PrivateKey.from_seed_bytes(seed)
    shared, ciphertext = mlkem.MLKEM768PublicKey.from_public_bytes(peer).encapsulate()
    return private_key, strong, shared, ciphertext


def signatures(message, signature, peer: MLDSA87PublicKey):
    small = mldsa.MLDSA44PrivateKey.generate()
    medium = mldsa.MLDSA65PrivateKey.generate()
    peer.verify(signature, message)
    return small, medium, MLDSAMuHasher(peer)


def classical_suite(message, public_key):
    suite = Suite(KEM.X25519, KDF.HKDF_SHA256, AEAD.AES_128_GCM)
    return suite.encrypt(message, public_key)


def resistant_suite():
    return hpke.Suite(hpke.KEM.MLKEM1024, hpke.KDF.SHAKE256, hpke.AEAD.CHACHA20_POLY1305)


def hybrid_suite():
    key = hpke.MLKEM768X25519PrivateKey(mlkem.MLKEM768PrivateKey.generate(), x25519.X25519PrivateKey.generate())
    suite = Suite(aead=AEAD.AES_256_GCM, kdf=KDF.HKDF_SHA384, kem=KEM.MLKEM768_X25519)
    return key, suite, KEM.MLKEM1024_P384.enc_length()


def ssh_key(data):
    key = load_ssh_private_key(data, password=None)
    return isinstance(key, MLDSA44Ed25519PrivateKey)
