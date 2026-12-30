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

## Presentation separation
- Implemented independent template/style registries, separate external multipart
  resources, source snapshots and hashes, and update inheritance.
- Tests cover 20 built-in combinations, malformed/unsafe layout and CSS,
  custom resource isolation from public files, stable link update and switching
  back to built-ins. CLI dry-run verifies selected presentation files in a
  content directory are excluded from public file upload.
- Executed real CLI + local HTTP and Chromium computed-style checks for built-in
  + built-in, built-in + external CSS, external layout + built-in style, and
  both external. All four passed. Production HTTPS and full browser security
  acceptance remain pending as previously noted.

## v0.1.0 polish candidate

- Module path, version/build metadata, CLI pagination and structured JSON failures implemented.
- Bounded per-source failure limiter, trusted proxy configuration, storage readiness and publishing capacity checks implemented.
- Deployment/configuration/CLI documentation, Agent workflow and Git/Docker ignore rules updated.
- New CI steps cover cross-platform builds, disposable Compose lifecycle and HTTPS browser tests using a self-signed test-only certificate; tag release workflow builds binaries, checksums and versioned multi-arch container images.
- Local Go tests, vet, race checks and native CLI lifecycle (publish, update, restart, rotate, delete) passed. Local environment lacked Docker and a usable Chromium binary; browser installation was blocked. CI is the validation path for those checks. Actual VPS deployment, rollback rehearsal and release tag are separate acceptance steps.
