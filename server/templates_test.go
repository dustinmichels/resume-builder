package main

import (
	"context"
	"encoding/json"
	"os/exec"
	"strings"
	"testing"
)

func TestTemplateFile(t *testing.T) {
	s := &server{templatePath: "../template/resume.typ"}
	for id, want := range map[string][2]string{
		"":             {"../template/resume.typ", "../template/cover-letter.typ"},
		"classic-bike": {"../template/resume.typ", "../template/cover-letter.typ"},
	} {
		if got, err := s.templateFile(id); err != nil || got != want[0] {
			t.Errorf("templateFile(%q) = %q, %v; want %q", id, got, err, want[0])
		}
		if got, err := s.letterTemplateFile(id); err != nil || got != want[1] {
			t.Errorf("letterTemplateFile(%q) = %q, %v; want %q", id, got, err, want[1])
		}
	}
	if _, err := s.templateFile("x"); err == nil || err.Error() != `unknown template "x"` {
		t.Errorf("templateFile(x) error = %v", err)
	}
}

// letterDoc is a letter request for a resume on the given template, its
// contacts ones the letterhead may repeat.
func letterDoc(template string) string {
	return `{"basics": {"name": "Ada Lovelace", "headline": [], "contacts": [{"text": "ada@example.com", "url": "mailto:ada@example.com"}]},
		"style": {"accent": "#7a1a4a", "font": "Quicksand", "fontSize": 9, "margin": 0.5, "template": "` + template + `"},
		"letter": ` + testLetter + `}`
}

// A letter renders with its resume's template's letter template: Classic's
// letterhead leaves out the resume's contacts.
func TestLetterTemplate(t *testing.T) {
	l := newLibrary(t)
	var text struct{ Text string }
	decodeInto(t, l.call(t, "POST", "/api/letter/preview", letterDoc(""), 200), &text)
	if !strings.Contains(text.Text, "I would love to work at Acme.") || strings.Contains(text.Text, "ada@example.com") {
		t.Errorf("letter text:\n%s", text.Text)
	}
	var got struct{ Error string }
	decodeInto(t, l.call(t, "POST", "/api/letter/pdf", letterDoc("x"), 400), &got)
	if got.Error != `unknown template "x"` {
		t.Fatalf("error = %q", got.Error)
	}
}

func TestPreviewUnknownTemplate(t *testing.T) {
	doc := strings.Replace(exportDoc, `"style": {`, `"style": {"template": "x", `, 1)
	var got struct{ Error string }
	decodeInto(t, newLibrary(t).call(t, "POST", "/api/preview", doc, 400), &got)
	if got.Error != `unknown template "x"` {
		t.Fatalf("error = %q", got.Error)
	}
}

func TestListTemplates(t *testing.T) {
	var list []TemplateInfo
	decodeInto(t, newLibrary(t).call(t, "GET", "/api/templates", "", 200), &list)
	if len(list) < 2 || list[0].ID != "" || list[1].ID != "classic-bike" {
		t.Fatalf("templates = %+v", list)
	}
	if classic := list[0]; classic.Name != "Classic" || len(classic.Icons) != 0 || strings.Join(classic.Features, ",") != "markers,uppercaseTitles" {
		t.Errorf("classic = %+v", classic)
	}
}

func TestGalleryPreviews(t *testing.T) {
	l := newLibrary(t)
	var list []TemplateInfo
	decodeInto(t, l.call(t, "GET", "/api/templates", "", 200), &list)
	for _, tpl := range list {
		for _, preset := range tpl.Presets {
			t.Run(preset.Name, func(t *testing.T) {
				var doc map[string]json.RawMessage
				if err := json.Unmarshal([]byte(exportDoc), &doc); err != nil {
					t.Fatal(err)
				}
				doc["style"] = preset.Style
				raw, err := json.Marshal(doc)
				if err != nil {
					t.Fatal(err)
				}
				var got struct{ Text string }
				decodeInto(t, l.call(t, "POST", "/api/preview", string(raw), 200), &got)
				for _, want := range []string{"ada@example.com", "Built snake_case tools", "Languages", "site"} {
					if !strings.Contains(got.Text, want) {
						t.Errorf("missing %q in %s", want, got.Text)
					}
				}
			})
		}
	}
}

// The fonts in template/fonts render as if installed, in the PDF and the
// click-to-edit map alike.
func TestBundledFonts(t *testing.T) {
	doc := strings.Replace(exportDoc, `"font": "Helvetica"`, `"font": "Quicksand"`, 1)
	out, err := renderResume(context.Background(), "../template/resume.typ", []byte(doc), true)
	if err != nil {
		t.Fatal(err)
	}
	defer out.Close()
	for _, w := range out.Warnings {
		if strings.Contains(w, "unknown font") {
			t.Errorf("warning: %s", w)
		}
	}
	fonts, err := exec.Command("pdffonts", out.PDFPath).Output()
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"Quicksand"} {
		if !strings.Contains(string(fonts), want) {
			t.Errorf("PDF fonts lack %s:\n%s", want, fonts)
		}
	}
	if len(out.Fields) == 0 {
		t.Error("no click-to-edit fields")
	}
}
