# Deploy xshr

## Choose the task

- Existing server: install the client, configure the server URL, space and token, run `xshr doctor --json`. See [publishing skill](../skills/publish/SKILL.md).
- New server: confirm the target Linux host, DNS name and permission to configure an HTTPS reverse proxy. Inspect existing services and port usage. Use a dedicated data volume.
- Publishing only: do not install or reconfigure a server. Use the existing client and approved input files.

## First deployment (Docker Compose)

Requirements: Git, Docker with Compose, a domain pointing to the host, and a reverse proxy with HTTPS. The example maps port 8080 to loopback only.

From a fresh clone:

```sh
git clone https://github.com/sincerefly/xshr.git
cd xshr
docker compose -f deploy/compose.yaml pull
docker run --rm ghcr.io/sincerefly/xshr:v0.1.1 token generate --json
docker run --rm ghcr.io/sincerefly/xshr:v0.1.1 token generate --json
```

Run token generation in a private terminal or capture its output directly into a protected secret store. Assign the two outputs to publisher and administrator respectively. Put only their hash values in the server config. Keep the original publishing token client-side, and the administrator token separately.

On the first installation only, create the configuration and cookie secret:

```sh
umask 077
mkdir -p deploy/secrets
test -e deploy/server.local.yaml || cp deploy/server.example.yaml deploy/server.local.yaml
test -e deploy/secrets/xshr-cookie || openssl rand -out deploy/secrets/xshr-cookie 32
```

Edit the local YAML: replace the placeholders with the token hashes, set `public_url` to the HTTPS origin, choose a space, and keep `listen: "0.0.0.0:8080"` inside the container. Give the container UID 65532 read access to the two mounted files, without making credentials globally readable. For a rootful Docker host, an example is:

```sh
sudo chgrp 65532 deploy/server.local.yaml deploy/secrets/xshr-cookie
sudo chmod 640 deploy/server.local.yaml deploy/secrets/xshr-cookie
docker compose -f deploy/compose.yaml up -d --no-build
curl -fsS http://127.0.0.1:8080/readyz
```

On rootless Docker or with UID remapping, use the mapped host GID instead. Verify the actual container can access these files. Do not regenerate the cookie secret or tokens on repeated runs.

Install a reverse proxy rule equivalent to [Caddyfile](../deploy/Caddyfile), with the correct domain. Keep request URLs and Authorization headers out of all proxy/access logs. Disable caching for share responses, including redirects. For per-source limits behind a proxy, set `trusted_proxies` to the actual immediate proxy peer CIDR observed by xshr (one /32 or /128 where possible). The proxy must provide an accurate X-Forwarded-For chain; do not trust arbitrary client ranges. With Docker port forwarding, determine the actual peer rather than assuming it is 127.0.0.1.

## Client and verification

Download a matching release binary, or build the client from the same revision with Go 1.26+.

```sh
go build -o xshr ./cmd/xshr
export XSHR_SERVER=https://share.example.com
export XSHR_SPACE=example
# Inject XSHR_TOKEN using the local secret provider, without shell history.
./xshr doctor --json
```

Run the documented [publishing skill](../skills/publish/SKILL.md) with a disposable Markdown report. Verify the original complete link in a browser, and verify the clean URL fails in a fresh context. Delete the test share. The `doctor` response reports publishing limits, templates, styles and whether storage currently permits publishing. A missing or restricted token must be corrected before uploading.

## Upgrade and rollback

Record the current Git revision and image ID. Stop publishing temporarily; stop the container for a consistent backup of the named data volume, server configuration and cookie secret. Store the backup privately. Set XSHR_IMAGE to the intended version, pull and restart without deleting the volume. Run readiness and doctor and verify an existing link plus a new disposable share. To roll back, stop the server and run the previous image with the same config and volume if compatible. Restore a consistent backup only when required; it may re-enable old links or discard recent updates. Never run `docker compose down -v` on production unless intentionally deleting all data.

To stop while preserving data: `docker compose -f deploy/compose.yaml stop`.

## Bare binary / systemd

Use [xshr.service](../deploy/xshr.service) as a starting point. Create the dedicated xshr user and /var/lib/xshr; set its ownership, configure a readable secret/config under /etc/xshr, listen on loopback and set data_dir to /var/lib/xshr. Install the binary and unit and enable the service. The same HTTPS and verification steps apply.

## Build from source instead

Use `docker compose -f deploy/compose.yaml -f deploy/compose.build.yaml up -d --build` to build the local checkout instead of pulling the release image.
