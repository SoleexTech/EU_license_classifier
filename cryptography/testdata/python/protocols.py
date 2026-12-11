"""TLS with the ssl module of the standard library."""

import ssl


def client():
    context = ssl.create_default_context()
    context.minimum_version = ssl.TLSVersion.TLSv1_2
    return context


def pinned_versions():
    tls10 = ssl.SSLContext(ssl.PROTOCOL_TLSv1)
    ssl30 = ssl.SSLContext(protocol=ssl.PROTOCOL_SSLv3)
    modern = ssl.SSLContext(ssl.PROTOCOL_TLS_CLIENT)
    plain = ssl.SSLContext()
    return tls10, ssl30, modern, plain


def unverified():
    context = ssl.create_default_context()
    context.check_hostname = False
    context.verify_mode = ssl.CERT_NONE
    context.maximum_version = ssl.TLSVersion.TLSv1_1
    return context
