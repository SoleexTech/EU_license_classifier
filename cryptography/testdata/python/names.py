"""How names reach the scanner: imports, aliases and values in variables.

The last part holds text that looks like cryptography and is none.
"""

import hashlib as h
import cryptography.hazmat.primitives.hashes
import cryptography.hazmat.primitives.asymmetric.rsa as rsa_keys
from cryptography.hazmat.primitives.ciphers import (
    Cipher,
    algorithms as alg,
    modes,
)

from . import hashlib as local_hashlib  # a module of this program

KEY = b"0123456789abcdef"


def aliases():
    h.sha256(b"x")
    cryptography.hazmat.primitives.hashes.SHA512()
    rsa_keys.generate_private_key(65537, 3072)
    return Cipher(alg.AES(KEY), modes.CBC(bytes(16)))


def changed():
    bits = 2048
    bits = 4096
    return rsa_keys.generate_private_key(65537, bits)


def shared_variable():
    algorithm = cryptography.hazmat.primitives.hashes.SHA384()
    print(algorithm.name)
    return cryptography.hazmat.primitives.hashes.Hash(algorithm)


def not_cryptography(other):
    local_hashlib.md5(b"x")
    other.md5(b"x")
    text = "hashlib.md5(data)"
    # hashlib.md5(data)
    return f"{text} is {other.sha1}"


NOTE = """
hashlib.sha1(data) inside a string is text.
"""
