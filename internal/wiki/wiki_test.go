package wiki

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func write(t *testing.T, dir, rel, src string) {
	t.Helper()
	p := filepath.Join(dir, filepath.FromSlash(rel))
	if err := os.MkdirAll(filepath.Dir(p), 0o750); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(p, []byte(src), 0o600); err != nil {
		t.Fatal(err)
	}
}

func garden(t *testing.T) (*Wiki, string) {
	t.Helper()
	dir := t.TempDir()
	write(t, dir, "index.md", "# Garden\n\nStart with [[Tomatoes]] and the [[Compost|heap]]. Someday a [[Greenhouse]].\n")
	write(t, dir, "plants/tomatoes.md", "---\ntitle: Tomatoes\ntags: [vegetables, summer]\naliases:\n  - Tomato\n---\n# Growing tomatoes\n\nThey like [[compost]] and sun. #summer #howto\n\n## Pests\n\nWatch for [[Aphids]] and [[Greenhouse]].\n")
	write(t, dir, "Compost.md", "# Compost\n\nFeeds the [[tomato]] bed, see [[Tomatoes#Pests]]. A link to [[Compost]] itself.\n")
	write(t, dir, "notes/old-fence.md", "Quote for a new fence: 400.\n")
	write(t, dir, ".hidden/secret.md", "# Secret\n")
	write(t, dir, "readme.txt", "not a page")
	w, err := Open(dir, nil)
	if err != nil {
		t.Fatal(err)
	}
	return w, dir
}

func TestPagesAndTitles(t *testing.T) {
	w, _ := garden(t)
	ps := w.Pages()
	var got []string
	for _, p := range ps {
		got = append(got, p.Slug+"="+p.Title)
	}
	want := "compost=Compost index=Garden notes/old-fence=Old fence plants/tomatoes=Tomatoes"
	if strings.Join(got, " ") != want {
		t.Fatalf("pages %v", got)
	}
	tom, ok := w.Page("plants/tomatoes")
	if !ok || strings.Join(tom.Tags, ",") != "vegetables,summer,howto" || tom.Aliases[0] != "Tomato" || len(tom.Headings) != 2 {
		t.Fatalf("tomatoes %+v", tom)
	}
	for _, name := range []string{"Tomato", "tomatoes", "TOMATOES"} {
		if p, ok := w.Page(name); !ok || p.Slug != "plants/tomatoes" {
			t.Errorf("%q did not find tomatoes", name)
		}
	}
	if _, ok := w.Page("secret"); ok {
		t.Error("hidden folder read")
	}
	if w.Home() != "index" {
		t.Errorf("home %q", w.Home())
	}
}

func TestLinks(t *testing.T) {
	w, _ := garden(t)
	back := w.Backlinks("plants/tomatoes")
	if len(back) != 2 || back[0].Title != "Compost" || back[1].Title != "Garden" {
		t.Fatalf("backlinks %+v", back)
	}
	if !strings.Contains(back[0].Context, "Feeds the tomato bed") {
		t.Errorf("context %q", back[0].Context)
	}
	if b := w.Backlinks("compost"); len(b) != 2 {
		t.Errorf("compost backlinks %+v (itself must not count)", b)
	}
	c, _ := w.Page("compost")
	if !strings.Contains(c.HTML, `href="#/page/plants/tomatoes?h=pests"`) || !strings.Contains(c.HTML, `class="wikilink" href="#/page/plants/tomatoes"`) {
		t.Errorf("compost html %s", c.HTML)
	}
	wanted := w.Wanted()
	if len(wanted) != 2 || wanted[0].Slug != "greenhouse" || len(wanted[0].From) != 2 || wanted[1].Slug != "aphids" {
		t.Fatalf("wanted %+v", wanted)
	}
	idx, _ := w.Page("index")
	if !strings.Contains(idx.HTML, `class="wikilink missing" href="#/page/greenhouse"`) {
		t.Errorf("missing link %s", idx.HTML)
	}
	orphans := w.Orphans()
	if len(orphans) != 1 || orphans[0].Slug != "notes/old-fence" {
		t.Fatalf("orphans %+v", orphans)
	}
	edges := w.Edges()
	if len(edges) != 4 {
		t.Fatalf("edges %+v", edges)
	}
	tags := w.Tags()
	if len(tags) != 3 || tags[1].Name != "summer" || tags[1].Pages[0] != "plants/tomatoes" {
		t.Fatalf("tags %+v", tags)
	}
}

