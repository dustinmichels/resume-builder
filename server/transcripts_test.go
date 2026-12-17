package main

import (
	"os"
	"path/filepath"
	"testing"
)

func TestTranscripts(t *testing.T) {
	l := newLibrary(t)
	dir := l.choose(t)
	const pdf = "%PDF-1.4 test"
	add := func(name string) string {
		t.Helper()
		var got struct{ ID string }
		decodeInto(t, l.call(t, "POST", "/api/transcripts?name="+name, pdf, 200), &got)
		return got.ID
	}

	if id := add("GU_Transcript.pdf"); id != "GU_Transcript" {
		t.Fatalf("added %q", id)
	}
	if id := add("GU_Transcript.pdf"); id != "GU_Transcript 2" {
		t.Fatalf("second copy named %q, want a unique name", id)
	}
	// A name can't climb out of the transcripts folder.
	if id := add("..%2F..%2Fevil.pdf"); id != "evil" {
		t.Fatalf("path-like name saved as %q", id)
	}
	l.call(t, "POST", "/api/transcripts?name=x.pdf", "not a pdf", 400)
	l.call(t, "GET", "/api/transcripts/..%2Fprofile", "", 400)

	if got := string(l.call(t, "GET", "/api/transcripts/GU_Transcript", "", 200)); got != pdf {
		t.Fatalf("served %q", got)
	}
	var list []summary
	decodeInto(t, l.call(t, "GET", "/api/transcripts", "", 200), &list)
	if len(list) != 3 {
		t.Fatalf("listed %+v", list)
	}
	// Transcripts are not resumes.
	if ids := l.ids(t); len(ids) != 1 {
		t.Fatalf("resumes %q", ids)
	}

	l.call(t, "DELETE", "/api/transcripts/GU_Transcript", "", 204)
	l.call(t, "GET", "/api/transcripts/GU_Transcript", "", 404)
	if m, _ := filepath.Glob(filepath.Join(dir, trashDir, "transcripts – GU_Transcript *.pdf")); len(m) != 1 {
		t.Fatalf("trash holds %q", m)
	}
	if _, err := os.Stat(filepath.Join(dir, transcriptsDir, "GU_Transcript 2.pdf")); err != nil {
		t.Fatal(err)
	}
}
