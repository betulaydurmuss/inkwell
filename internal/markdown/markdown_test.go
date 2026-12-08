package markdown

import (
	"strings"
	"testing"
)

func render(src string) string {
	return Render(src, Options{}).HTML
}

func TestBlocks(t *testing.T) {
	cases := []struct{ in, want string }{
		{"# Title\n\nSome *text*.", "<h1 id=\"title\">Title</h1>\n<p>Some <em>text</em>.</p>\n"},
		{"## Closed ##", "<h2 id=\"closed\">Closed</h2>\n"},
		{"#nospace", "<p>#nospace</p>\n"},
		{"one\ntwo\n\nthree", "<p>one\ntwo</p>\n<p>three</p>\n"},
		{"line  \nbreak", "<p>line<br>\nbreak</p>\n"},
		{"line\\\nbreak", "<p>line<br>\nbreak</p>\n"},
		{"---", "<hr>\n"},
		{"* * *", "<hr>\n"},
		{"```go\nfmt.Println(\"<hi>\")\n```", "<pre><code class=\"language-go\">fmt.Println(&#34;&lt;hi&gt;&#34;)\n</code></pre>\n"},
		{"~~~\nunclosed", "<pre><code>unclosed\n</code></pre>\n"},
		{"    indented\n    code", "<pre><code>indented\ncode\n</code></pre>\n"},
		{"> quoted\nlazy\n\n> again", "<blockquote>\n<p>quoted\nlazy</p>\n</blockquote>\n<blockquote>\n<p>again</p>\n</blockquote>\n"},
		{"> # In a quote", "<blockquote>\n<h1 id=\"in-a-quote\">In a quote</h1>\n</blockquote>\n"},
		{"- a\n- b\n  - nested\n- c", "<ul>\n<li>a\n</li>\n<li>b\n<ul>\n<li>nested\n</li>\n</ul>\n</li>\n<li>c\n</li>\n</ul>\n"},
		{"- a\n\n- b", "<ul>\n<li><p>a</p>\n</li>\n<li><p>b</p>\n</li>\n</ul>\n"},
		{"3. three\n4. four", "<ol start=\"3\">\n<li>three\n</li>\n<li>four\n</li>\n</ol>\n"},
		{"- [ ] todo\n- [x] done", "<ul class=\"tasks\">\n<li><input type=\"checkbox\" disabled> todo\n</li>\n<li><input type=\"checkbox\" disabled checked> done\n</li>\n</ul>\n"},
		{"- a\n+ b", "<ul>\n<li>a\n</li>\n</ul>\n<ul>\n<li>b\n</li>\n</ul>\n"},
		{"para\n- item", "<p>para</p>\n<ul>\n<li>item\n</li>\n</ul>\n"},
		{"in 1999\n2. not a list", "<p>in 1999\n2. not a list</p>\n"},
		{"<script>alert(1)</script>", "<p>&lt;script&gt;alert(1)&lt;/script&gt;</p>\n"},
	}
	for _, c := range cases {
		if got := render(c.in); got != c.want {
			t.Errorf("%q\n got %q\nwant %q", c.in, got, c.want)
		}
	}
}

func TestTable(t *testing.T) {
	got := render("| Name | Size |\n|:-----|-----:|\n| `a|b` | 2 |\n| c \\| d |\n\nafter")
	want := "<table>\n<thead>\n<tr><th>Name</th><th class=\"right\">Size</th></tr>\n</thead>\n<tbody>\n" +
		"<tr><td><code>a|b</code></td><td class=\"right\">2</td></tr>\n<tr><td>c | d</td><td class=\"right\"></td></tr>\n</tbody>\n</table>\n<p>after</p>\n"
	if got != want {
		t.Errorf("got  %q\nwant %q", got, want)
	}
	if got := render("a | b\n--|--"); !strings.Contains(got, "<thead>") || strings.Contains(got, "<tbody>") {
		t.Errorf("header only: %q", got)
	}
	if got := render("a | b\n--|--|--"); strings.Contains(got, "<table>") {
		t.Errorf("mismatched delimiter row made a table: %q", got)
	}
}

func TestInline(t *testing.T) {
	cases := []struct{ in, want string }{
		{"**bold** and *em* and _em_", "<strong>bold</strong> and <em>em</em> and <em>em</em>"},
		{"***both***", "<em><strong>both</strong></em>"},
		{"~~gone~~ ~kept~", "<del>gone</del> ~kept~"},
		{"snake_case_name", "snake_case_name"},
		{"2 * 3 * 4", "2 * 3 * 4"},
		{"**unclosed", "**unclosed"},
		{"*a **b** c*", "<em>a <strong>b</strong> c</em>"},
		{"`*not em*` and ``a ` b``", "<code>*not em*</code> and <code>a ` b</code>"},
		{"\\*literal\\*", "*literal*"},
		{"[site](https://example.com \"Title\")", `<a href="https://example.com" title="Title">site</a>`},
		{"[x](javascript:alert(1))", `<a href="#">x</a>`},
		{"[rel](notes/a.md)", `<a href="notes/a.md">rel</a>`},
		{"![a *cat*](cat.png)", `<img src="cat.png" alt="a cat">`},
		{"<https://go.dev> <me@example.com> <b>", `<a href="https://go.dev">https://go.dev</a> <a href="mailto:me@example.com">me@example.com</a> &lt;b&gt;`},
		{"[not a link] [x]", "[not a link] [x]"},
		{"a & b < c", "a &amp; b &lt; c"},
	}
	for _, c := range cases {
		got := strings.TrimSuffix(strings.TrimPrefix(render(c.in), "<p>"), "</p>\n")
		if got != c.want {
			t.Errorf("%q\n got %q\nwant %q", c.in, got, c.want)
		}
	}
}

