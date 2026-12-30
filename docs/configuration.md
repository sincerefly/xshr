# Configuration

See [server.example.yaml](../deploy/server.example.yaml). Server YAML rejects unknown fields. Defaults are 100 MB total upload, 500 files, two concurrent uploads, 1 GiB free-space reserve and 30-minute GC. Custom template and style sources have independent 5,000,000-byte limits within the upload quota. Default TTL is seven days and maximum TTL is 30 days unless changed per space. Minimum TTL is one minute. Permanent links require explicit enablement.

Admin and publishing tokens must be distinct. Supply only hashes on the server. Keep the cookie signing secret across restarts. `trusted_proxies` is an opt-in list of CIDRs; forwarded addresses are ignored for untrusted peers. Failure limits are per originating IP, in memory, bounded to 4096 tracked sources, with 600 failures per minute. This basic limiter is not a replacement for perimeter traffic controls during sustained traffic.

Client environment: XSHR_SERVER, XSHR_SPACE, XSHR_TOKEN, XSHR_ADMIN_TOKEN (GC only). Optionally use a private YAML config in the OS user config directory under xshr/config.yaml with server, default_space, spaces.<name>.token_env or token. Avoid plaintext token files when a secret provider is available. CLI flags override server and space; explicit token environment is required when changing a configured server.

`/healthz` reports process liveness. `/readyz` checks data directories and filesystem availability, returning 503 if unavailable; `publish_ready` also checks the disk reserve. These are best-effort checks, not a guarantee that a subsequent write succeeds.
