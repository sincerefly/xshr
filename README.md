# xshr

Lightweight, self-hosted artifact sharing for humans and AI agents. Publish Markdown, reports, interactive HTML and files to a private, expiring link.

![Example of an interactive xshr report](docs/report-example.png)

[Try this synthetic incident report](examples/incident-report/) with the built-in report template.

- One Go binary and local files; no database or Redis.
- Document-level secret links, configurable TTL, rotation and deletion.
- Built-in report layouts, independent themes, syntax highlighting, charts and diagrams.
- CLI with machine-readable JSON and a reusable [agent publishing skill](skills/publish/SKILL.md).
- Self-host on a small VPS or run locally without Docker.

## Install

Download a binary and verify its SHA256 checksum from [Releases](https://github.com/sincerefly/xshr/releases), or install using Go 1.26+:

```sh
go install github.com/sincerefly/xshr/cmd/xshr@v0.1.1
```

For a server container: `docker pull ghcr.io/sincerefly/xshr:v0.1.1`.
To try the unreleased development branch, use `go install github.com/sincerefly/xshr/cmd/xshr@main`.

## Five-minute local trial

With the binary on your PATH, run in a fresh private directory. No domain or Caddy is needed. Requires OpenSSL and curl.

```sh
mkdir xshr-trial && cd xshr-trial
umask 077
curl -fsS https://raw.githubusercontent.com/sincerefly/xshr/main/deploy/local.example.yaml -o server.local.yaml
openssl rand -out cookie-secret 32
xshr token generate
```

Copy only the generated hash into `server.local.yaml` in place of `sha256:REPLACE` (use the complete hash). Keep the token private.

```sh
xshr serve --config server.local.yaml
```

In a second terminal, configure the client and supply the token privately (e.g. with `read -rs XSHR_TOKEN` in Bash), then export it:

```sh
export XSHR_SERVER=http://127.0.0.1:8080
export XSHR_SPACE=example
export XSHR_TOKEN
xshr doctor --json
printf '# Hello xshr\n\nA disposable report.\n' > hello.md
xshr publish hello.md --template report --ttl 1d --json
```

Open the full returned URL. Verify the clean URL is inaccessible in a fresh browser.
Delete the trial share with `xshr delete ID` and stop the server with Ctrl-C.
The local trial is intentionally loopback-only.

## Deploy

See [Docker Compose and systemd deployment](docs/deploy.md), [configuration](docs/configuration.md) and [CLI contract](docs/cli.md). The Compose example uses the versioned GHCR image by default; a source-build override is provided.

## Use with an AI agent

You do not need to deploy or learn every CLI command yourself. Give your coding agent this repository and a goal:

> Read https://github.com/sincerefly/xshr. Help me share a report. If a server is
> already configured, run `xshr doctor --json` and follow `skills/publish/SKILL.md`.
> Otherwise confirm the host and domain before deploying using the documented
> examples. Show me the dry-run file list; publish only approved files. Verify
> the full link works and a fresh browser without the key cannot read it.
> Keep credentials out of chat and Git; return the full link and expiry privately.

Use the [publishing skill](skills/publish/SKILL.md) in agent-ewp or any compatible
agent workflow. Structured JSON diagnostics help the agent fix invalid input.

## Presentation

```sh
xshr template list
xshr style list
xshr template example report > report.html
xshr publish report.html --template report --ttl 7d --json
xshr publish notes.md --template report --style nord
xshr publish notes.md --template-file layout.html --style-file custom.css
xshr publish ./app --template none
```

A custom layout is a managed HTML fragment containing exactly one
`<!-- xshr:content -->` slot inside main, article, section or div.
Custom CSS must be self-contained. Each source file is at most 5 MB
(5,000,000 bytes). Omitted template/style on update retains the original choices.
See [presentation details](docs/presentation-v1.1.md).

## Security and limits

Anyone holding a full share URL can read all files in that share. A browser
exchanges the key for a scoped cookie; the clean URL alone grants no access.
Keep links private and out of logs. Expiry, rotation and deletion cannot revoke
downloaded copies. Use HTTPS outside local development and do not expose the
data directory.

Managed pages are sanitized and only trusted embedded scripts are authorized.
Standalone HTML is sandboxed; external images, CDN scripts, remote APIs, ES
modules and persistent browser storage are not supported. Local referenced
assets are inlined, and originals can be downloaded using `?raw=1` or a read
key as a Bearer credential. The failure limiter is scoped by source IP (honoring explicitly
trusted proxies); sustained invalid requests may temporarily rate-limit that source.

GC runs at startup and every 30 minutes by default. Back up data and config
together and stop the server before manual edits. See [architecture](docs/architecture.md)
and [security policy](SECURITY.md).

## Development

```sh
go build ./cmd/xshr
go test -race ./...
go vet ./...
```

### Publish a release

Maintainership only: update `VERSION` to an unused stable version in a PR.
After merging to `main`, CI must pass before creating the tag and publishing
the release artifacts. Ordinary pushes and dependency PRs do not release.
Alternatively, push a version tag pointing to a commit on `main`, or run
`gh workflow run release.yml --ref main -f version=v0.1.2` with an unused
version. All three paths share one release workflow. Existing tags are never
moved and published releases are not overwritten. When using the manual or tag
path, the VERSION file is only the CI release trigger; it is not consulted for
the binary's version. Keep it in sync when preparing the next release PR.

MIT licensed; embedded third-party notices are included under
[internal/render/assets](internal/render/assets).
