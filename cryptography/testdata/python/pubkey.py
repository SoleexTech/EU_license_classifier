"""Public-key cryptography with pyca/cryptography."""

from cryptography.hazmat.primitives import hashes
from cryptography.hazmat.primitives.asymmetric import dh, dsa, ec, ed25519, padding, rsa, x25519
from cryptography.hazmat.primitives.asymmetric.ed448 import Ed448PrivateKey

RSA_BITS = 4096


def rsa_keys(bits):
    first = rsa.generate_private_key(public_exponent=65537, key_size=2048)
    second = rsa.generate_private_key(65537, RSA_BITS)
    third = rsa.generate_private_key(65537, bits)
    return first, second, third


def rsa_use(key, message, ciphertext):
    pss = padding.PSS(mgf=padding.MGF1(hashes.SHA256()), salt_length=32)
    key.sign(message, pss, hashes.SHA256())
    key.sign(message, padding.PKCS1v15(), hashes.SHA1())
    oaep = padding.OAEP(mgf=padding.MGF1(algorithm=hashes.SHA1()), algorithm=hashes.SHA256(), label=None)
    return key.decrypt(ciphertext, oaep)


def curves():
    p256 = ec.generate_private_key(ec.SECP256R1())
    p384 = ec.generate_private_key(curve=ec.SECP384R1())
    brainpool = ec.generate_private_key(ec.BrainpoolP256R1())
    derived = ec.derive_private_key(1234, ec.SECP256K1())
    return p256, p384, brainpool, derived


def signatures(key, peer, message):
    key.sign(message, ec.ECDSA(hashes.SHA256()))
    key.sign(message, ec.ECDSA(hashes.SHA1()))
    key.exchange(ec.ECDH(), peer)
    if isinstance(key, rsa.RSAPrivateKey):
        return None
    return ed25519.Ed25519PrivateKey.generate(), Ed448PrivateKey.generate(), x25519.X25519PrivateKey.generate()


def legacy():
    old = dsa.generate_private_key(key_size=2048)
    parameters = dh.generate_parameters(generator=2, key_size=2048)
    return old, parameters
