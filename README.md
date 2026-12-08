<p align="center">
  <picture>
    <source media="(prefers-color-scheme: dark)" srcset="docs/assets/wordmark-dark.svg">
    <img src="docs/assets/wordmark-light.svg" alt="inkwell" width="460">
  </picture>
</p>

<p align="center">
  <a href="https://github.com/betulaydurmuss/inkwell/actions/workflows/ci.yml"><img src="https://github.com/betulaydurmuss/inkwell/actions/workflows/ci.yml/badge.svg" alt="ci"></a>
  <a href="https://github.com/betulaydurmuss/inkwell/actions/workflows/codeql.yml"><img src="https://github.com/betulaydurmuss/inkwell/actions/workflows/codeql.yml/badge.svg" alt="codeql"></a>
  <a href="go.mod"><img src="https://img.shields.io/badge/go-1.25-00add8" alt="go 1.25"></a>
  <a href="LICENSE"><img src="https://img.shields.io/badge/license-MIT-blue" alt="MIT"></a>
</p>

inkwell turns a folder of Markdown files into a wiki. Pages link to each
other with `[[double brackets]]`, and every page shows which pages link to
it and the sentence each link sits in. You read and edit in the browser or
in your own editor; the files stay plain Markdown in your folder, ready for
git.

It also tells you which links lead to pages nobody has written yet and
which pages nothing links to, searches the whole wiki as you type, draws
the pages as a map, and exports everything as a static site.

One binary, no dependencies; the Markdown renderer is inkwell's own.

![A page with its backlinks](docs/screenshots/page.png)

## Quick start

```sh
go install github.com/betulaydurmuss/inkwell/cmd/inkwell@latest

inkwell serve notes/            # the wiki on http://127.0.0.1:8751/
inkwell serve -demo             # a sample garden notebook
inkwell check notes/            # links to missing pages; exit 1 if any
inkwell export -out site notes/ # a static HTML site
```

## Writing

A page is a `.md` file. Links between pages use the title, an alias or the
file name, whatever the case and spacing:

```markdown
---
tags: [vegetables, summer]
aliases: [Tomato]
---
# Tomatoes

Seed comes from the [[Seed Library]]. Mulch with [[Compost|half-rotted compost]]
in July; see [[Watering#How]] for the rest. #howto

- [ ] Stake the plants
- [x] Sow indoors
```

- CommonMark blocks and inlines, tables, task lists and strikethrough.
- `[[Page]]`, `[[Page|label]]`, `[[Page#Heading]]` and `#tags`.
- Front matter for a title, tags and aliases.
- Folders become part of the page name (`plants/tomatoes`); hidden folders
  are left alone.

The full list is in [docs/markdown.md](docs/markdown.md).

## The panel

| | |
|---|---|
| Page | The page in a single reading column, its outline in the margin, and under it every page that links here with the passage around the link |
| Edit | The source beside a live preview that resolves links as the saved page will; a save made over someone else's newer change is refused, not lost |
| Pages, Tags | Everything A to Z, and by tag |
| Map | The pages as dots and the links as threads; pages not written yet are dashed |
| Changes | What changed lately, which pages are wanted and by whom, and which nothing links to |
| Search | Every word must match, the last one as a prefix, with the matches marked |

Files changed outside the panel (in your editor, or by `git pull`) are
picked up within two seconds, and an open page redraws itself.

| | |
|---|---|
| ![Editing with a live preview](docs/screenshots/edit.png) | ![The map](docs/screenshots/map.png) |
| ![Changes, wanted pages and orphans](docs/screenshots/changes.png) | ![Search](docs/screenshots/search.png) |

It follows the system's light or dark setting.

![Dark](docs/screenshots/dark.png)

## Keeping a wiki healthy

```
$ inkwell check notes/
17 pages, 68 wiki links, 12 tags

missing pages (2):
  rain-barrel                  linked from meetings/2026-11-meeting, watering, winter-prep
  greenhouse                   linked from meetings/2026-11-meeting

pages nothing links to (1):
  old-fence-quote              old-fence-quote.md
```

It exits 1 when a link leads nowhere (and with `-strict`, when a page is
orphaned too), so a pull request can be stopped before it adds one.
[examples/github-actions.yml](examples/github-actions.yml) checks a wiki kept
in a repository and publishes it with GitHub Pages.

## Command line

```
inkwell serve [flags] [dir]
  -addr 127.0.0.1:8751        panel
  -demo                       a sample notebook in a temporary folder
  -read-only                  show pages, save nothing
  -token / $INKWELL_TOKEN     require a token for the API
  -listen-any                 allow an address outside loopback (then a token or -read-only is needed)
  -watch 2s                   how often to look for files changed elsewhere
inkwell check [-strict] [dir]
inkwell export [-out site] [-name title] [dir]
```

How it works inside is in [docs/architecture.md](docs/architecture.md).

## Running it in a container

```sh
docker compose -f deploy/docker-compose.yml up --build
```

The compose file serves `./wiki` with a token, on the host's loopback only.

## Security

See [SECURITY.md](SECURITY.md). In short: raw HTML in pages is shown as
text and unsafe link schemes are dropped, the panel writes only `.md`
files inside its folder and never over a newer change, and it stays on
loopback unless told otherwise.

## License

[MIT](LICENSE)
