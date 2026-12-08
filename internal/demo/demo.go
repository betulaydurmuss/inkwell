// Package demo is the notebook behind `inkwell serve -demo`: seventeen
// pages of a small community garden, linked to each other, with two pages
// that are wanted but not written and one that nothing links to.
package demo

import (
	"embed"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"time"
)

//go:embed garden
var garden embed.FS

// Unpack writes the garden into dir, giving each page a modification time
// in the five weeks before now so the recent changes look lived in.
func Unpack(dir string, now time.Time) error {
	i := 0
	return fs.WalkDir(garden, "garden", func(p string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}
		b, err := garden.ReadFile(p)
		if err != nil {
			return err
		}
		rel := path.Clean(p[len("garden/"):])
		out := filepath.Join(dir, filepath.FromSlash(rel))
		if err := os.MkdirAll(filepath.Dir(out), 0o750); err != nil {
			return err
		}
		if err := os.WriteFile(out, b, 0o600); err != nil {
			return err
		}
		i++
		// Spread the pages over the weeks, a few hours apart, the newest last.
		at := now.Add(-time.Duration((i*53)%(35*24)) * time.Hour)
		return os.Chtimes(out, at, at)
	})
}

// Pages is the number of pages in the garden.
func Pages() int {
	n := 0
	_ = fs.WalkDir(garden, "garden", func(_ string, d fs.DirEntry, _ error) error {
		if d != nil && !d.IsDir() {
			n++
		}
		return nil
	})
	return n
}
