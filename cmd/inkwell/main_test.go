package main

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/betulaydurmuss/inkwell/internal/demo"
)

func call(args ...string) (int, string, string) {
	var out, errb bytes.Buffer
	code := run(args, &out, &errb)
	return code, out.String(), errb.String()
}

func garden(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	if err := demo.Unpack(dir, time.Now()); err != nil {
		t.Fatal(err)
	}
	return dir
}

func TestUsage(t *testing.T) {
	if code, _, stderr := call(); code != 2 || !strings.Contains(stderr, "export") {
		t.Fatalf("%d %s", code, stderr)
	}
	if code, _, _ := call("plant"); code != 2 {
		t.Fatal("unknown command")
	}
	if code, out, _ := call("version"); code != 0 || out != "inkwell dev\n" {
		t.Fatalf("%q", out)
	}
	if code, _, _ := call("serve", "-demo", "somewhere"); code != 2 {
		t.Fatal("demo with a directory")
	}
}

func TestCheck(t *testing.T) {
	dir := garden(t)
	code, out, _ := call("check", dir)
	if code != 1 || !strings.Contains(out, "17 pages") || !strings.Contains(out, "rain-barrel") || !strings.Contains(out, "old-fence-quote") {
		t.Fatalf("%d\n%s", code, out)
	}
	clean := t.TempDir()
	_ = os.WriteFile(filepath.Join(clean, "a.md"), []byte("# A\n\n[[B]]\n"), 0o600)
	_ = os.WriteFile(filepath.Join(clean, "b.md"), []byte("# B\n\n[[A]]\n"), 0o600)
	_ = os.WriteFile(filepath.Join(clean, "c.md"), []byte("# C\n"), 0o600)
	if code, out, _ := call("check", clean); code != 0 || !strings.Contains(out, "every link leads somewhere") {
		t.Fatalf("%d\n%s", code, out)
	}
	if code, _, _ := call("check", "-strict", clean); code != 1 {
		t.Fatal("strict passed with an orphan")
	}
	if code, _, stderr := call("check", filepath.Join(clean, "nope")); code != 1 || stderr == "" {
		t.Fatal("missing directory")
	}
}

func TestExport(t *testing.T) {
	dir := garden(t)
	out := filepath.Join(t.TempDir(), "site")
	code, stdout, stderr := call("export", "-out", out, dir)
	if code != 0 || !strings.Contains(stdout, "wrote 17 pages") {
		t.Fatalf("%d %s %s", code, stdout, stderr)
	}
	b, err := os.ReadFile(filepath.Join(out, "plants", "tomatoes.html"))
	if err != nil {
		t.Fatal(err)
	}
	s := string(b)
	for _, want := range []string{`<link rel="stylesheet" href="../style.css">`, `href="../compost.html"`, `href="../pests/aphids.html"`, `href="../tags/howto.html"`, "Linked from", "Linden Street Garden"} {
		if !strings.Contains(s, want) {
			t.Errorf("missing %q", want)
		}
	}
	for _, f := range []string{"index.html", "pages.html", "tags/vegetables.html", "style.css"} {
		if _, err := os.Stat(filepath.Join(out, filepath.FromSlash(f))); err != nil {
			t.Error(err)
		}
	}
	idx, _ := os.ReadFile(filepath.Join(out, "pages.html"))
	if !strings.Contains(string(idx), `href="plants/tomatoes.html"`) {
		t.Error("page list not relinked")
	}
	if code, _, stderr := call("export", "-out", filepath.Join(dir, "site"), dir); code != 1 || !strings.Contains(stderr, "inside the wiki") {
		t.Fatalf("%d %s", code, stderr)
	}
}

func TestListen(t *testing.T) {
	for _, ok := range []string{"127.0.0.1:1", "localhost:1", "[::1]:1"} {
		if err := checkListen(ok, false); err != nil {
			t.Errorf("%s: %v", ok, err)
		}
	}
	for _, bad := range []string{"0.0.0.0:1", ":1", "x"} {
		if err := checkListen(bad, false); err == nil {
			t.Errorf("%s allowed", bad)
		}
	}
	if code, _, stderr := call("serve", "-addr", "0.0.0.0:0", "-listen-any"); code != 1 || !strings.Contains(stderr, "needs -token") {
		t.Fatalf("%d %s", code, stderr)
	}
	if code, _, stderr := call("serve", "-addr", "0.0.0.0:0"); code != 1 || !strings.Contains(stderr, "refusing") {
		t.Fatalf("%d %s", code, stderr)
	}
	if code, _, stderr := call("serve", "-watch", "1ms"); code != 1 || !strings.Contains(stderr, "-watch") {
		t.Fatalf("%d %s", code, stderr)
	}
	if got := panelURL("127.0.0.1:8751", "t"); got != "http://127.0.0.1:8751/?token=t" {
		t.Fatal(got)
	}
}
