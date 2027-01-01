"""Symmetric encryption with pyca/cryptography."""

import os
import secrets

from cryptography.fernet import Fernet
from cryptography.hazmat.decrepit.ciphers import algorithms as decrepit
from cryptography.hazmat.decrepit.ciphers.algorithms import Blowfish
from cryptography.hazmat.primitives import cmac, keywrap, poly1305
from cryptography.hazmat.primitives.ciphers import Cipher, algorithms, modes
from cryptography.hazmat.primitives.ciphers.aead import AESGCM, ChaCha20Poly1305

KEY_BYTES = 32


def gcm(plaintext):
    key = os.urandom(32)
    iv = os.urandom(12)
    cipher = Cipher(algorithms.AES(key), modes.GCM(iv))
    return cipher.encryptor().update(plaintext)


def cbc():
    key = secrets.token_bytes(16)
    return Cipher(algorithms.AES(key), mode=modes.CBC(os.urandom(16)))


def ctr():
    key = os.urandom(KEY_BYTES - 8)
    return Cipher(algorithms.AES(key), modes.CTR(os.urandom(16)))


def key_from_caller(key, nonce):
    return Cipher(algorithms.AES(key), modes.CTR(nonce))


def ecb(key):
    return Cipher(algorithms.AES256(key), modes.ECB())


def triple_des(key, iv):
    return Cipher(algorithms.TripleDES(key), modes.CBC(iv))


def blowfish(key, iv):
    return Cipher(Blowfish(key), modes.CFB(iv))


def stream(key, nonce):
    old = Cipher(decrepit.ARC4(key), mode=None)
    new = Cipher(algorithms.ChaCha20(key, nonce), mode=None)
    return old, new


def parts_in_variables(key, iv):
    mode = modes.CBC(iv)
    algorithm = algorithms.AES(key)
    return Cipher(algorithm, mode)


def aead():
    key = AESGCM.generate_key(bit_length=256)
    sealed = AESGCM(key)
    chacha = ChaCha20Poly1305(ChaCha20Poly1305.generate_key())
    token = Fernet(Fernet.generate_key())
    return sealed, chacha, token


def macs(key):
    block = cmac.CMAC(algorithms.AES(key))
    one_time = poly1305.Poly1305(key)
    wrapped = keywrap.aes_key_wrap(os.urandom(32), key)
    return block, one_time, wrapped


def chunks(data):
    from cryptography.cobblestone import Cobblestone128Encryptor

    encryptor = Cobblestone128Encryptor(Cobblestone128Encryptor.generate_key(), context=b"backup")
    return encryptor.update(data) + encryptor.finalize()


def decrepit_mode(key, iv):
    from cryptography.hazmat.decrepit.ciphers.modes import CFB8

    return Cipher(algorithms.AES256(key), CFB8(iv))


def larger_key():
    from cryptography.cobblestone import Cobblestone256Encryptor

    return Cobblestone256Encryptor.generate_key()
