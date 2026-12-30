# xshr

Lightweight, self-hosted artifact sharing for humans and agents. One Go binary, local files, expiring links and embedded report templates.

## Ask your AI agent

Copy this prompt into your coding agent:

> Read https://github.com/sincerefly/xshr and help me share my first report.
> If a server is already configured, run `xshr doctor --json` and follow
> `skills/publish/SKILL.md`. If the check fails, explain why before changing anything.
> If I need a new server, confirm the host and domain with me, then use the
> README and `deploy/` examples to set it up. Verify the new server with a
> disposable report. Check that the full link works and a fresh browser
> without the key cannot read it, then delete the test share.
> Keep credentials out of chat and Git. Show me the dry-run file list,
> publish only approved files, and return the full link and expiry privately.

See the [publishing skill](skills/publish/SKILL.md) and [server configuration](deploy/server.example.yaml).

## Install and deploy

See the [deployment guide](docs/deploy.md), [configuration reference](docs/configuration.md) and [CLI contract](docs/cli.md).

Build from source (or install a tagged version with `go install github.com/sincerefly/xshr/cmd/xshr@VERSION` once a release is available).

## Build

Go 1.25+, Linux server. CLI also intended for macOS (verify target platform before release).
```sh
go build -o xshr ./cmd/xshr
go test ./...
./xshr token generate
```

Copy deploy/server.example.yaml to a private server.local.yaml. Generate separate publishing and administrator tokens and insert their hashes; save only the client token in the environment. Create a random 32-byte cookie secret with a cryptographic RNG, mount it read-only and ensure UID 65532 can read config and secret. For direct use, change listen to 127.0.0.1:8080 and set data_dir and cookie_secret_file to writable/readable local paths. For Compose, run `cd deploy && docker compose up -d --build`. Terminate HTTPS using the included Caddy example and disable query-string logging at every proxy. Do not expose the data directory.

```sh
export XSHR_SERVER=https://share.example.com
export XSHR_SPACE=example
# Set XSHR_TOKEN via a private secret provider.
xshr doctor
xshr template example report > report.html
xshr publish report.html --template report --ttl 7d --json
xshr list --json
xshr info ID
xshr update ID report.html --template report
xshr rotate ID
xshr delete ID
```

Use the initial full URL, including its secret query parameter, when sharing. The browser exchanges it for a short-lived path-scoped cookie and redirects to a clean URL. Anyone holding the original link can read the entire share. It must never be logged or pasted in public channels. Use `?raw=1` or the read key as a Bearer credential to download the original. Existing readers can see updates until expiry or rotation. Deletion and TTL prevent new access but cannot revoke already downloaded data.

Templates include default, report, dashboard, minimal and none. Template content uses a restricted semantic HTML subset; independent HTML is sandboxed with local scripts and offline data only. No external API access, ES modules or browser persistent storage. See docs/design-v1.md. GC runs on startup and every 30 minutes by default. For manual GC, set XSHR_ADMIN_TOKEN and use xshr gc --dry-run.

Back up data and config together before upgrading. Stop the server before manual data edits. Never restore an old snapshot without considering resurrected links.

For opaque-origin browser compatibility, local image, classic script and stylesheet files directly referenced by HTML are inlined when published. Relative files must stay inside the entry's own directory. CSS nested URLs, module scripts and remote URLs are not supported by the initial bundler. Originals remain available as downloads. A global per-minute failure limiter protects the small service, so sustained invalid requests may temporarily rate-limit legitimate traffic.

### Independent templates and styles

```sh
xshr template list
xshr style list
xshr template source report > layout.html
xshr style example nord > custom.css
xshr publish notes.md --template report --style nord
xshr publish notes.md --template report --style-file custom.css
xshr publish notes.md --template-file layout.html --style light
xshr publish notes.md --template-file layout.html --style-file custom.css
```

A custom layout is a managed HTML fragment containing exactly one
`<!-- xshr:content -->` slot inside main, article, section or div. Custom CSS
overrides the shared component rules and must be self-contained. Each source
file is at most 5 MB (5,000,000 bytes) and the files are stored privately with the rendered
revision. Omitted template and style options on update retain the prior choices,
including custom sources. For standalone scripted apps keep using
`--template none` (style none). See docs/presentation-v1.1.md.
