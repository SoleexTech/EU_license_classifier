"""Key derivation: the standard library and pyca/cryptography."""

import hashlib

from cryptography.hazmat.primitives import hashes
from cryptography.hazmat.primitives.kdf.argon2 import Argon2id
from cryptography.hazmat.primitives.kdf.hkdf import HKDF
from cryptography.hazmat.primitives.kdf.pbkdf2 import PBKDF2HMAC
from cryptography.hazmat.primitives.kdf.scrypt import Scrypt


def standard_library(password, salt):
    first = hashlib.pbkdf2_hmac("sha256", password, salt, 600_000)
    second = hashlib.pbkdf2_hmac(hash_name="sha1", password=password, salt=salt, iterations=1000)
    third = hashlib.scrypt(password, salt=salt, n=2**14, r=8, p=1)
    return first, second, third


def hazmat(salt, info):
    return (
        PBKDF2HMAC(algorithm=hashes.SHA512(), length=32, salt=salt, iterations=600_000),
        HKDF(hashes.SHA256(), 32, salt, info),
        Scrypt(salt=salt, length=32, n=2**14, r=8, p=1),
        Argon2id(salt=salt, length=32, iterations=1, lanes=4, memory_cost=64 * 1024),
    )
