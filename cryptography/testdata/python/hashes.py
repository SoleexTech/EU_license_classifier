"""Hash functions and MACs: the standard library and pyca/cryptography."""

import hashlib
import hmac
from hashlib import sha1 as legacy_sha1

from cryptography.hazmat.primitives import hashes

ALGORITHM = "sha256"


def digests(data, name):
    hashlib.sha256(data).hexdigest()
    hashlib.md5(data, usedforsecurity=False)
    hashlib.new("sha3_256", data)
    hashlib.new(ALGORITHM, data)
    hashlib.new(name, data)  # the name is not known here
    legacy_sha1(data)
    hashlib.blake2b(data, digest_size=32)
    with open("archive.bin", "rb") as archive:
        hashlib.file_digest(archive, "sha512")


def tags(key, data):
    hmac.new(key, data, hashlib.sha256)
    hmac.new(key, data, digestmod="sha384")
    hmac.new(key, data, "md5")
    hmac.digest(key, data, digest=hashlib.sha512)
    hmac.new(key, data, digestmod=lambda: hashlib.sha3_512())


def hazmat(data):
    digest = hashes.Hash(hashes.SHA256())
    digest.update(data)
    old = hashes.Hash(hashes.MD5())
    xof = hashes.XOFHash(hashes.SHAKE128(digest_size=32))
    return digest, old, xof
