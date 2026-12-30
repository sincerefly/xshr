---
name: xshr-publish
description: Publish approved documents, reports and offline interactive HTML to xshr and return a private expiring link.
---
Use xshr doctor to verify the selected space. Never expose tokens or upload an entire source repository. Use only a dedicated, reviewed output directory. Company material requires authorization for the destination and redaction before uploading.
Choose a template via xshr template list and xshr template show report. Use xshr publish PATH --template report --dry-run to inspect the file list. Then publish with --json and return the URL, expiry and ID privately. For independent offline HTML, use --template none. For updates use xshr update ID PATH, retain the original URL and never silently rotate. Use xshr delete to revoke only when requested.

Template controls the layout, style controls visual appearance. Discover both
with xshr template list --json and xshr style list --json. Choose e.g.
--template report --style nord. For custom layout use --template-file PATH
with one <!-- xshr:content --> slot; use --style-file PATH for self-contained
CSS. Avoid generating CSS if a built-in style suffices. Do not replace existing
presentation options on update unless requested.

## Deployment and existing servers

If the user only requests publication, reuse the configured service. Run
`xshr doctor --json` and check publish_ready, templates, styles and advertised
limits. If the check fails, explain the failure and do not reinstall or rotate
credentials. For a new deployment follow ../../docs/deploy.md after confirming
the target host and domain. Verify using synthetic data and delete the test.

Dry-run validates the local manifest only. Compare its file count and sizes to
doctor and the approved output list. Use stable JSON error codes on stderr
(see ../../docs/cli.md). Do not blindly retry writes with unknown outcomes.
Use list/info to reconcile them, and retain the URL from the initial publication.
