// Package server hosts the panel: a JSON API over the wiki, a stream of
// changes and the embedded page.
package server

import (
	"crypto/subtle"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/betulaydurmuss/inkwell/internal/markdown"
	"github.com/betulaydurmuss/inkwell/internal/wiki"
)

// Meta describes the running instance to the panel.
type Meta struct {
	Version  string    `json:"version"`
	Started  time.Time `json:"started"`
	Mode     string    `json:"mode"`
	Dir      string    `json:"dir"`
	Home     string    `json:"home"`
	ReadOnly bool      `json:"read_only"`
}

// Options configure New.
type Options struct {
	Wiki *wiki.Wiki
	Log  *slog.Logger
	// Token, when set, must accompany every API request as a bearer token
	// or a token query parameter.
	Token string
	// ReadOnly refuses saving pages.
	ReadOnly  bool
	Meta      Meta
	Heartbeat time.Duration
}

// Server is an http.Handler.
type Server struct {
	opt Options
	w   *wiki.Wiki
	mux *http.ServeMux
}

// ActionHeader must be present on every request that writes a page. A
// page on another site cannot add it to a form post, so it cannot make
// the panel write.
const ActionHeader = "X-Inkwell-Action"

// New wires the routes.
func New(opt Options) *Server {
	if opt.Heartbeat <= 0 {
		opt.Heartbeat = 15 * time.Second
	}
	opt.Meta.ReadOnly = opt.ReadOnly
	s := &Server{opt: opt, w: opt.Wiki, mux: http.NewServeMux()}
	s.mux.HandleFunc("GET /healthz", func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "text/plain; charset=utf-8")
		_, _ = w.Write([]byte("ok\n"))
	})
	s.mux.Handle("GET /api/meta", s.guard(s.meta))
	s.mux.Handle("GET /api/pages", s.guard(s.pages))
	s.mux.Handle("GET /api/pages/{slug...}", s.guard(s.page))
	s.mux.Handle("PUT /api/pages/{slug...}", s.guard(s.action(s.save)))
	s.mux.Handle("POST /api/preview", s.guard(s.preview))
	s.mux.Handle("GET /api/search", s.guard(s.search))
	s.mux.Handle("GET /api/tags", s.guard(func(w http.ResponseWriter, _ *http.Request) { writeJSON(w, http.StatusOK, s.w.Tags()) }))
	s.mux.Handle("GET /api/graph", s.guard(s.graph))
	s.mux.Handle("GET /api/changes", s.guard(s.changes))
	s.mux.Handle("GET /api/stream", s.guard(s.stream))
	s.mux.Handle("GET /", uiHandler())
	return s
}

func (s *Server) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	h := w.Header()
	h.Set("X-Content-Type-Options", "nosniff")
	h.Set("Referrer-Policy", "no-referrer")
	h.Set("X-Frame-Options", "DENY")
	// Pages may show images from anywhere their authors link to, but run
	// nothing that is not part of the panel.
	h.Set("Content-Security-Policy", "default-src 'self'; img-src 'self' data: https:; style-src 'self'; script-src 'self'; connect-src 'self'; frame-ancestors 'none'; base-uri 'none'; form-action 'none'")
	start := time.Now()
	s.mux.ServeHTTP(w, r)
	if s.opt.Log != nil && r.URL.Path != "/api/stream" {
		s.opt.Log.Debug("http", "method", r.Method, "path", r.URL.Path, "took", time.Since(start))
	}
}

func (s *Server) guard(h http.HandlerFunc) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if s.opt.Token != "" {
			got := r.URL.Query().Get("token")
			if v, ok := strings.CutPrefix(r.Header.Get("Authorization"), "Bearer "); ok {
				got = v
			}
			if subtle.ConstantTimeCompare([]byte(got), []byte(s.opt.Token)) != 1 {
				w.Header().Set("WWW-Authenticate", `Bearer realm="inkwell"`)
				writeError(w, http.StatusUnauthorized, "missing or wrong token")
				return
			}
		}
		w.Header().Set("Cache-Control", "no-store")
		h(w, r)
	})
}

func (s *Server) action(h http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if s.opt.ReadOnly {
			writeError(w, http.StatusForbidden, "the wiki is read-only")
			return
		}
		if r.Header.Get(ActionHeader) == "" {
			writeError(w, http.StatusForbidden, "missing "+ActionHeader+" header")
			return
		}
		h(w, r)
	}
}

func (s *Server) meta(w http.ResponseWriter, _ *http.Request) {
	m := s.opt.Meta
	m.Home = s.w.Home()
	writeJSON(w, http.StatusOK, m)
}

