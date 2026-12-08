# Security policy

## Reporting a vulnerability

Please report vulnerabilities privately through GitHub's
[security advisories](https://github.com/betulaydurmuss/inkwell/security/advisories/new)
rather than a public issue.

## What inkwell reads and writes

- It reads the `.md` files under the folder it is given, skipping hidden
  folders, symbolic links and files over 1 MB.
- It writes only when a page is saved from the panel, and only to a `.md`
  file inside that folder. Page names are checked: letters, digits, `-`
  and `_`, with `/` between folders, never `..`. Files are written to a
  temporary name and renamed, so a page is never half written.
- A save carries the hash of the version the editor started from; if the
  file changed in the meantime the save is refused rather than overwriting
  someone else's work.

## What a page can do

- Raw HTML in Markdown is shown as text, never passed through.
- Links are kept only for `http`, `https`, `mailto` and relative
  addresses; `javascript:`, `data:` and other schemes become `#`.
- Pages may show images from other sites (`https:` images are allowed by
  the content security policy); nothing else is loaded from elsewhere and
  no script but the panel's own runs.

## The panel

- It listens on `127.0.0.1:8751`. An address outside loopback needs
  `-listen-any`, and then also a token (`-token` or `$INKWELL_TOKEN`)
  unless the wiki is `-read-only`.
- With a token set, every API request must carry it as a bearer header or
  a `token` query parameter, compared in constant time. `/healthz` is the
  only open route.
- Saving needs an `X-Inkwell-Action` header, which a page on another site
  cannot add to a form post, and is refused entirely with `-read-only`.
