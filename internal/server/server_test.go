package server

import (
	"bufio"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/betulaydurmuss/inkwell/internal/demo"
	"github.com/betulaydurmuss/inkwell/internal/wiki"
)

type fixture struct {
	srv *httptest.Server
	w   *wiki.Wiki
	dir string
}

func setup(t *testing.T, opt Options) *fixture {
	t.Helper()
	dir := t.TempDir()
	if err := demo.Unpack(dir, time.Now()); err != nil {
		t.Fatal(err)
	}
	w, err := wiki.Open(dir, nil)
	if err != nil {
		t.Fatal(err)
	}
	opt.Wiki = w
	opt.Heartbeat = 50 * time.Millisecond
	f := &fixture{w: w, dir: dir, srv: httptest.NewServer(New(opt))}
	t.Cleanup(f.srv.Close)
	return f
}

func (f *fixture) do(t *testing.T, method, path, body string, action bool) (int, string) {
	t.Helper()
	req, _ := http.NewRequest(method, f.srv.URL+path, strings.NewReader(body))
	if action {
		req.Header.Set(ActionHeader, "1")
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	b, _ := io.ReadAll(resp.Body)
	return resp.StatusCode, string(b)
}

func TestRead(t *testing.T) {
	f := setup(t, Options{Meta: Meta{Version: "test", Mode: "demo"}})
	code, b := f.do(t, "GET", "/api/meta", "", false)
	if code != 200 || !strings.Contains(b, `"home":"index"`) || !strings.Contains(b, `"read_only":false`) {
		t.Fatalf("%d %s", code, b)
	}

	_, b = f.do(t, "GET", "/api/pages", "", false)
	var pages []PageBrief
	_ = json.Unmarshal([]byte(b), &pages)
	if len(pages) != 17 || pages[0].Title != "2026-11 Meeting" {
		t.Fatalf("%d pages, first %+v", len(pages), pages[0])
	}
	_, b = f.do(t, "GET", "/api/pages?tag=pests", "", false)
	_ = json.Unmarshal([]byte(b), &pages)
	if len(pages) != 2 {
		t.Fatalf("pests %+v", pages)
	}

	code, b = f.do(t, "GET", "/api/pages/plants/tomatoes", "", false)
	var v struct {
		Slug      string          `json:"slug"`
		HTML      string          `json:"html"`
		Source    string          `json:"source"`
		Hash      string          `json:"hash"`
		Backlinks []wiki.Backlink `json:"backlinks"`
		Outgoing  []Target        `json:"outgoing"`
		Headings  []any           `json:"headings"`
	}
	if err := json.Unmarshal([]byte(b), &v); err != nil || code != 200 {
		t.Fatalf("%d %v", code, err)
	}
	if !strings.Contains(v.HTML, `<h2 id="care">`) || !strings.HasPrefix(v.Source, "---\ntitle: Tomatoes") || v.Hash == "" || len(v.Backlinks) < 6 || len(v.Outgoing) != 4 || len(v.Headings) != 4 {
		t.Fatalf("page %+v", v)
	}
	// An alias reaches the page under its own slug.
	if _, b = f.do(t, "GET", "/api/pages/Tomato", "", false); !strings.Contains(b, `"slug":"plants/tomatoes"`) {
		t.Fatalf("alias %s", b[:80])
	}
	code, b = f.do(t, "GET", "/api/pages/rain-barrel", "", false)
	if code != 404 || !strings.Contains(b, `"wanted_by":["meetings/2026-11-meeting","watering","winter-prep"]`) {
		t.Fatalf("wanted %d %s", code, b)
	}
	if code, b = f.do(t, "GET", "/api/pages/nothing", "", false); code != 404 || !strings.Contains(b, `"wanted_by":[]`) {
		t.Fatalf("missing %d %s", code, b)
	}

	_, b = f.do(t, "GET", "/api/search?q=slugs+beer", "", false)
	if !strings.Contains(b, `"slug":"pests/slugs"`) || !strings.Contains(b, `"hit":true`) {
		t.Fatalf("search %s", b)
	}
	_, b = f.do(t, "GET", "/api/tags", "", false)
	if !strings.Contains(b, `{"name":"vegetables","pages":["plants/beans","plants/garlic","plants/tomatoes"]}`) {
		t.Fatalf("tags %s", b)
	}
	_, b = f.do(t, "GET", "/api/graph", "", false)
	var g Graph
	_ = json.Unmarshal([]byte(b), &g)
	if len(g.Nodes) != 17 || len(g.Edges) < 30 || len(g.Wanted) != 2 {
		t.Fatalf("graph %d nodes %d edges %d wanted", len(g.Nodes), len(g.Edges), len(g.Wanted))
	}
	_, b = f.do(t, "GET", "/api/changes?limit=5", "", false)
	var c Changes
	_ = json.Unmarshal([]byte(b), &c)
	if len(c.Recent) != 5 || len(c.Orphans) != 1 || c.Orphans[0].Slug != "old-fence-quote" || len(c.Wanted) != 2 {
		t.Fatalf("changes %+v", c)
	}
	code, b = f.do(t, "GET", "/", "", false)
	if code != 200 || !strings.Contains(b, "<!doctype html>") {
		t.Fatalf("page %d", code)
	}
}

func TestSaveAndPreview(t *testing.T) {
	f := setup(t, Options{})
	_, b := f.do(t, "GET", "/api/pages/compost", "", false)
	var p struct {
		Hash string `json:"hash"`
	}
	_ = json.Unmarshal([]byte(b), &p)

	body := `{"source":"# Compost\n\nNow with a [[Rain Barrel]].","base":"` + p.Hash + `"}`
	if code, _ := f.do(t, "PUT", "/api/pages/compost", body, false); code != 403 {
		t.Fatalf("no action header: %d", code)
	}
	code, b := f.do(t, "PUT", "/api/pages/compost", body, true)
	if code != 200 || !strings.Contains(b, `"slug":"compost"`) {
		t.Fatalf("save %d %s", code, b)
	}
	src, _ := os.ReadFile(filepath.Join(f.dir, "compost.md"))
	if !strings.Contains(string(src), "Rain Barrel") {
		t.Fatal("not written")
	}
	if code, b = f.do(t, "PUT", "/api/pages/compost", body, true); code != 409 || !strings.Contains(b, "changed this page") {
		t.Fatalf("stale save %d %s", code, b)
	}
	if code, _ = f.do(t, "PUT", "/api/pages/rain-barrel", `{"source":"# Rain Barrel\n","base":""}`, true); code != 200 {
		t.Fatalf("create %d", code)
	}
	if code, _ = f.do(t, "PUT", "/api/pages/..%2Fescape", `{"source":"x","base":""}`, true); code != 400 {
		t.Fatalf("bad slug %d", code)
	}
	if code, _ = f.do(t, "PUT", "/api/pages/x", `nope`, true); code != 400 {
		t.Fatalf("bad body %d", code)
	}

	code, b = f.do(t, "POST", "/api/preview", `{"slug":"compost","source":"# Hi\n\n[[Tomato]] [[Pond]] #wet"}`, false)
	if code != 200 || !strings.Contains(b, `href=\"#/page/plants/tomatoes\"`) || !strings.Contains(b, `"missing":["Pond"]`) || !strings.Contains(b, `"tags":["wet"]`) {
		t.Fatalf("preview %d %s", code, b)
	}

	ro := setup(t, Options{ReadOnly: true})
	if code, b := ro.do(t, "PUT", "/api/pages/compost", body, true); code != 403 || !strings.Contains(b, "read-only") {
		t.Fatalf("read-only %d %s", code, b)
	}
}

func TestToken(t *testing.T) {
	f := setup(t, Options{Token: "s3cret"})
	if code, _ := f.do(t, "GET", "/api/pages", "", false); code != 401 {
		t.Fatalf("no token: %d", code)
	}
	if code, _ := f.do(t, "GET", "/api/pages?token=s3cret", "", false); code != 200 {
		t.Fatalf("query token: %d", code)
	}
	req, _ := http.NewRequest("GET", f.srv.URL+"/api/meta", nil)
	req.Header.Set("Authorization", "Bearer s3cret")
	resp, err := http.DefaultClient.Do(req)
	if err != nil || resp.StatusCode != 200 {
		t.Fatalf("bearer %v", err)
	}
	_ = resp.Body.Close()
	if code, _ := f.do(t, "GET", "/healthz", "", false); code != 200 {
		t.Fatal("healthz behind the token")
	}
}

func TestStream(t *testing.T) {
	f := setup(t, Options{})
	resp, err := http.Get(f.srv.URL + "/api/stream")
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	if resp.Header.Get("Content-Type") != "text/event-stream" || resp.Header.Get("Content-Security-Policy") == "" {
		t.Fatal(resp.Header)
	}
	lines := bufio.NewScanner(resp.Body)
	for lines.Scan() {
		if lines.Text() == "event: hello" {
			break
		}
	}
	if err := os.WriteFile(filepath.Join(f.dir, "pond.md"), []byte("# Pond\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := f.w.Scan(); err != nil {
		t.Fatal(err)
	}
	for lines.Scan() {
		if strings.HasPrefix(lines.Text(), "data:") && strings.Contains(lines.Text(), `"slugs":["pond"]`) {
			return
		}
	}
	t.Fatal("no change event")
}
