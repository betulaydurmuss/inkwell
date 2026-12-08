package wiki

import (
	"strings"
)

// Meta is what a page may say about itself in front matter:
//
//	---
//	title: Tomatoes
//	tags: [vegetables, summer]
//	aliases: Tomato, Love apple
//	---
type Meta struct {
	Title   string   `json:"title,omitempty"`
	Tags    []string `json:"tags,omitempty"`
	Aliases []string `json:"aliases,omitempty"`
}

// SplitFront separates front matter from the body. It returns the body
// unchanged when there is none or it is not closed.
func SplitFront(src string) (Meta, string) {
	var m Meta
	s := strings.ReplaceAll(src, "\r\n", "\n")
	if !strings.HasPrefix(s, "---\n") {
		return m, src
	}
	end := strings.Index(s[4:], "\n---")
	if end < 0 {
		return m, src
	}
	head := s[4 : 4+end]
	rest := s[4+end+4:]
	if nl := strings.IndexByte(rest, '\n'); nl >= 0 && strings.TrimSpace(rest[:nl]) == "" {
		rest = rest[nl+1:]
	} else if strings.TrimSpace(rest) == "" {
		rest = ""
	} else {
		return m, src
	}
	var key string
	for _, line := range strings.Split(head, "\n") {
		t := strings.TrimSpace(line)
		if t == "" || strings.HasPrefix(t, "#") {
			continue
		}
		if strings.HasPrefix(t, "- ") && key != "" {
			m.add(key, []string{unquote(strings.TrimSpace(t[2:]))})
			continue
		}
		k, v, ok := strings.Cut(t, ":")
		if !ok {
			continue
		}
		key = strings.ToLower(strings.TrimSpace(k))
		v = strings.TrimSpace(v)
		if key == "title" {
			m.Title = unquote(v)
			continue
		}
		m.add(key, list(v))
	}
	return m, rest
}

func (m *Meta) add(key string, vs []string) {
	switch key {
	case "tags", "tag":
		for _, v := range vs {
			if v = strings.ToLower(strings.TrimPrefix(v, "#")); v != "" {
				m.Tags = append(m.Tags, v)
			}
		}
	case "aliases", "alias":
		for _, v := range vs {
			if v != "" {
				m.Aliases = append(m.Aliases, v)
			}
		}
	}
}

// list reads "a, b", "[a, b]" or a single value.
func list(v string) []string {
	v = strings.TrimSuffix(strings.TrimPrefix(v, "["), "]")
	var out []string
	for _, p := range strings.Split(v, ",") {
		if p = unquote(strings.TrimSpace(p)); p != "" {
			out = append(out, p)
		}
	}
	return out
}

func unquote(s string) string {
	if len(s) >= 2 && (s[0] == '"' && s[len(s)-1] == '"' || s[0] == '\'' && s[len(s)-1] == '\'') {
		return s[1 : len(s)-1]
	}
	return s
}
