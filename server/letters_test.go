package main

import (
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

const testLetter = `{"title":"Cover letter","header":["Somerville, MA"],"greeting":"Dear Acme,",
"blocks":[{"id":"b1","kind":"paragraph","text":"I would love to work at **Acme**."},{"id":"b2","kind":"bullets","items":["One","Two"]}],
"closing":"Sincerely,","style":{"font":"Libertinus Serif","fontSize":12}}`

func TestCoverLetters(t *testing.T) {
	if _, err := exec.LookPath("typst"); err != nil {
		t.Skip("typst not installed")
	}
	l := newLibrary(t)
	dir := l.choose(t)
	ldir := filepath.Join(dir, "Resume", lettersDir)
	create := func(body string) string {
		t.Helper()
		var got struct{ ID string }
		decodeInto(t, l.call(t, "POST", "/api/resumes/Resume/letters", body, 201), &got)
		return got.ID
	}
	sync := func() []string {
		t.Helper()
		var res syncResult
		decodeInto(t, l.call(t, "POST", "/api/resumes/Resume/sync", "", 200), &res)
		if len(res.Failed) > 0 {
			t.Fatalf("sync failed: %+v", res.Failed)
		}
		slices.Sort(res.Written)
		return res.Written
	}
	exists := func(p string) bool { _, err := os.Stat(p); return err == nil }

	if id := create(`{"name":"Acme","letter":` + testLetter + `}`); id != "Acme" {
		t.Fatalf("created %q", id)
	}
	if id := create(`{"name":"Acme","letter":` + testLetter + `}`); id != "Acme 2" {
		t.Fatalf("second letter named %q, want a unique name", id)
	}
	l.call(t, "POST", "/api/resumes/Resume/letters", `{"name":"Bad","letter":{"title":"x"}}`, 400)

	// Each letter gets Word and PDF copies; its PDF shows the
	// resume's name, so editing the resume redraws it.
	want := []string{
		"cover-letters/out/Acme 2.docx", "cover-letters/out/Acme 2.pdf",
		"cover-letters/out/Acme.docx", "cover-letters/out/Acme.pdf",
		"out/resume.docx", "out/resume.pdf", "resume.md",
	}
	if got := sync(); !slices.Equal(got, want) {
		t.Fatalf("first sync wrote %q, want %q", got, want)
	}
	if md, _ := os.ReadFile(filepath.Join(ldir, "Acme.md")); !strings.Contains(string(md), "I would love to work at **Acme**.") {
		t.Fatalf("letter markdown:\n%s", md)
	}
	l.call(t, "PUT", "/api/resumes/Resume", exportDoc, 204)
	if got := sync(); !slices.Contains(got, "cover-letters/out/Acme.pdf") {
		t.Fatalf("sync after a resume edit wrote %q, without the letter PDFs", got)
	}

	// Renaming carries the copies along; a taken name is refused.
	l.call(t, "PATCH", "/api/resumes/Resume/letters/Acme", `{"name":"Acme 2"}`, 409)
	l.call(t, "PATCH", "/api/resumes/Resume/letters/Acme", `{"name":"Acme Planner"}`, 200)
	odir := filepath.Join(ldir, exportsDir)
	for _, p := range []string{filepath.Join(ldir, "X.md"), filepath.Join(odir, "X.docx"), filepath.Join(odir, "X.pdf")} {
		if !exists(strings.Replace(p, "X", "Acme Planner", 1)) || exists(strings.Replace(p, "X", "Acme", 1)) {
			t.Fatalf("%s not renamed with its letter", p)
		}
	}

	// A copy of the resume gets its letters.
	copied := l.create(t, map[string]string{"name": "Copy", "from": "Resume"})
	l.call(t, "GET", "/api/resumes/"+copied+"/letters/Acme%20Planner", "", 200)

	// Deleting moves the letter to the trash and its copies away; a save
	// still pending for it in the editor can't bring it back.
	l.call(t, "DELETE", "/api/resumes/Resume/letters/Acme%20Planner", "", 204)
	if exists(filepath.Join(odir, "Acme Planner.pdf")) || exists(filepath.Join(ldir, "Acme Planner.md")) || exists(filepath.Join(odir, "Acme Planner.docx")) {
		t.Fatal("exports survived deleting their letter")
	}
	trashed, _ := filepath.Glob(filepath.Join(dir, trashDir, "Resume – Acme Planner *.md"))
	if len(trashed) != 1 {
		t.Fatalf("trash holds %q", trashed)
	}
	l.call(t, "PUT", "/api/resumes/Resume/letters/Acme%20Planner", testLetter, 404)
	l.call(t, "GET", "/api/resumes/Resume/letters/..%2Fresume", "", 400)
}

func TestLetterFileRoundTrip(t *testing.T) {
	in := Letter{
		Title: "Cover letter", Header: []string{"Somerville, MA", "me@example.com"}, Greeting: "Dear Acme: hi,", Closing: "",
		Style: &LetterStyle{Font: "Libertinus Serif", FontSize: 10.5},
		Blocks: []LetterBlock{
			{Kind: "paragraph", Text: "I would love to work at **Acme**.\n- not a list\n# not a heading"},
			{Kind: "paragraph", Text: ""},
			{Kind: "heading", Text: "What I bring"},
			{Kind: "bullets", Items: []string{"[site](https://x.org)", "two\n- lines", ""}},
			{Kind: "paragraph", Text: `\# literal, 1. numbered, *italic* start`},
		},
	}
	md, err := encodeLetter(in)
	if err != nil {
		t.Fatal(err)
	}
	got, err := decodeLetterFile(md)
	if err != nil {
		t.Fatalf("%v\n%s", err, md)
	}
	want := in
	want.Blocks = []LetterBlock{in.Blocks[0], in.Blocks[2], {Kind: "bullets", Items: []string{"[site](https://x.org)", "two\n- lines"}}, in.Blocks[4]}
	for i := range got.Blocks {
		got.Blocks[i].ID = ""
	}
	gj, _ := json.Marshal(got)
	wj, _ := json.Marshal(want)
	if string(gj) != string(wj) {
		t.Fatalf("round trip:\n%s\ngot  %s\nwant %s", md, gj, wj)
	}
}

func TestMigrateLetters(t *testing.T) {
	dir := t.TempDir()
	for _, p := range []string{"R/cover-letters/A.json", "R/versions/v1/cover-letters/A.json", trashDir + "/R – A.json"} {
		p = filepath.Join(dir, p)
		os.MkdirAll(filepath.Dir(p), 0o755)
		if err := os.WriteFile(p, []byte(testLetter), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	os.WriteFile(filepath.Join(dir, "R/cover-letters/A.md"), []byte("# old export"), 0o600)
	if err := migrateLetters(dir); err != nil {
		t.Fatal(err)
	}
	for _, p := range []string{"R/cover-letters/A.md", "R/versions/v1/cover-letters/A.md"} {
		l, err := readLetterFile(filepath.Join(dir, p))
		if err != nil || l.Greeting != "Dear Acme," || len(l.Blocks) != 2 || l.Blocks[1].Items[1] != "Two" {
			t.Fatalf("%s: %+v %v", p, l, err)
		}
		if _, err := os.Stat(strings.TrimSuffix(filepath.Join(dir, p), ".md") + ".json"); err == nil {
			t.Fatalf("%s: JSON left behind", p)
		}
	}
	if _, err := os.Stat(filepath.Join(dir, trashDir, "R – A.json")); err != nil {
		t.Fatal("migrated the trash")
	}
}

func readLetterFile(p string) (Letter, error) {
	raw, err := os.ReadFile(p)
	if err != nil {
		return Letter{}, err
	}
	return decodeLetterFile(raw)
}
