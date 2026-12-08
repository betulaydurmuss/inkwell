# What a page can hold

inkwell reads CommonMark's blocks and inlines, a few GitHub additions and
two wiki ones. It never passes raw HTML through; `<b>` shows as text.

## Blocks

| | |
|---|---|
| `# Heading` to `###### Heading` | Each gets an id from its words, so `[[Page#Heading]]` can point at it. The first `#` heading is the page's title unless front matter gives one. |
| Paragraphs | Lines run together; two spaces or a `\` at the end of a line break it. |
| `- item`, `* item`, `+ item`, `1. item` | Nested by indenting under the item's text. A blank line between items spaces them out. |
| `- [ ] task`, `- [x] done` | Task lists. |
| `> quote` | Quotes may hold any other block. |
| ```` ``` ```` or `~~~` fences, or four spaces | Code, with the fence's word as its language. |
| `---`, `***`, `___` | A rule. |
| `| a | b |` over `|---|--:|` | Tables; colons align columns. A `|` inside a cell is written `\|`. |

## Inlines

| | |
|---|---|
| `*em*`, `_em_`, `**strong**`, `~~struck~~` | `_` inside words, as in `snake_case`, stays a letter. |
| `` `code` `` | Nothing inside is formatted. |
| `[text](https://example.com "title")` | Links to `http`, `https`, `mailto` and relative addresses only. |
| `![alt](picture.png)` | Images. |
| `<https://example.com>` | A bare address in angle brackets. |
| `\*` | A backslash keeps punctuation as it is. |

## Wiki additions

| | |
|---|---|
| `[[Page]]` | A link to the page whose file name, title or alias is "Page", ignoring case, spaces and punctuation. |
| `[[Page\|words]]` | The same, shown as "words". |
| `[[Page#Heading]]` | A heading on that page; `[[#Heading]]` is one on this page. |
| `#tag` | A tag, after a space or at the start of a line, with at least one letter. `#2024` is not a tag. |

A link to a page that does not exist yet is drawn in red and listed under
"Wanted" on the Changes page, with a way to write it.

## Front matter

An optional block at the very top:

```markdown
---
title: Tomatoes
tags: [vegetables, summer]
aliases: Tomato, Love apple
---
```

`title` replaces the title taken from the first heading; `tags` adds to the
`#tags` in the text; `aliases` are other names `[[links]]` may use. Lists can
also be written one `- item` per line.

## Page names

A file's page name is its path without `.md`, in lower case with words
joined by dashes: `Plants/Old Fence.md` is `plants/old-fence`. Links can use
the title, an alias, the full name or, when it is not taken, the file name
alone (`[[old fence]]`). Hidden folders, files over 1 MB and symbolic links
are left out.
