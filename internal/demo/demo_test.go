package demo

import (
	"testing"
	"time"

	"github.com/betulaydurmuss/inkwell/internal/wiki"
)

func TestGarden(t *testing.T) {
	dir := t.TempDir()
	now := time.Date(2026, 12, 1, 12, 0, 0, 0, time.UTC)
	if err := Unpack(dir, now); err != nil {
		t.Fatal(err)
	}
	w, err := wiki.Open(dir, nil)
	if err != nil {
		t.Fatal(err)
	}
	if n := len(w.Pages()); n != Pages() || n != 17 {
		t.Fatalf("%d pages, %d embedded", n, Pages())
	}
	if w.Home() != "index" {
		t.Errorf("home %q", w.Home())
	}
	wanted := w.Wanted()
	if len(wanted) != 2 || wanted[0].Slug != "rain-barrel" || len(wanted[0].From) != 3 || wanted[1].Slug != "greenhouse" {
		t.Errorf("wanted %+v", wanted)
	}
	if o := w.Orphans(); len(o) != 1 || o[0].Slug != "old-fence-quote" {
		t.Errorf("orphans %+v", o)
	}
	if b := w.Backlinks("plants/tomatoes"); len(b) < 6 {
		t.Errorf("tomatoes has %d backlinks", len(b))
	}
	if m, _ := w.Page("2026-11 Meeting"); m == nil || m.Slug != "meetings/2026-11-meeting" {
		t.Errorf("meeting %+v", m)
	}
	recent := w.Recent(0)
	for _, p := range recent {
		if p.Modified.After(now) || p.Modified.Before(now.AddDate(0, 0, -36)) {
			t.Errorf("%s modified %v", p.Slug, p.Modified)
		}
	}
	if !recent[0].Modified.After(recent[len(recent)-1].Modified) {
		t.Error("every page has the same time")
	}
}
