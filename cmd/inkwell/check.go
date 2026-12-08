package main

import (
	"fmt"
	"io"
	"strings"

	"github.com/betulaydurmuss/inkwell/internal/wiki"
)

func init() {
	register(command{"check", "list links to missing pages and pages nothing links to", checkCmd})
}

func checkCmd(args []string, stdout, stderr io.Writer) error {
	fs := newFlags("check", stderr, "[dir]")
	strict := fs.Bool("strict", false, "fail on orphaned pages as well as missing ones")
	if err := fs.Parse(args); err != nil {
		return err
	}
	if fs.NArg() > 1 {
		fs.Usage()
		return errUsage
	}
	dir := "."
	if fs.NArg() == 1 {
		dir = fs.Arg(0)
	}
	w, err := wiki.Open(dir, nil)
	if err != nil {
		return err
	}
	pages := w.Pages()
	wanted, orphans := w.Wanted(), w.Orphans()
	links := 0
	for _, p := range pages {
		for _, l := range p.Links {
			if l.Kind == "wiki" {
				links++
			}
		}
	}
	fmt.Fprintf(stdout, "%d pages, %d wiki links, %d tags\n", len(pages), links, len(w.Tags()))
	if len(wanted) > 0 {
		fmt.Fprintf(stdout, "\nmissing pages (%d):\n", len(wanted))
		for _, m := range wanted {
			fmt.Fprintf(stdout, "  %-28s linked from %s\n", m.Slug, strings.Join(m.From, ", "))
		}
	}
	if len(orphans) > 0 {
		fmt.Fprintf(stdout, "\npages nothing links to (%d):\n", len(orphans))
		for _, p := range orphans {
			fmt.Fprintf(stdout, "  %-28s %s\n", p.Slug, p.Path)
		}
	}
	if len(wanted) > 0 || *strict && len(orphans) > 0 {
		return errFailed
	}
	fmt.Fprintln(stdout, "\nevery link leads somewhere")
	return nil
}
