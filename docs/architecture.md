# How inkwell is put together

```
cmd/inkwell         serve, check, export
internal/markdown   Markdown to HTML, with headings, links, tags and text
internal/wiki       pages, names, backlinks, wanted pages, tags, search, saving
internal/demo       the sample garden notebook
internal/server     the panel: JSON API, change stream, embedded page
```

## Rendering

`markdown.Render` splits the source into lines and walks them once,
recognising blocks by their first line: headings, fences, rules, quotes,
list items, tables, indented code, and paragraphs for everything else.
Quotes and list items gather their lines, strip the marker and indentation,
and are rendered by the same walk, so any block can sit inside them.

Inline text is read left to right into pieces: plain text, code spans,
links, images, wiki links, tags and runs of `*`, `_` or `~`. The runs are
paired afterwards from the inside out, following CommonMark's rules for
which runs may open and close emphasis, and whatever is left over stays as
characters. All text is escaped as it is written; there is no path for raw
HTML.

While it renders, the renderer notes every heading (with a unique id),
every link with the plain text of the paragraph, item or cell around it,
every tag and the page's plain text. That is what the wiki builds on.

## The wiki

`wiki.Scan` walks the folder and compares each file's time and size with
the last scan. If anything changed it rebuilds the whole index, which for
a wiki of a few thousand pages takes a fraction of a second:

1. Read every page and its front matter, and settle its title.
2. Build the name table: each page's own name, then titles and aliases,
   then bare file names, the first claim winning.
3. Render every page, resolving `[[links]]` through the name table.
4. From the links, build backlinks (with their passages), the list of
   wanted pages and the tag index.

The new index replaces the old one in a single step under a lock, so
readers always see a consistent wiki. Subscribers hear which pages
changed. `Watch` simply calls `Scan` every couple of seconds, which also
picks up edits made in another editor or by `git pull`.

`Save` checks the hash the editor started from against the file on disk,
writes a temporary file and renames it over the page, then scans.

Search walks the pages, needs every word of the query (the last as a
prefix), weighs title and alias matches above headings and tags and those
above the text, and cuts a snippet around the first match.

## The panel

The page is plain JavaScript in two files: `app.js` with the views (reader,
editor, pages, tags, map, changes, search) and `map.js`, a small force
layout that draws the pages as dots and the links as threads. The editor
asks the server to preview what is typed, so the preview resolves links
exactly as the saved page will. Changes arrive over server-sent events; a
page that is open is redrawn when it, or a page it links to, changes.

## Export

`inkwell export` renders the same HTML into one file per page, turns the
panel's addresses into relative paths, and adds the backlinks under each
page, a list of all pages and a page per tag.
