# Security policy

Security fixes target the latest release. Run xshr behind HTTPS, keep publishing
tokens and full share URLs private, and never expose its data directory.

Report suspected vulnerabilities privately through the repository's
[Security advisories](https://github.com/sincerefly/xshr/security/advisories).
If private reporting is unavailable, open an issue asking for a private
contact channel without including exploit details, credentials, or real data.

Include the version, reproducible steps using synthetic data, expected and actual
behavior, and potential impact. Do not test against other people's servers.

Shares are bearer links, not identity-based access control. Expiry, rotation
and deletion cannot revoke copies already downloaded. See the
[architecture and trust model](docs/architecture.md).
