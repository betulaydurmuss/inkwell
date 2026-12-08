// Package markdown renders the Markdown inkwell pages are written in:
// CommonMark's blocks and inlines without raw HTML, plus tables, task
// lists, strikethrough, [[wiki links]] and #tags. Along with the HTML it
// reports what a wiki needs to know about a page: its headings, its links
// (with the sentence each sits in), its tags and its plain text.
package markdown

import (
	"html"
	"regexp"
	"strconv"
	"strings"
	"unicode"
)

// Options connect the renderer to a wiki.
type Options struct {
	// Wiki resolves the target of a [[wiki link]] and an optional heading
	// to an address, and says whether the page exists.
	Wiki func(page, heading string) (href string, exists bool)
	// Tag gives the address of a tag's page. Without it #words stay text.
	Tag func(tag string) string
}

// Heading is a heading of the document, with the id it was given.
type Heading struct {
	Level int    `json:"level"`
	Text  string `json:"text"`
	ID    string `json:"id"`
}

// Link is a link found in the document.
type Link struct {
	// Kind is "wiki" for [[links]] and "url" for the rest.
	Kind   string `json:"kind"`
	Target string `json:"target"`
	Label  string `json:"label"`
	// Context is the plain text of the paragraph, item or heading the
	// link sits in.
	Context string `json:"context"`
}

// Doc is a rendered document.
type Doc struct {
	HTML     string
	Title    string
	Headings []Heading
	Links    []Link
	Tags     []string
	Text     string
	Words    int
}

type renderer struct {
	opt   Options
	out   strings.Builder
	text  strings.Builder
	doc   *Doc
	ids   map[string]int
	tags  map[string]bool
	block int // index of the first link of the block being rendered
}

// Render turns Markdown into HTML.
func Render(src string, opt Options) *Doc {
	r := &renderer{opt: opt, doc: &Doc{}, ids: map[string]int{}, tags: map[string]bool{}}
	src = strings.ReplaceAll(strings.ReplaceAll(src, "\r\n", "\n"), "\r", "\n")
	src = strings.ReplaceAll(src, "\x00", "�")
	r.blocks(strings.Split(src, "\n"), false)
	r.doc.HTML = r.out.String()
	r.doc.Text = strings.TrimSpace(r.text.String())
	r.doc.Words = len(strings.FieldsFunc(r.doc.Text, func(c rune) bool { return !unicode.IsLetter(c) && !unicode.IsDigit(c) }))
	return r.doc
}

func (r *renderer) addLink(target, label, kind string) {
	r.doc.Links = append(r.doc.Links, Link{Kind: kind, Target: target, Label: label})
}

func (r *renderer) addTag(t string) {
	if !r.tags[t] {
		r.tags[t] = true
		r.doc.Tags = append(r.doc.Tags, t)
	}
}

// startBlock and endBlock bracket a block of inline text, so the links in
// it learn their context.
func (r *renderer) startBlock() { r.block = len(r.doc.Links) }

func (r *renderer) endBlock(plain string) {
	ctx := strings.Join(strings.Fields(plain), " ")
	for i := r.block; i < len(r.doc.Links); i++ {
		r.doc.Links[i].Context = ctx
	}
	r.text.WriteString(plain)
	r.text.WriteString("\n\n")
}

var (
	reHeading = regexp.MustCompile(`^ {0,3}(#{1,6})(?:[ \t]+(.*?))?(?:[ \t]+#+)?[ \t]*$`)
	reFence   = regexp.MustCompile("^( {0,3})(`{3,}|~{3,})[ \t]*([^`\\s]*)")
	reRule    = regexp.MustCompile(`^ {0,3}(?:(?:-[ \t]*){3,}|(?:\*[ \t]*){3,}|(?:_[ \t]*){3,})$`)
	reItem    = regexp.MustCompile(`^( {0,3})([-*+]|\d{1,9}[.)])([ \t]+|$)`)
	reQuote   = regexp.MustCompile(`^ {0,3}> ?`)
	reDelim   = regexp.MustCompile(`^\s*\|?\s*:?-+:?\s*(\|\s*:?-+:?\s*)*\|?\s*$`)
	reTask    = regexp.MustCompile(`^\[([ xX])\][ \t]+`)
)

