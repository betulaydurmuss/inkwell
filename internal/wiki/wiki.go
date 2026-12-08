// Package wiki keeps a directory of Markdown files as a wiki: pages with
// titles and aliases, the links between them in both directions, tags,
// pages that are linked to but not written yet, and search.
package wiki

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io/fs"
	"log/slog"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"time"
	"unicode"

	"github.com/betulaydurmuss/inkwell/internal/markdown"
)

// MaxPage is the largest file read as a page.
const MaxPage = 1 << 20

// Errors from Save.
var (
	ErrConflict = errors.New("the page changed since it was opened")
	ErrBadSlug  = errors.New("not a valid page name")
	ErrTooLarge = errors.New("page larger than 1 MB")
	ErrNotFound = errors.New("no such page")
)

// Page is one Markdown file.
type Page struct {
	Slug     string             `json:"slug"`
	Path     string             `json:"path"`
	Title    string             `json:"title"`
	Aliases  []string           `json:"aliases"`
	Tags     []string           `json:"tags"`
	Modified time.Time          `json:"modified"`
	Size     int                `json:"size"`
	Words    int                `json:"words"`
	Hash     string             `json:"hash"`
	Headings []markdown.Heading `json:"headings"`
	// Links are the page's outgoing links; a wiki link's Target is the
	// slug it resolves to, or the slug a new page would get.
	Links  []Link `json:"links"`
	Source string `json:"-"`
	HTML   string `json:"-"`
	Text   string `json:"-"`
}

// Link is an outgoing link.
type Link struct {
	markdown.Link
	Exists bool `json:"exists"`
}

// Backlink is a page that links here, with the passage the link is in.
type Backlink struct {
	Slug    string `json:"slug"`
	Title   string `json:"title"`
	Context string `json:"context"`
}

type file struct {
	mod  time.Time
	size int64
}

// Wiki is a directory of pages. It is safe for concurrent use.
type Wiki struct {
	dir string
	log *slog.Logger

	mu      sync.RWMutex
	pages   map[string]*Page
	names   map[string]string // slugs of titles, aliases and file names -> page
	back    map[string][]Backlink
	wanted  map[string][]string // missing page -> pages linking to it
	tags    map[string][]string
	seen    map[string]file
	loaded  time.Time
	version int

	subMu sync.Mutex
	subs  map[chan Change]struct{}
}

// Change reports pages that were added, changed or removed.
type Change struct {
	Version int      `json:"version"`
	Slugs   []string `json:"slugs"`
}

// Open reads every page under dir.
func Open(dir string, log *slog.Logger) (*Wiki, error) {
	if log == nil {
		log = slog.New(slog.DiscardHandler)
	}
	st, err := os.Stat(dir)
	if err != nil {
		return nil, err
	}
	if !st.IsDir() {
		return nil, fmt.Errorf("%s is not a directory", dir)
	}
	w := &Wiki{dir: dir, log: log, subs: map[chan Change]struct{}{}}
	if _, err := w.Scan(); err != nil {
		return nil, err
	}
	return w, nil
}

// Dir is the wiki's directory.
func (w *Wiki) Dir() string { return w.dir }

// SlugOf turns a file path (relative to the wiki, with or without .md) or
// a page name into a slug: lower case, words joined by dashes, folders
// kept with slashes.
func SlugOf(name string) string {
	name = strings.TrimSuffix(filepath.ToSlash(name), ".md")
	var parts []string
	for _, p := range strings.Split(name, "/") {
		if s := markdown.Slug(p); s != "" {
			parts = append(parts, s)
		}
	}
	return strings.Join(parts, "/")
}

// ValidSlug tells whether a slug can name a file inside the wiki.
func ValidSlug(slug string) bool {
	if slug == "" || len(slug) > 200 {
		return false
	}
	for _, p := range strings.Split(slug, "/") {
		if p == "" || p == "." || p == ".." {
			return false
		}
		for _, c := range p {
			if !unicode.IsLetter(c) && !unicode.IsDigit(c) && c != '-' && c != '_' {
				return false
			}
		}
	}
	return true
}

