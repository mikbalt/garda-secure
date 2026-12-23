# Private CA (removed)

GARDA no longer ships a private CA ([D-197](decisions/D-197-the-vendor-installer-is-non-interactive-and-gets-lets-encrypt.md),
superseding D-125). Every server has a public DNS name and a Let's Encrypt certificate that
the installer gets; no device needs a CA installed. See [Certificates](ops/certificates.md).