func blank(s string) bool { return strings.TrimSpace(s) == "" }

func indent(s string) int {
	n := 0
	for _, c := range s {
		switch c {
		case ' ':
			n++
		case '\t':
			n += 4 - n%4
		default:
			return n
		}
	}
	return n
}

// dedent removes up to n columns of leading space.
func dedent(s string, n int) string {
	col := 0
	for i, c := range s {
		if col >= n {
			return s[i:]
		}
		switch c {
		case ' ':
			col++
		case '\t':
			col += 4 - col%4
			if col > n {
				return strings.Repeat(" ", col-n) + s[i+1:]
			}
		default:
			return s[i:]
		}
	}
	return ""
}

// interrupts tells whether a line starts a block that ends a paragraph.
func interrupts(l string) bool {
	if reHeading.MatchString(l) || reFence.MatchString(l) || reRule.MatchString(l) || reQuote.MatchString(l) {
		return true
	}
	if m := reItem.FindStringSubmatch(l); m != nil && !blank(l[len(m[0]):]) {
		return !unicode.IsDigit(rune(m[2][0])) || strings.HasPrefix(m[2], "1")
	}
	return false
}

// blocks renders a list of lines. tight drops <p> around paragraphs, for
// the items of a tight list.
func (r *renderer) blocks(lines []string, tight bool) {
	for i := 0; i < len(lines); {
		l := lines[i]
		switch {
		case blank(l):
			i++
		case indent(l) >= 4:
			i = r.indented(lines, i)
		case reFence.MatchString(l):
			i = r.fence(lines, i)
		case reHeading.MatchString(l):
			m := reHeading.FindStringSubmatch(l)
			r.heading(len(m[1]), m[2])
			i++
		case reRule.MatchString(l):
			r.out.WriteString("<hr>\n")
			i++
		case reQuote.MatchString(l):
			i = r.quote(lines, i)
		case reItem.MatchString(l):
			i = r.list(lines, i)
		case i+1 < len(lines) && strings.Contains(l, "|") && reDelim.MatchString(lines[i+1]) && cells(l) != nil && len(cells(l)) == len(cells(lines[i+1])):
			i = r.table(lines, i)
		default:
			i = r.paragraph(lines, i, tight)
		}
	}
}

func (r *renderer) heading(level int, text string) {
	r.startBlock()
	h, p := r.inline(strings.TrimSpace(text), true)
	id := r.id(p)
	r.endBlock(p)
	if level == 1 && r.doc.Title == "" {
		r.doc.Title = p
	}
	r.doc.Headings = append(r.doc.Headings, Heading{Level: level, Text: p, ID: id})
	n := strconv.Itoa(level)
	r.out.WriteString("<h" + n + ` id="` + id + `">` + h + "</h" + n + ">\n")
}

// id makes a unique fragment from a heading's text.
func (r *renderer) id(text string) string {
	base := Slug(text)
	if base == "" {
		base = "section"
	}
	r.ids[base]++
	if n := r.ids[base]; n > 1 {
		return base + "-" + strconv.Itoa(n)
	}
	return base
}

// Slug lower-cases text and joins its words with dashes.
func Slug(s string) string {
	var b strings.Builder
	dash := false
	for _, c := range strings.ToLower(s) {
		if unicode.IsLetter(c) || unicode.IsDigit(c) {
			if dash && b.Len() > 0 {
				b.WriteByte('-')
			}
			b.WriteRune(c)
			dash = false
		} else {
			dash = true
		}
	}
	return b.String()
}

func (r *renderer) indented(lines []string, i int) int {
	var code []string
	for i < len(lines) && (indent(lines[i]) >= 4 || blank(lines[i])) {
		code = append(code, dedent(lines[i], 4))
		i++
	}
	for len(code) > 0 && blank(code[len(code)-1]) {
		code = code[:len(code)-1]
	}
	r.code(code, "")
	return i
}

