# Template / Style separation

This supersedes the presentation subsection of design-v1.md. The rest of v1.0 remains unchanged.

## Contract

A managed page is composed from independent template, style, content and shared
interaction assets. The template supplies the semantic HTML structure and a
single nested content slot. The style supplies CSS and palette variables.
The content is Markdown or semantic HTML. The runtime owns the outer HTML
document, CSP, auth, and scripts.

- Template registry: default, report, dashboard, minimal, none.
- Style registry: auto (system preference), light, dark, nord, none.
- Managed templates default to auto; style none renders without injected CSS.
- Standalone template none preserves the existing sandboxed HTML path and
  requires style none. For an HTML fragment, specify a managed template;
  supplying a non-none style alone on creation selects default.
- Built-in template source files and layout rules are in templates/. Shared
  component CSS and independently versioned themes are in styles/. Interaction
  assets remain in assets/. Styles do not select or replace the layout.
- Custom layout is a UTF-8 HTML fragment with exactly one
  `<!-- xshr:content -->` comment inside main/article/section/div. It is parsed
  and checked with the managed HTML allowlist. It never executes Go templates,
  user scripts, or raw HTML document shell. The content slot is inserted as
  parsed nodes. Custom CSS is a UTF-8 self-contained file, appended after base, layout rules,
  and the auto palette defaults. No CSS imports or external URL references; CSP remains the
  security boundary. Both files have a 5 MB (5,000,000 bytes) limit.
- Custom presentation files are independent of content files. They are uploaded
  as separate multipart parts and stored at presentation/template.html and
  presentation/style.css inside the immutable revision. They cannot be read
  through the public file endpoint. Uploaded and inherited bytes count toward
  file and size limits. Rendered HTML continues to be stored per revision.
- Metadata records template, template_version, style, style_version. Built-in
  versions are maintained independently; custom versions are SHA-256 digests
  of source bytes. Earlier rendered revisions need no migration.
- Update without a presentation selection retains both dimensions; custom
  source is copied under the share lock from the expected live revision.
  Explicit new template/style replaces only that dimension. Switching to none
  clears an inherited style; switching from none to managed defaults to auto.
  An explicitly incompatible style and template none is rejected. Share key
  and expiry semantics are unchanged.
- CLI/API: --template NAME, --style NAME, --template-file PATH, --style-file
  PATH. Built-in name and external file are mutually exclusive per dimension.
  Manifest has optional style, template_file, style_file; each external file
  is a {part,size} object, followed by its multipart part after the content
  files (template then style). Older clients omit these fields.
- Discovery: template list/show/example/source, style list/show/example. Source
  exports a reusable HTML fragment; style example exports CSS. doctor returns
  server-side registries.

## Validation

Test built-in cross combinations, custom/custom composition, invalid or missing
slots, script markup, invalid CSS and external file quotas; publish/update
through real HTTP with inheritance and switching; verify private presentation
source, stable URL, and existing content files. Existing HTTP auth and sandbox
tests continue to apply. Browser security and production deployment acceptance
remain separate from this change.