func hash(s string) string {
	h := sha256.Sum256([]byte(s))
	return hex.EncodeToString(h[:8])
}

// titleFrom guesses a title from the first level-one heading, or the file
// name.
func titleFrom(body, path string) string {
	for _, line := range strings.Split(body, "\n") {
		if t, ok := strings.CutPrefix(strings.TrimSpace(line), "# "); ok {
			return strings.TrimSpace(strings.TrimRight(t, "# "))
		}
	}
	base := strings.TrimSuffix(filepath.Base(path), ".md")
	base = strings.NewReplacer("-", " ", "_", " ").Replace(base)
	if base == "" {
		return path
	}
	return strings.ToUpper(base[:1]) + base[1:]
}

type raw struct {
	rel    string
	src    string
	mod    time.Time
	size   int64
	meta   Meta
	body   string
	slug   string
	title  string
	broken error
}

// Scan rereads the directory if any file was added, changed or removed,
// and returns the slugs that changed.
func (w *Wiki) Scan() ([]string, error) {
	seen := map[string]file{}
	var paths []string
	err := filepath.WalkDir(w.dir, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		name := d.Name()
		if p != w.dir && strings.HasPrefix(name, ".") {
			if d.IsDir() {
				return filepath.SkipDir
			}
			return nil
		}
		if d.IsDir() || !strings.HasSuffix(strings.ToLower(name), ".md") || d.Type()&fs.ModeSymlink != 0 {
			return nil
		}
		info, err := d.Info()
		if err != nil {
			return nil //nolint:nilerr // a file that vanished mid-walk is skipped
		}
		rel, _ := filepath.Rel(w.dir, p)
		seen[filepath.ToSlash(rel)] = file{info.ModTime(), info.Size()}
		paths = append(paths, filepath.ToSlash(rel))
		return nil
	})
	if err != nil {
		return nil, err
	}
	w.mu.RLock()
	same := len(seen) == len(w.seen)
	for k, v := range seen {
		if o, ok := w.seen[k]; !ok || !o.mod.Equal(v.mod) || o.size != v.size {
			same = false
			break
		}
	}
	w.mu.RUnlock()
	if same && w.pages != nil {
		return nil, nil
	}
	sort.Strings(paths)
	var raws []*raw
	for _, rel := range paths {
		r := &raw{rel: rel, mod: seen[rel].mod, size: seen[rel].size}
		if r.size > MaxPage {
			w.log.Warn("page too large, left out", "file", rel, "size", r.size)
			continue
		}
		b, err := os.ReadFile(filepath.Join(w.dir, filepath.FromSlash(rel)))
		if err != nil {
			w.log.Warn("page unreadable, left out", "file", rel, "err", err)
			continue
		}
		r.src = strings.ToValidUTF8(string(b), "�")
		r.meta, r.body = SplitFront(r.src)
		r.slug = SlugOf(rel)
		if r.slug == "" {
			continue
		}
		r.title = r.meta.Title
		if r.title == "" {
			r.title = titleFrom(r.body, rel)
		}
		raws = append(raws, r)
	}
	changed := w.build(raws)
	w.mu.Lock()
	w.seen = seen
	w.mu.Unlock()
	if len(changed) > 0 {
		w.publish(changed)
	}
	return changed, nil
}

