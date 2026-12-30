# Implementation verification

Local Go 1.25.5 Linux amd64. No remote configured and no VPS deployed.

- Go build, tests, vet and race detector passed during development.
- Local real CLI served a temporary data directory, doctor and publish succeeded.
- Chromium headless test on generated report passed real chart canvas, table filtering, details expansion and clean URL rejection in another context.
- Independent HTML initial asset loading failed under opaque-origin cookie policy. Publication-time inlining was added and real Chromium verified JS click, CSS computed color and PNG dimensions.
- Memory lookup benchmark with 10,000 metadata entries: 59.04 ns/op (parallel), 0 B/op, 0 allocs/op. This is a lookup-only benchmark, not throughput or disk scanning.
- Existing design has partial coverage: no full fault injection, disk-full simulation, 10k startup/GC benchmark, HTTPS proxy browser test, cross-share malicious JS suite, or Mermaid browser test yet. Docker/systemd configs are examples, not run here.
- Bundler supports direct relative CSS, classic JS and raster images, not nested CSS imports/URLs, ES modules or remote fetch. Rendered assets are inlined rather than hard-linked. Preexisting drafts' rendering behavior is not a migration concern before release. Original source is kept.
- Failure limiter is global to the service; production may add trusted reverse proxy rate limiting. CLI client-list output is paginated (server cursor, CLI currently returns one page). Client stdin cap is 100 MB. Go server uses Linux/macOS syscall primitives; Windows server not supported.