func (r *renderer) fence(lines []string, i int) int {
	m := reFence.FindStringSubmatch(lines[i])
	pad, mark, lang := len(m[1]), m[2], m[3]
	var code []string
	i++
	for ; i < len(lines); i++ {
		t := strings.TrimSpace(lines[i])
		if indent(lines[i]) < 4 && strings.HasPrefix(t, mark) && strings.Trim(t, mark[:1]) == "" {
			i++
			break
		}
		code = append(code, dedent(lines[i], pad))
	}
	r.code(code, lang)
	return i
}

func (r *renderer) code(code []string, lang string) {
	body := strings.Join(code, "\n")
	if len(code) > 0 {
		body += "\n"
	}
	cls := ""
	if lang != "" {
		cls = ` class="language-` + html.EscapeString(lang) + `"`
	}
	r.out.WriteString("<pre><code" + cls + ">" + html.EscapeString(body) + "</code></pre>\n")
	r.text.WriteString(body + "\n")
}

func (r *renderer) quote(lines []string, i int) int {
	var inner []string
	for i < len(lines) {
		l := lines[i]
		if m := reQuote.FindString(l); m != "" {
			inner = append(inner, l[len(m):])
		} else if !blank(l) && len(inner) > 0 && !blank(inner[len(inner)-1]) && !interrupts(l) {
			inner = append(inner, l) // a lazy continuation of the paragraph
		} else {
			break
		}
		i++
	}
	r.out.WriteString("<blockquote>\n")
	r.blocks(inner, false)
	r.out.WriteString("</blockquote>\n")
	return i
}

type item struct {
	lines []string
	task  string // "", " " or "x"
}

func (r *renderer) list(lines []string, i int) int {
	m := reItem.FindStringSubmatch(lines[i])
	ordered := unicode.IsDigit(rune(m[2][0]))
	kind := m[2][len(m[2])-1:]
	start := 1
	if ordered {
		start, _ = strconv.Atoi(m[2][:len(m[2])-1])
	}
	var items []item
	loose := false
	for i < len(lines) {
		m := reItem.FindStringSubmatch(lines[i])
		if m == nil || unicode.IsDigit(rune(m[2][0])) != ordered || m[2][len(m[2])-1:] != kind {
			break
		}
		width := len(m[1]) + len(m[2]) + len(m[3])
		if len(m[3]) > 4 { // a code block right after the marker
			width = len(m[1]) + len(m[2]) + 1
		}
		if blank(lines[i][len(m[0]):]) {
			width = len(m[1]) + len(m[2]) + 1
		}
		it := item{lines: []string{lines[i][min(len(lines[i]), width):]}}
		i++
		for i < len(lines) {
			l := lines[i]
			switch {
			case blank(l):
				// A blank line belongs to the item if more of it follows.
				j := i
				for j < len(lines) && blank(lines[j]) {
					j++
				}
				if j < len(lines) && indent(lines[j]) >= width {
					it.lines = append(it.lines, lines[i:j]...)
					i = j
					continue
				}
			case indent(l) >= width:
				it.lines = append(it.lines, dedent(l, width))
				i++
				continue
			case reItem.MatchString(l):
				// The next item, of this list or another.
			case !interrupts(l) && !blank(it.lines[len(it.lines)-1]):
				it.lines = append(it.lines, l) // lazy continuation
				i++
				continue
			}
			break
		}
		if t := reTask.FindStringSubmatch(it.lines[0]); t != nil {
			it.task = strings.ToLower(t[1])
			it.lines[0] = it.lines[0][len(t[0]):]
		}
		for k := 0; k+1 < len(it.lines); k++ {
			if blank(it.lines[k]) && !blank(it.lines[k+1]) {
				loose = true
			}
		}
		items = append(items, it)
		// Blank lines between items make the list loose.
		j := i
		for j < len(lines) && blank(lines[j]) {
			j++
		}
		if j > i && j < len(lines) {
			if n := reItem.FindStringSubmatch(lines[j]); n != nil && unicode.IsDigit(rune(n[2][0])) == ordered && n[2][len(n[2])-1:] == kind {
				loose = true
				i = j
			}
		}
	}
	tag := "ul"
	if ordered {
		tag = "ol"
	}
	attr := ""
	if ordered && start != 1 {
		attr = ` start="` + strconv.Itoa(start) + `"`
	}
	if hasTasks(items) {
		attr += ` class="tasks"`
	}
	r.out.WriteString("<" + tag + attr + ">\n")
	for _, it := range items {
		r.out.WriteString("<li>")
		if it.task != "" {
			checked := ""
			if it.task == "x" {
				checked = " checked"
			}
			r.out.WriteString(`<input type="checkbox" disabled` + checked + `> `)
		}
		r.blocks(it.lines, !loose)
		r.out.WriteString("</li>\n")
	}
	r.out.WriteString("</" + tag + ">\n")
	return i
}

