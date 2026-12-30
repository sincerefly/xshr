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