// PageBrief is a page in a list.
type PageBrief struct {
	Slug      string    `json:"slug"`
	Title     string    `json:"title"`
	Tags      []string  `json:"tags"`
	Modified  time.Time `json:"modified"`
	Words     int       `json:"words"`
	Links     int       `json:"links"`
	Backlinks int       `json:"backlinks"`
}

func (s *Server) brief(p *wiki.Page) PageBrief {
	n := 0
	seen := map[string]bool{}
	for _, l := range p.Links {
		if l.Kind == "wiki" && l.Exists && l.Target != p.Slug && !seen[l.Target] {
			seen[l.Target] = true
			n++
		}
	}
	return PageBrief{Slug: p.Slug, Title: p.Title, Tags: p.Tags, Modified: p.Modified, Words: p.Words, Links: n, Backlinks: len(s.w.Backlinks(p.Slug))}
}

func (s *Server) pages(w http.ResponseWriter, r *http.Request) {
	out := []PageBrief{}
	tag := r.URL.Query().Get("tag")
	for _, p := range s.w.Pages() {
		if tag != "" && !has(p.Tags, tag) {
			continue
		}
		out = append(out, s.brief(p))
	}
	writeJSON(w, http.StatusOK, out)
}

func has(ss []string, s string) bool {
	for _, x := range ss {
		if x == s {
			return true
		}
	}
	return false
}

// PageView is a page with everything the reader shows around it.
type PageView struct {
	*wiki.Page
	HTML      string          `json:"html"`
	Source    string          `json:"source"`
	Backlinks []wiki.Backlink `json:"backlinks"`
	// Outgoing lists each page linked to once, existing or not.
	Outgoing []Target `json:"outgoing"`
}

// Target is a page a link points at.
type Target struct {
	Slug   string `json:"slug"`
	Title  string `json:"title"`
	Exists bool   `json:"exists"`
}

func (s *Server) page(w http.ResponseWriter, r *http.Request) {
	name := r.PathValue("slug")
	p, ok := s.w.Page(name)
	if !ok {
		slug := wiki.SlugOf(name)
		for _, wt := range s.w.Wanted() {
			if wt.Slug == slug {
				writeJSON(w, http.StatusNotFound, map[string]any{"error": "no page " + slug + " yet", "slug": slug, "wanted_by": wt.From})
				return
			}
		}
		writeJSON(w, http.StatusNotFound, map[string]any{"error": "no page " + slug, "slug": slug, "wanted_by": []string{}})
		return
	}
	v := PageView{Page: p, HTML: p.HTML, Source: p.Source, Backlinks: s.w.Backlinks(p.Slug), Outgoing: []Target{}}
	seen := map[string]bool{}
	for _, l := range p.Links {
		if l.Kind != "wiki" || l.Target == p.Slug || seen[l.Target] {
			continue
		}
		seen[l.Target] = true
		t := Target{Slug: l.Target, Title: l.Label, Exists: l.Exists}
		if q, ok := s.w.Page(l.Target); ok && l.Exists {
			t.Title = q.Title
		}
		v.Outgoing = append(v.Outgoing, t)
	}
	writeJSON(w, http.StatusOK, v)
}

func (s *Server) save(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Source string `json:"source"`
		Base   string `json:"base"`
	}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, wiki.MaxPage+4096)).Decode(&body); err != nil {
		writeError(w, http.StatusBadRequest, "want {\"source\": \"...\", \"base\": \"hash\"}")
		return
	}
	slug := r.PathValue("slug")
	if p, ok := s.w.Page(slug); ok {
		slug = p.Slug
	}
	p, err := s.w.Save(slug, body.Source, body.Base)
	switch {
	case errors.Is(err, wiki.ErrConflict):
		writeError(w, http.StatusConflict, "someone changed this page since you opened it; copy your text, reload and try again")
	case errors.Is(err, wiki.ErrBadSlug):
		writeError(w, http.StatusBadRequest, fmt.Sprintf("%q is not a page name: use letters, digits, - and _ with / between folders", slug))
	case errors.Is(err, wiki.ErrTooLarge):
		writeError(w, http.StatusRequestEntityTooLarge, err.Error())
	case err != nil:
		writeError(w, http.StatusInternalServerError, err.Error())
	default:
		if s.opt.Log != nil {
			s.opt.Log.Info("page saved", "page", p.Slug, "bytes", p.Size)
		}
		writeJSON(w, http.StatusOK, s.brief(p))
	}
}

