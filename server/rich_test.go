package main

import (
	"os"
	"path/filepath"
	"regexp"
	"testing"
)

// The inline markup is parsed in three places: here, the editor
// (web/src/rich.ts) and every template (`rich-pattern`). A pattern changed in
// one place only would make the preview, the exports and the editor disagree.
func TestRichPatternCopiesMatch(t *testing.T) {
	want := richPattern.String()
	copies := map[string]*regexp.Regexp{"../web/src/rich.ts": regexp.MustCompile(`(?m)^const RICH = /(.+)/g;?$`)}
	templates, err := filepath.Glob("../template/*.typ")
	if err != nil || len(templates) == 0 {
		t.Fatalf("no templates: %v", err)
	}
	for _, p := range templates {
		copies[p] = regexp.MustCompile(`(?m)^#let rich-pattern = regex\("(.+)"\)$`)
	}
	for p, find := range copies {
		b, err := os.ReadFile(p)
		if err != nil {
			t.Fatal(err)
		}
		m := find.FindSubmatch(b)
		if m == nil {
			t.Errorf("%s: no copy of the rich-text pattern found", p)
		} else if string(m[1]) != want {
			t.Errorf("%s: pattern\n  %s\nwant (server/rich.go)\n  %s", p, m[1], want)
		}
	}
}
