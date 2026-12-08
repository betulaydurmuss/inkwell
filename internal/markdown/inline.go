package markdown

import (
	"html"
	"strings"
	"unicode"
	"unicode/utf8"
)

// node is a piece of a line of inline text. Delimiter runs (* _ ~) stay
// open until emphasis is resolved; everything else is final.
type node struct {
	html  string
	plain string
	delim byte
	count int
	open  bool
	close bool
	// Tags added around a delimiter run when it matched.
	before string
	after  string
}

func isPunct(r rune) bool { return unicode.IsPunct(r) || unicode.IsSymbol(r) }

func runeBefore(s string, i int) rune {
	if i <= 0 {
		return ' '
	}
	r, _ := utf8.DecodeLastRuneInString(s[:i])
	return r
}

func runeAt(s string, i int) rune {
	if i >= len(s) {
		return ' '
	}
	r, _ := utf8.DecodeRuneInString(s[i:])
	return r
}

// inline renders a line (or lines) of inline text. links is false inside
// a link's label, where links cannot nest.
func (r *renderer) inline(s string, links bool) (string, string) {
	var nodes []node
	var text strings.Builder
	flush := func() {
		if text.Len() > 0 {
			t := text.String()
			nodes = append(nodes, node{html: html.EscapeString(t), plain: t})
			text.Reset()
		}
	}
	add := func(n node) {
		flush()
		nodes = append(nodes, n)
	}
	for i := 0; i < len(s); {
		c := s[i]
		switch {
		case c == '\\' && i+1 < len(s) && s[i+1] == '\n':
			add(node{html: "<br>\n", plain: "\n"})
			i += 2
		case c == '\\' && i+1 < len(s) && s[i+1] < 0x80 && isPunct(rune(s[i+1])):
			text.WriteByte(s[i+1])
			i += 2
		case c == '`':
			n := run(s, i, '`')
			end := findRun(s, i+n, '`', n)
			if end < 0 {
				text.WriteString(s[i : i+n])
				i += n
				continue
			}
			code := strings.ReplaceAll(s[i+n:end], "\n", " ")
			if len(code) > 2 && code[0] == ' ' && code[len(code)-1] == ' ' && strings.Trim(code, " ") != "" {
				code = code[1 : len(code)-1]
			}
			add(node{html: "<code>" + html.EscapeString(code) + "</code>", plain: code})
			i = end + n
		case c == '!' && links && i+1 < len(s) && s[i+1] == '[':
			if n, adv, ok := r.link(s[i+1:], true); ok {
				add(n)
				i += 1 + adv
			} else {
				text.WriteByte(c)
				i++
			}
		case c == '[' && links && strings.HasPrefix(s[i:], "[["):
			if n, adv, ok := r.wikilink(s[i:]); ok {
				add(n)
				i += adv
			} else {
				text.WriteString("[[")
				i += 2
			}
		case c == '[' && links:
			if n, adv, ok := r.link(s[i:], false); ok {
				add(n)
				i += adv
			} else {
				text.WriteByte(c)
				i++
			}
		case c == '<':
			if n, adv, ok := autolink(s[i:]); ok && links {
				r.addLink(n.plain, n.plain, "url")
				add(n)
				i += adv
			} else {
				text.WriteByte(c)
				i++
			}
		case c == '*' || c == '_' || c == '~':
			n := run(s, i, c)
			if c == '~' && n != 2 {
				text.WriteString(s[i : i+n])
				i += n
				continue
			}
			before, after := runeBefore(s, i), runeAt(s, i+n)
			left := !unicode.IsSpace(after) && (!isPunct(after) || unicode.IsSpace(before) || isPunct(before))
			right := !unicode.IsSpace(before) && (!isPunct(before) || unicode.IsSpace(after) || isPunct(after))
			d := node{delim: c, count: n, open: left, close: right}
			if c == '_' {
				d.open = left && (!right || isPunct(before))
				d.close = right && (!left || isPunct(after))
			}
			add(d)
			i += n
		case c == '#' && links && r.opt.Tag != nil:
			if tag, adv := tagAt(s, i); adv > 0 {
				r.addTag(tag)
				add(node{html: `<a class="tag" href="` + html.EscapeString(r.opt.Tag(tag)) + `">#` + html.EscapeString(tag) + `</a>`, plain: "#" + tag})
				i += adv
			} else {
				text.WriteByte(c)
				i++
			}
		case c == '\n':
			t := text.String()
			if strings.HasSuffix(t, "  ") {
				text.Reset()
				text.WriteString(strings.TrimRight(t, " "))
				add(node{html: "<br>\n", plain: "\n"})
			} else {
				text.Reset()
				text.WriteString(strings.TrimRight(t, " "))
				text.WriteByte('\n')
			}
			i++
		default:
			text.WriteByte(c)
			i++
		}
	}
	flush()
	emphasis(nodes)
	var h, p strings.Builder
	for _, n := range nodes {
		if n.delim != 0 {
			lit := strings.Repeat(string(n.delim), n.count)
			h.WriteString(n.before)
			h.WriteString(lit)
			h.WriteString(n.after)
			p.WriteString(lit)
			continue
		}
		h.WriteString(n.html)
		p.WriteString(n.plain)
	}
	return h.String(), p.String()
}