// build renders every page and indexes the links between them.
func (w *Wiki) build(raws []*raw) []string {
	pages := map[string]*Page{}
	names := map[string]string{}
	claim := func(name, slug string) {
		if k := SlugOf(name); k != "" {
			if _, taken := names[k]; !taken {
				names[k] = slug
			}
		}
	}
	for _, r := range raws {
		if _, dup := pages[r.slug]; dup {
			w.log.Warn("two files give the same page name, keeping the first", "file", r.rel, "slug", r.slug)
			r.broken = errors.New("duplicate")
			continue
		}
		pages[r.slug] = &Page{Slug: r.slug}
		names[r.slug] = r.slug
	}
	// Titles and aliases, then bare file names in folders, in that order
	// of precedence.
	for _, r := range raws {
		if r.broken == nil {
			claim(r.title, r.slug)
			for _, a := range r.meta.Aliases {
				claim(a, r.slug)
			}
		}
	}
	for _, r := range raws {
		if r.broken == nil {
			claim(r.slug[strings.LastIndexByte(r.slug, '/')+1:], r.slug)
		}
	}
	resolve := func(target string) (string, bool) {
		k := SlugOf(target)
		if s, ok := names[k]; ok {
			return s, true
		}
		return k, false
	}
	back := map[string][]Backlink{}
	wanted := map[string][]string{}
	tags := map[string][]string{}
	for _, r := range raws {
		if r.broken != nil {
			continue
		}
		p := pages[r.slug]
		doc := markdown.Render(r.body, markdown.Options{
			Wiki: func(page, heading string) (string, bool) {
				slug, ok := r.slug, true
				if page != "" {
					slug, ok = resolve(page)
				}
				href := "#/page/" + slug
				if heading != "" {
					href += "?h=" + markdown.Slug(heading)
				}
				return href, ok
			},
			Tag: func(tag string) string { return "#/tags/" + tag },
		})
		*p = Page{
			Slug: r.slug, Path: r.rel, Title: r.title, Aliases: nonNil(r.meta.Aliases), Modified: r.mod.UTC(),
			Size: len(r.src), Words: doc.Words, Hash: hash(r.src), Headings: nonNil(doc.Headings),
			Source: r.src, HTML: doc.HTML, Text: doc.Text, Links: []Link{},
		}
		seenTag := map[string]bool{}
		for _, t := range append(append([]string{}, r.meta.Tags...), doc.Tags...) {
			if !seenTag[t] {
				seenTag[t] = true
				p.Tags = append(p.Tags, t)
				tags[t] = append(tags[t], r.slug)
			}
		}
		p.Tags = nonNil(p.Tags)
		linked := map[string]bool{}
		for _, l := range doc.Links {
			out := Link{Link: l, Exists: true}
			if l.Kind == "wiki" {
				slug, ok := resolve(l.Target)
				out.Target, out.Exists = slug, ok
				switch {
				case !ok:
					if !contains(wanted[slug], r.slug) {
						wanted[slug] = append(wanted[slug], r.slug)
					}
				case slug != r.slug && !linked[slug]:
					linked[slug] = true
					back[slug] = append(back[slug], Backlink{Slug: r.slug, Title: r.title, Context: l.Context})
				}
			}
			p.Links = append(p.Links, out)
		}
	}
	for _, bs := range back {
		sort.Slice(bs, func(i, j int) bool { return bs[i].Title < bs[j].Title })
	}

	w.mu.Lock()
	defer w.mu.Unlock()
	var changed []string
	for slug, p := range pages {
		if o, ok := w.pages[slug]; !ok || o.Hash != p.Hash {
			changed = append(changed, slug)
		}
	}
	for slug := range w.pages {
		if _, ok := pages[slug]; !ok {
			changed = append(changed, slug)
		}
	}
	sort.Strings(changed)
	w.pages, w.names, w.back, w.wanted, w.tags = pages, names, back, wanted, tags
	w.loaded = time.Now()
	if len(changed) > 0 {
		w.version++
	}
	return changed
}

func contains(ss []string, s string) bool {
	for _, x := range ss {
		if x == s {
			return true
		}
	}
	return false
}

func nonNil[T any](s []T) []T {
	if s == nil {
		return []T{}
	}
	return s
}

// Version counts the changes seen since the wiki was opened.
func (w *Wiki) Version() int {
	w.mu.RLock()
	defer w.mu.RUnlock()
	return w.version
}

