package main

import "testing"

func TestPageCache(t *testing.T) {
	c := pageCache{svgs: map[string][]byte{}, gens: map[string][2][]string{}}
	page := func(s string) []byte { return []byte("<svg>" + s + "</svg>") }

	letter := c.add("letter", [][]byte{page("letter")})
	first := c.add("resume", [][]byte{page("a1"), page("b")})
	second := c.add("resume", [][]byte{page("a2"), page("b")})
	if first[1] != second[1] {
		t.Errorf("unchanged page got a new URL: %s, %s", first[1], second[1])
	}
	third := c.add("resume", [][]byte{page("a3"), page("b")})

	has := func(url string) bool {
		_, ok := c.get(url[len("/api/pages/") : len(url)-len(".svg")])
		return ok
	}
	if has(first[0]) {
		t.Error("page from three renders ago still cached")
	}
	for _, url := range []string{second[0], third[0], third[1], letter[0]} {
		if !has(url) {
			t.Errorf("%s evicted while it may still be shown", url)
		}
	}
}