func hasTasks(items []item) bool {
	for _, it := range items {
		if it.task != "" {
			return true
		}
	}
	return false
}

// cells splits a table row on unescaped pipes outside code spans.
func cells(row string) []string {
	row = strings.TrimSpace(row)
	row = strings.TrimPrefix(row, "|")
	if strings.HasSuffix(row, "|") && !strings.HasSuffix(row, `\|`) {
		row = row[:len(row)-1]
	}
	var out []string
	var cur strings.Builder
	code := 0
	for i := 0; i < len(row); i++ {
		c := row[i]
		switch {
		case c == '\\' && i+1 < len(row) && row[i+1] == '|':
			cur.WriteByte('|')
			i++
			continue
		case c == '`':
			n := run(row, i, '`')
			if code == 0 {
				code = n
			} else if code == n {
				code = 0
			}
			cur.WriteString(row[i : i+n])
			i += n - 1
			continue
		case c == '|' && code == 0:
			out = append(out, strings.TrimSpace(cur.String()))
			cur.Reset()
			continue
		}
		cur.WriteByte(c)
	}
	return append(out, strings.TrimSpace(cur.String()))
}

func (r *renderer) table(lines []string, i int) int {
	head := cells(lines[i])
	var align []string
	for _, d := range cells(lines[i+1]) {
		switch {
		case strings.HasPrefix(d, ":") && strings.HasSuffix(d, ":"):
			align = append(align, ` class="center"`)
		case strings.HasSuffix(d, ":"):
			align = append(align, ` class="right"`)
		default:
			align = append(align, "")
		}
	}
	row := func(cs []string, tag string) {
		r.out.WriteString("<tr>")
		for k := range head {
			v := ""
			if k < len(cs) {
				v = cs[k]
			}
			r.startBlock()
			h, p := r.inline(v, true)
			r.endBlock(p)
			r.out.WriteString("<" + tag + align[k] + ">" + h + "</" + tag + ">")
		}
		r.out.WriteString("</tr>\n")
	}
	r.out.WriteString("<table>\n<thead>\n")
	row(head, "th")
	r.out.WriteString("</thead>\n")
	i += 2
	if i < len(lines) && !blank(lines[i]) && strings.Contains(lines[i], "|") {
		r.out.WriteString("<tbody>\n")
		for i < len(lines) && !blank(lines[i]) && strings.Contains(lines[i], "|") && !interrupts(lines[i]) {
			row(cells(lines[i]), "td")
			i++
		}
		r.out.WriteString("</tbody>\n")
	}
	r.out.WriteString("</table>\n")
	return i
}

func (r *renderer) paragraph(lines []string, i int, tight bool) int {
	var para []string
	for i < len(lines) && !blank(lines[i]) {
		if len(para) > 0 && interrupts(lines[i]) {
			break
		}
		if len(para) > 0 && strings.Contains(lines[i], "|") && i+1 < len(lines) && reDelim.MatchString(lines[i+1]) {
			break
		}
		para = append(para, strings.TrimLeft(lines[i], " \t"))
		i++
	}
	r.startBlock()
	h, p := r.inline(strings.TrimRight(strings.Join(para, "\n"), " \t"), true)
	r.endBlock(p)
	if tight {
		r.out.WriteString(h + "\n")
	} else {
		r.out.WriteString("<p>" + h + "</p>\n")
	}
	return i
}
