package main

import (
	"errors"
	"fmt"
	"html/template"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"strings"

	"github.com/betulaydurmuss/inkwell/internal/wiki"
)

func init() {
	register(command{"export", "write the wiki out as a static HTML site", exportCmd})
}

var page = template.Must(template.New("page").Parse(`<!doctype html>
<html lang="en">
<head>
<meta charset="utf-8">
<meta name="viewport" content="width=device-width, initial-scale=1">
<title>{{.Title}}</title>
<link rel="stylesheet" href="{{.Root}}style.css">
</head>
<body>
<header><a href="{{.Root}}index.html">{{.Site}}</a> <a href="{{.Root}}pages.html">All pages</a></header>
<main>
{{.Body}}
{{if .Backlinks}}<aside><h2>Linked from</h2><ul>{{range .Backlinks}}<li><a href="{{$.Root}}{{.Slug}}.html">{{.Title}}</a> <span>{{.Context}}</span></li>{{end}}</ul></aside>{{end}}
</main>
</body>
</html>
`))

const style = `body{margin:0;background:#fbfaf7;color:#222;font:18px/1.6 Charter,"Iowan Old Style",Georgia,serif}
header{max-width:40rem;margin:0 auto;padding:1.2rem 1rem;font:15px system-ui,sans-serif;display:flex;gap:1.5rem}
header a{color:#222;text-decoration:none}main{max-width:40rem;margin:0 auto;padding:0 1rem 4rem}
a{color:#2f4fa8}a.missing{color:#a33;text-decoration:underline dotted}h1,h2,h3{line-height:1.25}
code,pre{font:14px ui-monospace,Menlo,Consolas,monospace}pre{background:#f1efe9;padding:.8rem;overflow:auto}
table{border-collapse:collapse}td,th{border-bottom:1px solid #ddd;padding:.3rem .8rem .3rem 0;text-align:left}
.right{text-align:right}.center{text-align:center}ul.tasks{list-style:none;padding-left:.2rem}
blockquote{margin:0;padding-left:1rem;border-left:3px solid #ddd;color:#555}
aside{margin-top:3rem;border-top:1px solid #ddd;font-size:15px}aside span{color:#777}
`

var (
	rePageLink = regexp.MustCompile(`href="#/page/([^"?]*)(?:\?h=([^"]*))?"`)
	reTagLink  = regexp.MustCompile(`href="#/tags/([^"]*)"`)
)

// relink turns the panel's addresses into paths of the static site.
func relink(h, root string) string {
	h = rePageLink.ReplaceAllStringFunc(h, func(m string) string {
		s := rePageLink.FindStringSubmatch(m)
		out := `href="` + root + s[1] + `.html`
		if s[2] != "" {
			out += "#" + s[2]
		}
		return out + `"`
	})
	return reTagLink.ReplaceAllString(h, `href="`+root+`tags/$1.html"`)
}

func exportCmd(args []string, stdout, stderr io.Writer) error {
	fs := newFlags("export", stderr, "[dir]")
	out := fs.String("out", "site", "directory to write the site into")
	name := fs.String("name", "", "site name in the header (default: the front page's title)")
	if err := fs.Parse(args); err != nil {
		return err
	}
	if fs.NArg() > 1 {
		fs.Usage()
		return errUsage
	}
	dir := "."
	if fs.NArg() == 1 {
		dir = fs.Arg(0)
	}
	w, err := wiki.Open(dir, nil)
	if err != nil {
		return err
	}
	absDir, _ := filepath.Abs(dir)
	absOut, _ := filepath.Abs(*out)
	if absOut == absDir || strings.HasPrefix(absOut, absDir+string(filepath.Separator)) && filepath.Base(absOut)[0] != '.' {
		return errors.New("-out must not be inside the wiki: its pages would be read back as pages")
	}
	site := *name
	home := w.Home()
	if hp, ok := w.Page(home); ok && site == "" {
		site = hp.Title
	}
	write := func(rel, title string, body template.HTML, back []wiki.Backlink) error {
		root := strings.Repeat("../", strings.Count(rel, "/"))
		p := filepath.Join(*out, filepath.FromSlash(rel))
		if err := os.MkdirAll(filepath.Dir(p), 0o750); err != nil {
			return err
		}
		f, err := os.Create(p) //nolint:gosec // inside the chosen output directory
		if err != nil {
			return err
		}
		err = page.Execute(f, map[string]any{
			"Title": title, "Site": site, "Root": root, "Backlinks": back,
			"Body": template.HTML(relink(string(body), root)), //nolint:gosec // rendered by the markdown package, which escapes all text
		})
		if cerr := f.Close(); err == nil {
			err = cerr
		}
		return err
	}
	pages := w.Pages()
	for _, p := range pages {
		if err := write(p.Slug+".html", p.Title, template.HTML(p.HTML), w.Backlinks(p.Slug)); err != nil { //nolint:gosec // see above
			return err
		}
	}
	var list strings.Builder
	list.WriteString("<h1>All pages</h1>\n<ul>\n")
	for _, p := range pages {
		fmt.Fprintf(&list, `<li><a href="#/page/%s">%s</a></li>`+"\n", template.HTMLEscapeString(p.Slug), template.HTMLEscapeString(p.Title))
	}
	list.WriteString("</ul>\n")
	if err := write("pages.html", "All pages", template.HTML(list.String()), nil); err != nil { //nolint:gosec // escaped above
		return err
	}
	for _, t := range w.Tags() {
		var b strings.Builder
		fmt.Fprintf(&b, "<h1>#%s</h1>\n<ul>\n", template.HTMLEscapeString(t.Name))
		for _, s := range t.Pages {
			if p, ok := w.Page(s); ok {
				fmt.Fprintf(&b, `<li><a href="#/page/%s">%s</a></li>`+"\n", template.HTMLEscapeString(p.Slug), template.HTMLEscapeString(p.Title))
			}
		}
		b.WriteString("</ul>\n")
		if err := write("tags/"+t.Name+".html", "#"+t.Name, template.HTML(b.String()), nil); err != nil { //nolint:gosec // escaped above
			return err
		}
	}
	if hp, ok := w.Page(home); ok {
		if err := write("index.html", hp.Title, template.HTML(hp.HTML), w.Backlinks(home)); err != nil { //nolint:gosec // see above
			return err
		}
	}
	if err := os.WriteFile(filepath.Join(*out, "style.css"), []byte(style), 0o600); err != nil {
		return err
	}
	fmt.Fprintf(stdout, "wrote %d pages and %d tags to %s\n", len(pages), len(w.Tags()), *out)
	return nil
}