// emphasis pairs delimiter runs into <em>, <strong> and <del>.
func emphasis(nodes []node) {
	for ci := range nodes {
		cl := &nodes[ci]
		for cl.delim != 0 && cl.close && cl.count > 0 {
			oi := -1
			for j := ci - 1; j >= 0; j-- {
				o := &nodes[j]
				if o.delim == cl.delim && o.open && o.count > 0 {
					oi = j
					break
				}
			}
			if oi < 0 {
				break
			}
			op := &nodes[oi]
			use := 1
			if op.count >= 2 && cl.count >= 2 {
				use = 2
			}
			tag := "em"
			switch {
			case cl.delim == '~':
				tag = "del"
			case use == 2:
				tag = "strong"
			}
			op.count -= use
			cl.count -= use
			// Later matches between the same runs wrap the earlier ones.
			op.after = "<" + tag + ">" + op.after
			cl.before += "</" + tag + ">"
			// Runs between them can no longer match across.
			for j := oi + 1; j < ci; j++ {
				if nodes[j].delim != 0 {
					nodes[j].open, nodes[j].close = false, false
				}
			}
		}
	}
}

func run(s string, i int, c byte) int {
	n := 0
	for i+n < len(s) && s[i+n] == c {
		n++
	}
	return n
}

// findRun finds a run of exactly n c's at or after i.
func findRun(s string, i int, c byte, n int) int {
	for i < len(s) {
		j := strings.IndexByte(s[i:], c)
		if j < 0 {
			return -1
		}
		j += i
		if m := run(s, j, c); m == n {
			return j
		} else {
			i = j + m
		}
	}
	return -1
}

// closing finds the bracket that closes s[0], counting nesting and
// skipping escapes and code spans.
func closing(s string, open, shut byte) int {
	depth := 0
	for i := 0; i < len(s); i++ {
		switch s[i] {
		case '\\':
			i++
		case '`':
			n := run(s, i, '`')
			if e := findRun(s, i+n, '`', n); e >= 0 {
				i = e + n - 1
			} else {
				i += n - 1
			}
		case open:
			depth++
		case shut:
			depth--
			if depth == 0 {
				return i
			}
		}
	}
	return -1
}

