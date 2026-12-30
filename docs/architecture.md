# Architecture

xshr is a single-process, single-binary service for temporary artifact sharing.
The CLI (Cobra) talks to a Chi HTTP API; only the server owns storage. Markdown
uses Goldmark, managed HTML uses a restricted semantic subset, and the local
filesystem is the source of truth. No database, Redis, or runtime CDN is needed.

## Storage and lifecycle

Each space has separate publishing token hashes. Each share has a random ID,
read-key hash, credential generation, revision, entry and absolute expiry.
The store holds a process-level flock and reconstructs an in-memory index from
metadata at startup. Uploads stage files and rendered pages, atomically commit
a revision and update the index; concurrent writers use revision conflicts
rather than silently overwriting. File access is constrained by os.OpenRoot.
GC runs at startup and on a configurable interval; every read independently
checks expiry. Revocation is immediate for new requests, physical cleanup may
follow later. See [configuration](configuration.md).

## Rendering and trust

Managed templates and independent styles can be embedded or supplied as local
files. Managed content is parsed and sanitized; only xshr-inserted scripts
receive CSP hashes recorded at publication. Older revisions without hashes
receive only the fixed current built-in hashes (republish if old scripts no
longer work after an upgrade). Standalone HTML explicitly permits local classic
script execution inside an opaque-origin CSP sandbox; it cannot access
persistent browser storage or other shares through its scripts. Remote
resources, network requests and arbitrary inline scripts in managed mode are
not supported. External HTTP, HTTPS and mailto links are allowed in managed content;
they are ordinary navigation, not remote embedded resources. Unsupported navigation targets are removed while retaining link text. Local links may include fragments; parent traversal and external images remain disallowed.

## Authorization and operations

A complete read URL is a bearer capability granting access to every file in
that share. The server validates it, sets a short-lived path-scoped HttpOnly
cookie and redirects to a clean URL. Every file request checks authorization.
No public directory or share discovery API exists. Publishing and administrator
tokens are independent of share read keys. Do not expose credentials in logs,
chat, Git, or external previews. Use HTTPS and a dedicated data volume; disable
proxy query logging and caching. Deletion and TTL do not revoke downloaded
copies. Do not share workplace material without authorization and redaction.

See [deployment](deploy.md), [CLI contract](cli.md) and
[presentation](presentation-v1.1.md).
