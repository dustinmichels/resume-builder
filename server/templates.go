package main

// Resume templates sit beside the -template file (the classic template), each
// with the cover letter template its resumes' letters use and an optional
// icon set of its own:
//
//	template/<file>.typ, <letter>.typ
//	template/icons/<set>/icons.json, *.svg
//
// Classic is built in. A local template, kept out of the repository (list its
// files in .git/info/exclude), adds itself to localTemplates from an init()
// in its own server/*.go file, with its presets and Word export.

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"strings"
)

// TemplateInfo describes a resume template to the editor.
type TemplateInfo struct {
	ID   string `json:"id"` // "" = classic
	Name string `json:"name"`
	// Features are what the template draws beyond the common schema:
	// markers | uppercaseTitles | entryIcons | legend | compactEntries |
	// entryBrackets | letterInResumeFont.
	Features []string `json:"features"`
	// Icons are the template's icon set, [] for none.
	Icons []LineIcon `json:"icons"`
	// Presets are named looks the editor's gallery offers after Classic's.
	Presets []Preset `json:"presets,omitempty"`

	file    string // beside the -template file
	letter  string // the cover letter template, beside the -template file
	iconSet string // icons/<iconSet> beside the -template file; "" for none
	// Word export in the template's layout; nil writes Classic's.
	docxResume func(context.Context, Doc) ([]byte, error)
	docxLetter func(LetterDoc) ([]byte, error)
}

// Preset is a named look: a template and every style setting, as the editor
// stores them in a document's style.
type Preset struct {
	Name        string          `json:"name"`
	Description string          `json:"description"`
	Style       json.RawMessage `json:"style"`
}

// localTemplates are the templates kept out of the repository; see above.
var localTemplates []TemplateInfo

// localTemplate returns the local template with the given id, or the zero
// TemplateInfo.
func localTemplate(id string) TemplateInfo {
	for _, t := range localTemplates {
		if t.ID == id {
			return t
		}
	}
	return TemplateInfo{}
}

// LineIcon is an icon drawn beside text; Color is a legend label's beside it.
type LineIcon struct {
	Name  string `json:"name"`
	SVG   string `json:"svg"`
	Color string `json:"color,omitempty"`
}

// templates lists the resume templates, classic first.
func (s *server) templates() []TemplateInfo {
	return append([]TemplateInfo{
		{ID: "", Name: "Classic", Features: []string{"markers", "uppercaseTitles"}, file: filepath.Base(s.templatePath), letter: "cover-letter.typ"},
		{ID: "classic-bike", Name: "Classic Bike", Features: []string{"markers", "uppercaseTitles"}, file: filepath.Base(s.templatePath), letter: "cover-letter.typ"},
		{
			ID: "folio", Name: "Folio", Features: []string{"markers", "uppercaseTitles", "letterInResumeFont"},
			file: filepath.Base(s.templatePath), letter: "cover-letter.typ",
			Presets: []Preset{{Name: "Folio", Description: "Formal serif type, centered headings and fine navy rules for research and professional practice.",
				Style: json.RawMessage(`{"template":"folio","accent":"#233e60","font":"Libertinus Serif","fontSize":11,"margin":0.75,"leader":"none","bullet":"disc","paragraphMarker":"none"}`)}},
		},
		{
			ID: "index", Name: "Index", Features: []string{"markers", "uppercaseTitles", "letterInResumeFont"},
			file: filepath.Base(s.templatePath), letter: "cover-letter.typ",
			Presets: []Preset{{Name: "Index", Description: "A teal section directory down the left for scanning technical roles and project histories.",
				Style: json.RawMessage(`{"template":"index","accent":"#08645e","font":"Source Sans 3","fontSize":10,"margin":0.55,"leader":"none","bullet":"square","paragraphMarker":"none"}`)}},
		},
		{
			ID: "studio", Name: "Studio", Features: []string{"markers", "uppercaseTitles"},
			file: filepath.Base(s.templatePath), letter: "cover-letter.typ",
			Presets: []Preset{{Name: "Studio", Description: "A lilac nameplate, rounded type and violet entry bars for creative portfolios.",
				Style: json.RawMessage(`{"template":"studio","accent":"#5b378e","font":"Quicksand","fontSize":10,"margin":0.6,"leader":"none","bullet":"disc","paragraphMarker":"none"}`)}},
		},
		{
			ID: "signal", Name: "Signal", Features: []string{"markers", "uppercaseTitles", "letterInResumeFont"},
			file: filepath.Base(s.templatePath), letter: "cover-letter.typ",
			Presets: []Preset{{Name: "Signal", Description: "A deep blue masthead and bold section rules for communications and leadership roles.",
				Style: json.RawMessage(`{"template":"signal","accent":"#16458a","font":"Source Sans 3","fontSize":10.5,"margin":0.6,"leader":"none","bullet":"square","paragraphMarker":"none"}`)}},
		},
		{
			ID: "ledger", Name: "Ledger", Features: []string{"markers", "uppercaseTitles", "letterInResumeFont"},
			file: filepath.Base(s.templatePath), letter: "cover-letter.typ",
			Presets: []Preset{{Name: "Ledger", Description: "Compact charcoal serif with slim shaded headings for detailed finance and legal histories.",
				Style: json.RawMessage(`{"template":"ledger","accent":"#35383c","font":"Libertinus Serif","fontSize":10,"margin":0.55,"leader":"dotted","bullet":"disc","paragraphMarker":"none"}`)}},
		},
		{
			ID: "trail", Name: "Trail", Features: []string{"markers", "uppercaseTitles"},
			file: filepath.Base(s.templatePath), letter: "cover-letter.typ",
			Presets: []Preset{{Name: "Trail", Description: "Forest green timeline markers and a serif name for education, fieldwork and community roles.",
				Style: json.RawMessage(`{"template":"trail","accent":"#286044","font":"Source Sans 3","fontSize":10.5,"margin":0.65,"leader":"none","bullet":"disc","paragraphMarker":"none"}`)}},
		},
	}, localTemplates...)
}