// Page returns a page by slug, or by any name that resolves to it.
func (w *Wiki) Page(name string) (*Page, bool) {
	w.mu.RLock()
	defer w.mu.RUnlock()
	if p, ok := w.pages[name]; ok {
		return p, true
	}
	if s, ok := w.names[SlugOf(name)]; ok {
		return w.pages[s], true
	}
	return nil, false
}

// Pages lists every page by title.
func (w *Wiki) Pages() []*Page {
	w.mu.RLock()
	defer w.mu.RUnlock()
	out := make([]*Page, 0, len(w.pages))
	for _, p := range w.pages {
		out = append(out, p)
	}
	sort.Slice(out, func(i, j int) bool {
		a, b := strings.ToLower(out[i].Title), strings.ToLower(out[j].Title)
		if a != b {
			return a < b
		}
		return out[i].Slug < out[j].Slug
	})
	return out
}

// Backlinks lists the pages that link to slug.
func (w *Wiki) Backlinks(slug string) []Backlink {
	w.mu.RLock()
	defer w.mu.RUnlock()
	return append([]Backlink{}, w.back[slug]...)
}

// Wanted is a page that is linked to but does not exist.
type Wanted struct {
	Slug string   `json:"slug"`
	From []string `json:"from"`
}

// Wanted lists missing pages, the most wanted first.
func (w *Wiki) Wanted() []Wanted {
	w.mu.RLock()
	defer w.mu.RUnlock()
	out := []Wanted{}
	for s, from := range w.wanted {
		out = append(out, Wanted{s, append([]string{}, from...)})
	}
	sort.Slice(out, func(i, j int) bool {
		if len(out[i].From) != len(out[j].From) {
			return len(out[i].From) > len(out[j].From)
		}
		return out[i].Slug < out[j].Slug
	})
	return out
}

// Home is the slug of the front page: "index", "home" or "readme" if one
// exists, else the first page by title.
func (w *Wiki) Home() string {
	w.mu.RLock()
	for _, s := range []string{"index", "home", "readme"} {
		if _, ok := w.pages[s]; ok {
			w.mu.RUnlock()
			return s
		}
	}
	w.mu.RUnlock()
	if ps := w.Pages(); len(ps) > 0 {
		return ps[0].Slug
	}
	return ""
}

// Orphans lists pages nothing links to, apart from the front page.
func (w *Wiki) Orphans() []*Page {
	home := w.Home()
	var out []*Page
	for _, p := range w.Pages() {
		if p.Slug != home && len(w.Backlinks(p.Slug)) == 0 {
			out = append(out, p)
		}
	}
	return out
}

// Tag is a tag and the pages that carry it.
type Tag struct {
	Name  string   `json:"name"`
	Pages []string `json:"pages"`
}

// Tags lists every tag, by name.
func (w *Wiki) Tags() []Tag {
	w.mu.RLock()
	defer w.mu.RUnlock()
	out := []Tag{}
	for t, ps := range w.tags {
		cp := append([]string{}, ps...)
		sort.Strings(cp)
		out = append(out, Tag{t, cp})
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Name < out[j].Name })
	return out
}

// Recent lists pages by when their files last changed, newest first.
func (w *Wiki) Recent(n int) []*Page {
	ps := w.Pages()
	sort.SliceStable(ps, func(i, j int) bool { return ps[i].Modified.After(ps[j].Modified) })
	if n > 0 && len(ps) > n {
		ps = ps[:n]
	}
	return ps
}

// Edge is a link from one existing page to another.
type Edge struct {
	From string `json:"from"`
	To   string `json:"to"`
}

// Edges lists the links between existing pages, once each way.
func (w *Wiki) Edges() []Edge {
	w.mu.RLock()
	defer w.mu.RUnlock()
	out := []Edge{}
	for to, bs := range w.back {
		for _, b := range bs {
			out = append(out, Edge{b.Slug, to})
		}
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].From != out[j].From {
			return out[i].From < out[j].From
		}
		return out[i].To < out[j].To
	})
	return out
}