func TestSaveAndConflicts(t *testing.T) {
	w, dir := garden(t)
	changes, stop := w.Subscribe()
	defer stop()
	c, _ := w.Page("compost")
	p, err := w.Save("compost", "# Compost\n\nNow links to [[Greenhouse]].", c.Hash)
	if err != nil {
		t.Fatal(err)
	}
	if p.Hash == c.Hash || !strings.HasSuffix(p.Source, "\n") {
		t.Fatalf("saved %+v", p)
	}
	b, _ := os.ReadFile(filepath.Join(dir, "Compost.md"))
	if !strings.Contains(string(b), "Greenhouse") {
		t.Fatal("file not written to its own path")
	}
	select {
	case ch := <-changes:
		if len(ch.Slugs) != 1 || ch.Slugs[0] != "compost" {
			t.Errorf("change %+v", ch)
		}
	case <-time.After(time.Second):
		t.Fatal("no change published")
	}
	if len(w.Backlinks("plants/tomatoes")) != 1 {
		t.Error("backlinks not rebuilt")
	}
	if _, err := w.Save("compost", "stale", c.Hash); !errors.Is(err, ErrConflict) {
		t.Errorf("stale save: %v", err)
	}
	// A new page, then the same name again.
	if _, err := w.Save("greenhouse", "# Greenhouse\n", ""); err != nil {
		t.Fatal(err)
	}
	if len(w.Wanted()) != 1 {
		t.Errorf("greenhouse still wanted: %+v", w.Wanted())
	}
	if _, err := w.Save("greenhouse", "# Again\n", ""); !errors.Is(err, ErrConflict) {
		t.Errorf("create over existing: %v", err)
	}
	if _, err := w.Save("brand/new", "x", "somehash"); !errors.Is(err, ErrConflict) {
		t.Errorf("base for a missing page: %v", err)
	}
	for _, bad := range []string{"", "../escape", "a//b", "a/./b", "sp ace", "dot.md"} {
		if _, err := w.Save(bad, "x", ""); !errors.Is(err, ErrBadSlug) {
			t.Errorf("%q: %v", bad, err)
		}
	}
	if _, err := w.Save("big", strings.Repeat("x", MaxPage+1), ""); !errors.Is(err, ErrTooLarge) {
		t.Errorf("large: %v", err)
	}
}

func TestScanPicksUpEdits(t *testing.T) {
	w, dir := garden(t)
	if changed, _ := w.Scan(); len(changed) != 0 {
		t.Fatalf("nothing changed but %v", changed)
	}
	v := w.Version()
	write(t, dir, "aphids.md", "# Aphids\n\nGreen flies on [[Tomatoes]].\n")
	_ = os.Remove(filepath.Join(dir, "notes", "old-fence.md"))
	changed, err := w.Scan()
	if err != nil {
		t.Fatal(err)
	}
	if strings.Join(changed, ",") != "aphids,notes/old-fence" || w.Version() != v+1 {
		t.Fatalf("changed %v, version %d", changed, w.Version())
	}
	if len(w.Wanted()) != 1 || len(w.Backlinks("plants/tomatoes")) != 3 {
		t.Fatalf("wanted %+v", w.Wanted())
	}
	done := make(chan struct{})
	go w.Watch(done, 10*time.Millisecond)
	ch, stop := w.Subscribe()
	defer stop()
	write(t, dir, "late.md", "late")
	select {
	case c := <-ch:
		if c.Slugs[0] != "late" {
			t.Errorf("%+v", c)
		}
	case <-time.After(3 * time.Second):
		t.Fatal("watch missed a new file")
	}
	close(done)
}

func TestPreview(t *testing.T) {
	w, _ := garden(t)
	d := w.Preview("compost", "---\ntitle: x\n---\n[[Tomato]] [[Nowhere]] [[#Top]]")
	if !strings.Contains(d.HTML, `href="#/page/plants/tomatoes"`) || !strings.Contains(d.HTML, `missing" href="#/page/nowhere"`) || !strings.Contains(d.HTML, `href="#/page/compost?h=top"`) {
		t.Fatalf("%s", d.HTML)
	}
}

func TestSlugs(t *testing.T) {
	cases := map[string]string{"Notes/Old Fence.md": "notes/old-fence", "Ünï.md": "ünï", "/x//y/": "x/y"}
	for in, want := range cases {
		if got := SlugOf(in); got != want {
			t.Errorf("SlugOf(%q) = %q", in, got)
		}
	}
	if _, err := Open(filepath.Join(t.TempDir(), "missing"), nil); err == nil {
		t.Error("missing dir opened")
	}
}

func TestFrontMatter(t *testing.T) {
	m, body := SplitFront("---\ntitle: \"Quoted: title\"\ntags: a, #B\nalias: one\n# comment\nother: ignored\n---\nbody\n")
	if m.Title != "Quoted: title" || strings.Join(m.Tags, ",") != "a,b" || m.Aliases[0] != "one" || body != "body\n" {
		t.Fatalf("%+v %q", m, body)
	}
	for _, src := range []string{"---\nno end\n", "body only", "---\ntitle: x\n---trailing\n"} {
		if _, b := SplitFront(src); b != src {
			t.Errorf("%q changed to %q", src, b)
		}
	}
	if _, b := SplitFront("---\ntitle: x\n---"); b != "" {
		t.Errorf("front matter only: %q", b)
	}
}

func TestSearch(t *testing.T) {
	w, _ := garden(t)
	rs := w.Search("tomat", 10)
	if len(rs) < 2 || rs[0].Slug != "plants/tomatoes" {
		t.Fatalf("%+v", rs)
	}
	rs = w.Search("compost tomato", 10)
	if len(rs) != 2 || rs[1].Slug != "compost" {
		t.Fatalf("both words: %+v", rs)
	}
	var hits []string
	for _, p := range rs[0].Snippet {
		if p.Hit {
			hits = append(hits, p.Text)
		}
	}
	if len(hits) == 0 {
		t.Fatalf("no marked words: %+v", rs[0].Snippet)
	}
	if rs := w.Search("fence 400", 10); len(rs) != 1 {
		t.Fatalf("%+v", rs)
	}
	if rs := w.Search("  ", 10); len(rs) != 0 {
		t.Fatal("empty query matched")
	}
	if rs := w.Search("zebra", 10); len(rs) != 0 {
		t.Fatal("zebra matched")
	}
	long := strings.Repeat("filler words here ", 40) + "needle " + strings.Repeat("more filler ", 40)
	sn := snippet(long, []string{"needle"})
	if sn[0].Text != "… " || sn[len(sn)-1].Text != " …" {
		t.Fatalf("snippet ends %+v", sn)
	}
}