// templateFile returns the path of the resume template with the given id
// (a document's style.template).
func (s *server) templateFile(id string) (string, error) {
	t, err := s.template(id)
	if err != nil {
		return "", err
	}
	return filepath.Join(filepath.Dir(s.templatePath), t.file), nil
}

// letterTemplateFile returns the path of the cover letter template for
// resumes on the template with the given id.
func (s *server) letterTemplateFile(id string) (string, error) {
	t, err := s.template(id)
	if err != nil {
		return "", err
	}
	return filepath.Join(filepath.Dir(s.templatePath), t.letter), nil
}

func (s *server) template(id string) (TemplateInfo, error) {
	for _, t := range s.templates() {
		if t.ID == id {
			return t, nil
		}
	}
	return TemplateInfo{}, fmt.Errorf("unknown template %q", id)
}

// listTemplates lists the resume templates with their icon sets, read on
// every request so new icons show up without a restart.
func (s *server) listTemplates(w http.ResponseWriter, r *http.Request) {
	list := s.templates()
	for i := range list {
		list[i].Icons = []LineIcon{}
		if set := list[i].iconSet; set != "" {
			icons, err := readIconSet(filepath.Join(filepath.Dir(s.templatePath), "icons", set))
			if err != nil {
				httpError(w, http.StatusInternalServerError, err)
				return
			}
			list[i].Icons = icons
		}
	}
	writeJSON(w, list)
}

// readIconSet reads the icon set in dir: icons.json lists its SVG files in
// order, with the name and legend color of each.
func readIconSet(dir string) ([]LineIcon, error) {
	b, err := os.ReadFile(filepath.Join(dir, "icons.json"))
	if err != nil {
		return nil, err
	}
	var list []struct {
		File  string `json:"file"`
		Name  string `json:"name"`
		Color string `json:"color"`
	}
	if err := json.Unmarshal(b, &list); err != nil {
		return nil, fmt.Errorf("%s: %w", filepath.Join(dir, "icons.json"), err)
	}
	icons := make([]LineIcon, 0, len(list))
	for _, ic := range list {
		svg, err := os.ReadFile(filepath.Join(dir, ic.File))
		if err != nil {
			return nil, err
		}
		icons = append(icons, LineIcon{Name: ic.Name, SVG: strings.TrimSpace(string(svg)), Color: ic.Color})
	}
	return icons, nil
}
