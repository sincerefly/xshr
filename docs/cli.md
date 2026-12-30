# CLI contract for agents

Use `--json` for compact JSON on stdout. Successful commands keep their existing payload shape. Failures exit 1 and emit one JSON error on stderr (for parsed --json invocations); stdout is empty on ordinary command failures. Human-readable diagnostics use stderr. Invalid usage or local configuration can produce `local_error`; API errors preserve recognized codes. Example:

```json
{"error":{"code":"revision_conflict","message":"Fetch the latest revision and review changes before retrying.","status":409}}
```

`doctor --json` returns status, templates, styles, max_upload_bytes, max_files, max_presentation_bytes and publish_ready. Inspect the server's supported registries before choosing a template.

`publish PATH --json` returns metadata with id, revision, expires_at and url. Example (synthetic):

```json
{"id":"EXAMPLE_ID","revision":"EXAMPLE_REVISION","expires_at":"2027-01-01T00:00:00Z","url":"https://share.example.com/example/EXAMPLE_ID/?key=REDACTED"}
```

`update ID PATH --json` returns updated metadata without a URL; the original URL stays valid until rotated, expired or deleted. Never rotate just to obtain a URL. For unknown write outcomes, inspect list/info before retrying. `list --json` returns items and next_cursor; use `list --cursor VALUE --json` for the next page. An invalid cursor requires starting the listing again. Pagination reflects the current live collection, not a frozen snapshot.

A dry-run prints the local manifest without uploading or verifying remote quotas. Review the file list and avoid publishing secrets. See [skill](../skills/publish/SKILL.md).

Rendering errors use `render_failed` with a safe `detail` code, such as `missing_resource`, `unsupported_image_reference`, or `unsupported_element`. Correct the content before retrying. Remote image URLs must be replaced with local assets.

Render errors may include an `element` and a bounded local `reference`. Remote URLs, queries and fragments are never echoed in these fields. Unsupported navigation links are stripped without failing publication; missing or unsupported image resources still fail.