// link reads [label](dest "title"), or an image when image is set. s
// starts at the opening bracket.
func (r *renderer) link(s string, image bool) (node, int, bool) {
	end := closing(s, '[', ']')
	if end < 0 || end+1 >= len(s) || s[end+1] != '(' {
		return node{}, 0, false
	}
	pe := closing(s[end+1:], '(', ')')
	if pe < 0 {
		return node{}, 0, false
	}
	inner := strings.TrimSpace(s[end+2 : end+1+pe])
	dest, title := inner, ""
	if strings.HasPrefix(dest, "<") {
		if k := strings.IndexByte(dest, '>'); k > 0 {
			dest, title = dest[1:k], strings.TrimSpace(dest[k+1:])
		}
	} else if k := strings.IndexAny(dest, " \t\n"); k >= 0 {
		dest, title = dest[:k], strings.TrimSpace(dest[k:])
	}
	if title != "" {
		if len(title) < 2 || !strings.ContainsRune(`"'(`, rune(title[0])) {
			return node{}, 0, false
		}
		title = title[1 : len(title)-1]
	}
	label := s[1:end]
	adv := end + 2 + pe
	href := SafeURL(dest)
	t := ""
	if title != "" {
		t = ` title="` + html.EscapeString(title) + `"`
	}
	if image {
		_, alt := r.inline(label, false)
		return node{html: `<img src="` + html.EscapeString(href) + `" alt="` + html.EscapeString(alt) + `"` + t + `>`, plain: alt}, adv, true
	}
	lh, lp := r.inline(label, false)
	r.addLink(dest, lp, "url")
	return node{html: `<a href="` + html.EscapeString(href) + `"` + t + `>` + lh + `</a>`, plain: lp}, adv, true
}

// wikilink reads [[Page]], [[Page|label]] or [[Page#Heading]].
func (r *renderer) wikilink(s string) (node, int, bool) {
	end := strings.Index(s, "]]")
	if end < 0 || strings.ContainsAny(s[2:end], "[\n") {
		return node{}, 0, false
	}
	inner := strings.TrimSpace(s[2:end])
	if inner == "" {
		return node{}, 0, false
	}
	target, label, _ := strings.Cut(inner, "|")
	target = strings.TrimSpace(target)
	page, frag, _ := strings.Cut(target, "#")
	label = strings.TrimSpace(label)
	if label == "" {
		label = target
		if page == "" {
			label = frag
		}
	}
	href, ok := "#", true
	if r.opt.Wiki != nil {
		href, ok = r.opt.Wiki(strings.TrimSpace(page), strings.TrimSpace(frag))
	}
	cls := "wikilink"
	if !ok {
		cls += " missing"
	}
	if page != "" {
		r.addLink(strings.TrimSpace(page), label, "wiki")
	}
	return node{html: `<a class="` + cls + `" href="` + html.EscapeString(href) + `">` + html.EscapeString(label) + `</a>`, plain: label}, end + 2, true
}

func autolink(s string) (node, int, bool) {
	end := strings.IndexByte(s, '>')
	if end < 0 {
		return node{}, 0, false
	}
	u := s[1:end]
	if strings.ContainsAny(u, " <\n") || u == "" {
		return node{}, 0, false
	}
	href := ""
	switch {
	case strings.HasPrefix(u, "http://"), strings.HasPrefix(u, "https://"):
		href = u
	case strings.Contains(u, "@") && !strings.Contains(u, ":"):
		href = "mailto:" + u
	default:
		return node{}, 0, false
	}
	return node{html: `<a href="` + html.EscapeString(href) + `">` + html.EscapeString(u) + `</a>`, plain: u}, end + 1, true
}

// tagAt reads #tag at i: letters, digits, - _ and /, with at least one
// letter, after a space or the start of the text.
func tagAt(s string, i int) (string, int) {
	if b := runeBefore(s, i); i > 0 && !unicode.IsSpace(b) && b != '(' {
		return "", 0
	}
	j := i + 1
	letter := false
	for j < len(s) {
		c, w := utf8.DecodeRuneInString(s[j:])
		if unicode.IsLetter(c) {
			letter = true
		} else if !unicode.IsDigit(c) && c != '-' && c != '_' && c != '/' {
			break
		}
		j += w
	}
	tag := strings.TrimRight(s[i+1:j], "-_/")
	if !letter || tag == "" {
		return "", 0
	}
	return strings.ToLower(tag), 1 + len(tag)
}

// SafeURL keeps http, https, mailto, relative and fragment links and
// turns anything else (javascript:, data: ...) into "#".
func SafeURL(u string) string {
	u = strings.TrimSpace(u)
	i := strings.IndexAny(u, ":/?#")
	if i < 0 || u[i] != ':' {
		return u
	}
	switch strings.ToLower(u[:i]) {
	case "http", "https", "mailto":
		return u
	}
	return "#"
}
