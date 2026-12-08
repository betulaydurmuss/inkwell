package wiki

import (
	"sort"
	"strings"
	"unicode"
	"unicode/utf8"
)

// Result is a page that matched a search.
type Result struct {
	Slug  string `json:"slug"`
	Title string `json:"title"`
	Score int    `json:"score"`
	// Snippet is a passage around the first match, in pieces so the
	// matched words can be marked without building HTML here.
	Snippet []Piece `json:"snippet"`
}

// Piece is part of a snippet.
type Piece struct {
	Text string `json:"text"`
	Hit  bool   `json:"hit,omitempty"`
}

func words(s string) []string {
	return strings.FieldsFunc(strings.ToLower(s), func(c rune) bool { return !unicode.IsLetter(c) && !unicode.IsDigit(c) })
}

// matches tells whether a word fits a term. The last term of a query
// matches as a prefix, so results come while it is still being typed.
func matches(word, term string, prefix bool) bool {
	if prefix {
		return strings.HasPrefix(word, term)
	}
	return word == term
}

func count(ws []string, term string, prefix bool) int {
	n := 0
	for _, w := range ws {
		if matches(w, term, prefix) {
			n++
		}
	}
	return n
}

// Search finds the pages that contain every word of the query, in the
// title, a heading, a tag, an alias or the text. Title matches weigh most.
func (w *Wiki) Search(q string, limit int) []Result {
	terms := words(q)
	if len(terms) == 0 {
		return []Result{}
	}
	out := []Result{}
	for _, p := range w.Pages() {
		title := words(p.Title + " " + strings.Join(p.Aliases, " "))
		var heads []string
		for _, h := range p.Headings {
			heads = append(heads, words(h.Text)...)
		}
		tags := words(strings.Join(p.Tags, " "))
		body := words(p.Text)
		score := 0
		for i, t := range terms {
			prefix := i == len(terms)-1
			s := 8*count(title, t, prefix) + 3*count(heads, t, prefix) + 3*count(tags, t, prefix) + min(count(body, t, prefix), 10)
			if s == 0 {
				score = 0
				break
			}
			score += s
		}
		if score == 0 {
			continue
		}
		out = append(out, Result{Slug: p.Slug, Title: p.Title, Score: score, Snippet: snippet(p.Text, terms)})
	}
	sort.SliceStable(out, func(i, j int) bool { return out[i].Score > out[j].Score })
	if limit > 0 && len(out) > limit {
		out = out[:limit]
	}
	return out
}

// snippet cuts about 200 characters of text around the first match and
// marks every matching word in it.
func snippet(text string, terms []string) []Piece {
	text = strings.Join(strings.Fields(text), " ")
	lower := strings.ToLower(text)
	first := -1
	for _, t := range terms {
		if i := indexWord(lower, t); i >= 0 && (first < 0 || i < first) {
			first = i
		}
	}
	start, end := 0, len(text)
	if first > 80 {
		start = min(first-80, len(text))
		for start < len(text) && !utf8.RuneStart(text[start]) {
			start++
		}
		if sp := strings.IndexByte(text[start:], ' '); sp >= 0 && sp < 20 {
			start += sp + 1
		}
	}
	if end-start > 200 {
		end = start + 200
		for end > start && !utf8.RuneStart(text[end]) {
			end--
		}
		if sp := strings.LastIndexByte(text[start:end], ' '); sp > 150 {
			end = start + sp
		}
	}
	part := text[start:end]
	var out []Piece
	if start > 0 {
		out = append(out, Piece{Text: "… "})
	}
	// Walk the words of the passage, marking the ones that match.
	var plain strings.Builder
	i := 0
	for i < len(part) {
		r, size := utf8.DecodeRuneInString(part[i:])
		if !unicode.IsLetter(r) && !unicode.IsDigit(r) {
			plain.WriteString(part[i : i+size])
			i += size
			continue
		}
		j := i
		for j < len(part) {
			r, size := utf8.DecodeRuneInString(part[j:])
			if !unicode.IsLetter(r) && !unicode.IsDigit(r) {
				break
			}
			j += size
		}
		word := part[i:j]
		hit := false
		for k, t := range terms {
			if matches(strings.ToLower(word), t, k == len(terms)-1) {
				hit = true
				break
			}
		}
		if hit {
			if plain.Len() > 0 {
				out = append(out, Piece{Text: plain.String()})
				plain.Reset()
			}
			out = append(out, Piece{Text: word, Hit: true})
		} else {
			plain.WriteString(word)
		}
		i = j
	}
	if plain.Len() > 0 {
		out = append(out, Piece{Text: plain.String()})
	}
	if end < len(text) {
		out = append(out, Piece{Text: " …"})
	}
	return out
}

// indexWord finds term at the start of a word.
func indexWord(s, term string) int {
	for from := 0; ; {
		i := strings.Index(s[from:], term)
		if i < 0 {
			return -1
		}
		i += from
		if r := runeBefore(s, i); i == 0 || !unicode.IsLetter(r) && !unicode.IsDigit(r) {
			return i
		}
		from = i + len(term)
	}
}

func runeBefore(s string, i int) rune {
	r, _ := utf8.DecodeLastRuneInString(s[:i])
	return r
}