// Save writes a page's source. base is the hash the editor started from;
// when the file has changed since, Save refuses with ErrConflict. An
// empty base creates a page and refuses if one exists.
func (w *Wiki) Save(slug, src, base string) (*Page, error) {
	if !ValidSlug(slug) {
		return nil, ErrBadSlug
	}
	if len(src) > MaxPage {
		return nil, ErrTooLarge
	}
	w.mu.RLock()
	cur, exists := w.pages[slug]
	w.mu.RUnlock()
	path := filepath.Join(w.dir, filepath.FromSlash(slug)+".md")
	if exists {
		path = filepath.Join(w.dir, filepath.FromSlash(cur.Path))
		// The file may have changed on disk since the last scan.
		if b, err := os.ReadFile(path); err == nil && hash(string(b)) != base { //nolint:gosec // a page of this wiki
			return nil, ErrConflict
		}
	} else if base != "" {
		return nil, ErrConflict
	} else if _, err := os.Stat(path); err == nil {
		return nil, ErrConflict
	}
	if !strings.HasSuffix(src, "\n") {
		src += "\n"
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o750); err != nil {
		return nil, err
	}
	tmp, err := os.CreateTemp(filepath.Dir(path), ".inkwell-*")
	if err != nil {
		return nil, err
	}
	if _, err := tmp.WriteString(src); err != nil {
		_ = tmp.Close()
		_ = os.Remove(tmp.Name())
		return nil, err
	}
	if err := tmp.Close(); err != nil {
		_ = os.Remove(tmp.Name())
		return nil, err
	}
	if err := os.Rename(tmp.Name(), path); err != nil {
		_ = os.Remove(tmp.Name())
		return nil, err
	}
	if _, err := w.Scan(); err != nil {
		return nil, err
	}
	p, ok := w.Page(slug)
	if !ok {
		return nil, ErrNotFound
	}
	return p, nil
}

// Preview renders source as it would appear on the page slug, without
// saving it.
func (w *Wiki) Preview(slug, src string) *markdown.Doc {
	_, body := SplitFront(src)
	w.mu.RLock()
	names := w.names
	w.mu.RUnlock()
	return markdown.Render(body, markdown.Options{
		Wiki: func(page, heading string) (string, bool) {
			target, ok := slug, true
			if page != "" {
				k := SlugOf(page)
				target, ok = names[k]
				if !ok {
					target = k
				}
			}
			href := "#/page/" + target
			if heading != "" {
				href += "?h=" + markdown.Slug(heading)
			}
			return href, ok
		},
		Tag: func(tag string) string { return "#/tags/" + tag },
	})
}

// Subscribe returns a channel of changes and a function to stop them.
func (w *Wiki) Subscribe() (<-chan Change, func()) {
	ch := make(chan Change, 16)
	w.subMu.Lock()
	w.subs[ch] = struct{}{}
	w.subMu.Unlock()
	return ch, func() {
		w.subMu.Lock()
		defer w.subMu.Unlock()
		if _, ok := w.subs[ch]; ok {
			delete(w.subs, ch)
			close(ch)
		}
	}
}

func (w *Wiki) publish(slugs []string) {
	c := Change{Version: w.Version(), Slugs: slugs}
	w.subMu.Lock()
	defer w.subMu.Unlock()
	for ch := range w.subs {
		select {
		case ch <- c:
		default:
		}
	}
}

// Watch rescans the directory every interval until done is closed.
func (w *Wiki) Watch(done <-chan struct{}, every time.Duration) {
	t := time.NewTicker(every)
	defer t.Stop()
	for {
		select {
		case <-done:
			return
		case <-t.C:
			changed, err := w.Scan()
			if err != nil {
				w.log.Warn("scan failed", "err", err)
				continue
			}
			if len(changed) > 0 {
				w.log.Info("pages changed", "pages", strings.Join(changed, ", "))
			}
		}
	}
}