func TestWikiLinksAndTags(t *testing.T) {
	opt := Options{
		Wiki: func(page, heading string) (string, bool) {
			href := "/p/" + Slug(page)
			if heading != "" {
				href += "#" + Slug(heading)
			}
			return href, page != "Nowhere"
		},
		Tag: func(tag string) string { return "/t/" + tag },
	}
	d := Render("# Notes\n\nSee [[Garden Plan]], [[Garden Plan#Beds|the beds]] and [[Nowhere]]. #Spring #2024 #x-y_z\n\n- item with [link](https://a.example)", opt)
	for _, want := range []string{
		`<a class="wikilink" href="/p/garden-plan">Garden Plan</a>`,
		`<a class="wikilink" href="/p/garden-plan#beds">the beds</a>`,
		`<a class="wikilink missing" href="/p/nowhere">Nowhere</a>`,
		`<a class="tag" href="/t/spring">#spring</a>`,
		` #2024 `,
		`href="/t/x-y_z"`,
	} {
		if !strings.Contains(d.HTML, want) {
			t.Errorf("missing %q in\n%s", want, d.HTML)
		}
	}
	if d.Title != "Notes" || len(d.Tags) != 2 || d.Tags[0] != "spring" {
		t.Fatalf("title %q tags %v", d.Title, d.Tags)
	}
	if len(d.Links) != 4 {
		t.Fatalf("links %+v", d.Links)
	}
	l := d.Links[0]
	if l.Kind != "wiki" || l.Target != "Garden Plan" || !strings.HasPrefix(l.Context, "See Garden Plan, the beds and Nowhere.") {
		t.Errorf("first link %+v", l)
	}
	if u := d.Links[3]; u.Kind != "url" || u.Target != "https://a.example" || u.Context != "item with link" {
		t.Errorf("url link %+v", u)
	}
	// Without a tag function #words are text, and links in code are not links.
	plain := Render("#idea and `[[Code]]`", Options{})
	if len(plain.Tags) != 0 || len(plain.Links) != 0 || strings.Contains(plain.HTML, "<a") {
		t.Errorf("%+v", plain)
	}
	if d := Render("[[]] [[a\nb]]", opt); len(d.Links) != 0 {
		t.Errorf("empty or broken wiki links counted: %+v", d.Links)
	}
}

func TestHeadingsAndText(t *testing.T) {
	d := Render("# Café *menu*\n\n## Hours\n\ntext here\n\n## Hours\n\n### !!!\n\n```\ncode words\n```", Options{})
	want := []Heading{{1, "Café menu", "café-menu"}, {2, "Hours", "hours"}, {2, "Hours", "hours-2"}, {3, "!!!", "section"}}
	if len(d.Headings) != len(want) {
		t.Fatalf("%+v", d.Headings)
	}
	for i := range want {
		if d.Headings[i] != want[i] {
			t.Errorf("heading %d: %+v, want %+v", i, d.Headings[i], want[i])
		}
	}
	if !strings.Contains(d.Text, "text here") || !strings.Contains(d.Text, "code words") || strings.Contains(d.Text, "*") {
		t.Errorf("text %q", d.Text)
	}
	if d.Words != 8 {
		t.Errorf("words %d", d.Words)
	}
}

func TestSlugAndURL(t *testing.T) {
	cases := map[string]string{"Hello, World!": "hello-world", "  a  b ": "a-b", "Ünïcode Straße": "ünïcode-straße", "--": ""}
	for in, want := range cases {
		if got := Slug(in); got != want {
			t.Errorf("Slug(%q) = %q", in, got)
		}
	}
	for in, want := range map[string]string{"https://x": "https://x", "MAILTO:a@b": "MAILTO:a@b", "/a:b": "/a:b", "data:text/html,x": "#", " vbscript:x": "#", "page#a:b": "page#a:b"} {
		if got := SafeURL(in); got != want {
			t.Errorf("SafeURL(%q) = %q", in, got)
		}
	}
}

func TestNoPanics(t *testing.T) {
	inputs := []string{"", "\n\n", "*", "**", "[", "[[", "![", "`", "> ", "- ", "1.", "|", "| a |\n|---|", "[a](", "[a](b", "<", "\\", "#", "~~", "- [ ]", "```", "\x00", "\r\n\r\n", strings.Repeat("[", 500), strings.Repeat("*a", 500), strings.Repeat("> ", 200) + "deep"}
	for _, in := range inputs {
		Render(in, Options{Tag: func(s string) string { return s }, Wiki: func(p, h string) (string, bool) { return p, true }})
	}
}