// Preview is rendered source that has not been saved.
type Preview struct {
	HTML     string             `json:"html"`
	Headings []markdown.Heading `json:"headings"`
	Tags     []string           `json:"tags"`
	Words    int                `json:"words"`
	Missing  []string           `json:"missing"`
}

func (s *Server) preview(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Slug   string `json:"slug"`
		Source string `json:"source"`
	}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, wiki.MaxPage+4096)).Decode(&body); err != nil {
		writeError(w, http.StatusBadRequest, "want {\"slug\": \"...\", \"source\": \"...\"}")
		return
	}
	d := s.w.Preview(body.Slug, body.Source)
	out := Preview{HTML: d.HTML, Headings: nonNil(d.Headings), Tags: nonNil(d.Tags), Words: d.Words, Missing: []string{}}
	for _, l := range d.Links {
		if l.Kind == "wiki" {
			if _, ok := s.w.Page(l.Target); !ok && !has(out.Missing, l.Target) {
				out.Missing = append(out.Missing, l.Target)
			}
		}
	}
	writeJSON(w, http.StatusOK, out)
}

func (s *Server) search(w http.ResponseWriter, r *http.Request) {
	limit := 30
	if n, err := strconv.Atoi(r.URL.Query().Get("limit")); err == nil && n > 0 {
		limit = min(n, 200)
	}
	writeJSON(w, http.StatusOK, s.w.Search(r.URL.Query().Get("q"), limit))
}

// Graph is the wiki as nodes and edges.
type Graph struct {
	Nodes  []PageBrief   `json:"nodes"`
	Edges  []wiki.Edge   `json:"edges"`
	Wanted []wiki.Wanted `json:"wanted"`
}

func (s *Server) graph(w http.ResponseWriter, _ *http.Request) {
	g := Graph{Nodes: []PageBrief{}, Edges: s.w.Edges(), Wanted: s.w.Wanted()}
	for _, p := range s.w.Pages() {
		g.Nodes = append(g.Nodes, s.brief(p))
	}
	writeJSON(w, http.StatusOK, g)
}

// Changes is what the maintenance page lists.
type Changes struct {
	Recent  []PageBrief   `json:"recent"`
	Wanted  []wiki.Wanted `json:"wanted"`
	Orphans []PageBrief   `json:"orphans"`
}

func (s *Server) changes(w http.ResponseWriter, r *http.Request) {
	n := 30
	if v, err := strconv.Atoi(r.URL.Query().Get("limit")); err == nil && v > 0 {
		n = min(v, 500)
	}
	c := Changes{Recent: []PageBrief{}, Wanted: s.w.Wanted(), Orphans: []PageBrief{}}
	for _, p := range s.w.Recent(n) {
		c.Recent = append(c.Recent, s.brief(p))
	}
	for _, p := range s.w.Orphans() {
		c.Orphans = append(c.Orphans, s.brief(p))
	}
	sort.SliceStable(c.Orphans, func(i, j int) bool { return c.Orphans[i].Title < c.Orphans[j].Title })
	writeJSON(w, http.StatusOK, c)
}

func (s *Server) stream(w http.ResponseWriter, r *http.Request) {
	fl, ok := w.(http.Flusher)
	if !ok {
		writeError(w, http.StatusInternalServerError, "streaming unsupported")
		return
	}
	h := w.Header()
	h.Set("Content-Type", "text/event-stream")
	h.Set("Cache-Control", "no-cache")
	h.Set("X-Accel-Buffering", "no")
	changes, cancel := s.w.Subscribe()
	defer cancel()
	if err := sse(w, "hello", map[string]int{"version": s.w.Version()}); err != nil {
		return
	}
	fl.Flush()
	beat := time.NewTicker(s.opt.Heartbeat)
	defer beat.Stop()
	for {
		select {
		case <-r.Context().Done():
			return
		case <-beat.C:
			if _, err := fmt.Fprint(w, ": beat\n\n"); err != nil {
				return
			}
		case c, ok := <-changes:
			if !ok {
				return
			}
			if err := sse(w, "change", c); err != nil {
				return
			}
		}
		fl.Flush()
	}
}

func sse(w http.ResponseWriter, event string, v any) error {
	b, err := json.Marshal(v)
	if err != nil {
		return err
	}
	_, err = fmt.Fprintf(w, "event: %s\ndata: %s\n\n", event, b)
	return err
}

func nonNil[T any](s []T) []T {
	if s == nil {
		return []T{}
	}
	return s
}

func writeJSON(w http.ResponseWriter, code int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(code)
	_ = json.NewEncoder(w).Encode(v)
}

func writeError(w http.ResponseWriter, code int, msg string) {
	writeJSON(w, code, map[string]string{"error": msg})
}
