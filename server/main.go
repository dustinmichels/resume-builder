// Command server is the backend for the resume editor: it stores resumes and
// their versions in the user's data folder, renders them with Typst, and
// reports what machines read from the PDF.
package main

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"io/fs"
	"log"
	"net/http"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"sync"
	"time"
)

const maxBody = 4 << 20

type server struct {
	templatePath string
	configPath   string // where the chosen data folder is remembered
	legacyPath   string // pre-library resume, imported when seeding a new data folder

	mu      sync.RWMutex
	dataDir string // "" until the user chooses a folder

	links *linkChecker
	pages pageCache
}

func main() {
	addr := flag.String("addr", "127.0.0.1:8787", "listen address")
	configPath := flag.String("config", "", "settings file (default <user config dir>/resume-builder/config.json)")
	templatePath := flag.String("template", "", "Typst resume template; the other templates sit beside it (default template/resume.typ, bundled in release builds)")
	static := flag.String("static", "", "built editor to serve (default web/dist, bundled in release builds)")
	open := flag.Bool("open", bundled != nil, "open the editor in the browser once serving")
	flag.Parse()

	h, err := setup(*configPath, *templatePath, *static)
	if err == nil {
		err = serve(h, *addr, *open)
	}
	if err != nil {
		fail(err)
	}
}

// setup finds the tools, templates and remembered settings, and returns the
// handler serving the API and the editor.
func setup(configPath, templatePath, static string) (http.Handler, error) {
	if err := preferBundledTools(); err != nil {
		return nil, err
	}
	if err := checkTools(); err != nil {
		return nil, err
	}
	if configPath == "" {
		p, err := defaultConfigPath()
		if err != nil {
			return nil, err
		}
		configPath = p
	}
	if templatePath == "" {
		dir, err := templateFolder()
		if err != nil {
			return nil, err
		}
		templatePath = filepath.Join(dir, "resume.typ")
	}
	legacy := "data/resume.json" // only in a checkout of an older version
	if bundled != nil {
		legacy = ""
	}
	s, err := newServer(templatePath, configPath, legacy)
	if err != nil {
		return nil, err
	}
	return newMux(s, editor(static)), nil
}

// newServer loads the remembered data folder from configPath.
func newServer(templatePath, configPath, legacyPath string) (*server, error) {
	c, err := loadConfig(configPath)
	if err != nil {
		return nil, err
	}
	if c.DataDir != "" {
		if err := migrateLetters(c.DataDir); err != nil {
			log.Printf("cover letters: %v", err)
		}
	}
	return &server{templatePath: templatePath, configPath: configPath, legacyPath: legacyPath, dataDir: c.DataDir, links: newLinkChecker(),
		pages: pageCache{svgs: map[string][]byte{}, gens: map[string][2][]string{}}}, nil
}

// newMux routes the API, plus the built editor in ui if it isn't nil.
func newMux(s *server, ui fs.FS) *http.ServeMux {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /api/settings", s.getSettings)
	mux.HandleFunc("PUT /api/settings", s.putSettings)
	mux.HandleFunc("GET /api/resumes", s.listResumes)
	mux.HandleFunc("POST /api/resumes", s.createResume)
	mux.HandleFunc("GET /api/resumes/{id}", s.getResume)
	mux.HandleFunc("PUT /api/resumes/{id}", s.putResume)
	mux.HandleFunc("PATCH /api/resumes/{id}", s.renameResume)
	mux.HandleFunc("DELETE /api/resumes/{id}", s.deleteResume)
	mux.HandleFunc("PUT /api/resumes/{id}/star", s.setMarker(starFile))
	mux.HandleFunc("DELETE /api/resumes/{id}/star", s.setMarker(starFile))
	mux.HandleFunc("PUT /api/resumes/{id}/applied", s.setMarker(appliedFile))
	mux.HandleFunc("DELETE /api/resumes/{id}/applied", s.setMarker(appliedFile))
	mux.HandleFunc("GET /api/resumes/{id}/versions", s.listVersions)
	mux.HandleFunc("POST /api/resumes/{id}/versions", s.createVersion)
	mux.HandleFunc("GET /api/resumes/{id}/versions/{vid}", s.getVersion)
	mux.HandleFunc("POST /api/resumes/{id}/versions/{vid}/restore", s.restoreVersion)
	mux.HandleFunc("DELETE /api/resumes/{id}/versions/{vid}", s.deleteVersion)
	mux.HandleFunc("POST /api/resumes/{id}/sync", s.syncFiles)
	mux.HandleFunc("POST /api/resumes/{id}/reveal", s.reveal)
	mux.HandleFunc("GET /api/resumes/{id}/letters", s.listLetters)
	mux.HandleFunc("POST /api/resumes/{id}/letters", s.createLetter)
	mux.HandleFunc("GET /api/resumes/{id}/letters/{lid}", s.getLetter)
	mux.HandleFunc("PUT /api/resumes/{id}/letters/{lid}", s.putLetter)
	mux.HandleFunc("PATCH /api/resumes/{id}/letters/{lid}", s.renameLetter)
	mux.HandleFunc("DELETE /api/resumes/{id}/letters/{lid}", s.deleteLetter)
	mux.HandleFunc("GET /api/profile", s.getShared(profileFile, legacyProfile))
	mux.HandleFunc("PUT /api/profile", s.putShared(profileFile))
	mux.HandleFunc("GET /api/references", s.getShared(referencesFile, legacyReferences))
	mux.HandleFunc("PUT /api/references", s.putShared(referencesFile))
	mux.HandleFunc("GET /api/transcripts", s.listTranscripts)
	mux.HandleFunc("POST /api/transcripts", s.addTranscript)
	mux.HandleFunc("GET /api/transcripts/{id}", s.getTranscript)
	mux.HandleFunc("DELETE /api/transcripts/{id}", s.deleteTranscript)
	mux.HandleFunc("GET /api/templates", s.listTemplates)
	mux.HandleFunc("POST /api/preview", s.preview)
	mux.HandleFunc("POST /api/thumbnail", s.thumbnail)
	mux.HandleFunc("GET /api/pages/{file}", s.page)
	mux.HandleFunc("POST /api/a11y", s.a11yChecks)
	mux.HandleFunc("POST /api/links", s.checkLinks)
	mux.HandleFunc("POST /api/pdf", s.pdf)
	mux.HandleFunc("POST /api/docx", docx)
	mux.HandleFunc("POST /api/md", markdown)
	mux.HandleFunc("POST /api/letter/preview", s.letterPreview)
	mux.HandleFunc("POST /api/letter/a11y", s.letterA11y)
	mux.HandleFunc("POST /api/letter/links", s.letterLinks)
	mux.HandleFunc("POST /api/letter/pdf", s.letterPDF)
	mux.HandleFunc("POST /api/letter/docx", letterDocx)
	mux.HandleFunc("POST /api/letter/md", letterMarkdown)
	if native != nil {
		mux.HandleFunc("POST /api/open", openURL)
		mux.HandleFunc("POST /api/choose-folder", s.chooseFolder)
		mux.HandleFunc("POST /api/save", saveAs)
		mux.HandleFunc("POST /api/reveal-saved", revealSaved)
	}
	if ui != nil {
		mux.Handle("GET /", http.FileServerFS(ui))
	}
	return mux
}

type previewResponse struct {
	// Pages are the URLs of the page images (see pageCache).
	Pages      []string `json:"pages"`
	Text       string   `json:"text"`
	LayoutText string   `json:"layoutText"`
	Checks     []Check  `json:"checks"`
	Warnings   []string `json:"warnings"`
	// Markdown is the Markdown export, for the preview's Markdown tab.
	Markdown string `json:"markdown"`
	// Fields maps each editable value to its box on the page, for click-to-edit.
	Fields []FieldBox `json:"fields"`
	// Columns are the cells of side-by-side columns sections, for dragging the
	// dividers between them.
	Columns []FieldBox `json:"columns"`
}

func (s *server) preview(w http.ResponseWriter, r *http.Request) {
	raw, doc, err := readDoc(r)
	if err != nil {
		httpError(w, http.StatusBadRequest, err)
		return
	}
	tpl, err := s.templateFile(doc.Style.Template)
	if err != nil {
		httpError(w, http.StatusBadRequest, err)
		return
	}
	out, err := renderResume(r.Context(), tpl, raw, true)
	if err != nil {
		renderError(w, err)
		return
	}
	defer out.Close()
	writeJSON(w, s.previewOf(r.Context(), "resume", out, doc, markdownResume(doc), func(text string) []Check {
		return parserChecks(doc, text, len(out.SVGs))
	}, dateChecks(doc, time.Now())...))
}

// thumbnail renders a resume's first page as SVG, for the template gallery.
func (s *server) thumbnail(w http.ResponseWriter, r *http.Request) {
	raw, doc, err := readDoc(r)
	if err != nil {
		httpError(w, http.StatusBadRequest, err)
		return
	}
	tpl, err := s.templateFile(doc.Style.Template)
	if err != nil {
		httpError(w, http.StatusBadRequest, err)
		return
	}
	out, err := renderResume(r.Context(), tpl, raw, true)
	if err != nil {
		renderError(w, err)
		return
	}
	defer out.Close()
	w.Header().Set("Content-Type", "image/svg+xml")
	w.Write([]byte(out.SVGs[0]))
}

// previewOf describes a rendered document of kind ("resume" or "letter") for
// the preview: its pages, text layer and Markdown, and the checks of its text
// layer (by parser) and links, then extra. Screen-reader checks come from
// a11yChecks.
func (s *server) previewOf(ctx context.Context, kind string, out *rendered, doc Doc, md []byte, parser func(text string) []Check, extra ...Check) previewResponse {
	resp := previewResponse{Pages: s.pages.add(kind, out.SVGs), Warnings: out.Warnings, Fields: out.Fields, Columns: out.Columns, Markdown: string(md)}
	var urls []string
	var urlErr error
	done := make(chan struct{})
	go func() { urls, urlErr = pdfURLs(ctx, out.PDFPath); close(done) }()
	text, layout, err := extractText(ctx, out.PDFPath)
	if err != nil {
		resp.Checks = []Check{{Group: groupParsers, Level: "warn", Title: "Text layer not checked", Detail: err.Error()}}
	} else {
		resp.Text, resp.LayoutText = text, layout
		resp.Checks = parser(text)
	}
	<-done
	if urlErr != nil {
		resp.Checks = append(resp.Checks, Check{Group: groupLinks, Level: "warn", Title: "Links in the PDF not checked", Detail: urlErr.Error()})
	}
	resp.Checks = append(resp.Checks, linkChecks(doc, urls, urlErr == nil)...)
	resp.Checks = append(resp.Checks, extra...)
	return resp
}

// pageCache holds the page images of recent previews, served by page so a
// preview reply carries URLs rather than megabytes of SVG, and an unchanged
// page keeps its URL, so the editor neither fetches nor decodes it again.
type pageCache struct {
	mu   sync.Mutex
	svgs map[string][]byte
	// gens holds, per kind, the page keys of its last two previews, newest
	// first: the pages the editor may still show (a letter's while the resume
	// is shown, or a reply that lost a race with a newer one).
	gens map[string][2][]string
}

// add stores the pages of a preview of kind and returns their URLs.
func (c *pageCache) add(kind string, svgs [][]byte) []string {
	keys := make([]string, len(svgs))
	urls := make([]string, len(svgs))
	for i, svg := range svgs {
		sum := sha256.Sum256(svg)
		keys[i] = hex.EncodeToString(sum[:12])
		urls[i] = "/api/pages/" + keys[i] + ".svg"
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	old := c.gens[kind]
	c.gens[kind] = [2][]string{keys, old[0]}
	for i, k := range keys {
		c.svgs[k] = svgs[i]
	}
	for _, k := range old[1] {
		if !c.inUse(k) {
			delete(c.svgs, k)
		}
	}
	return urls
}

func (c *pageCache) inUse(key string) bool {
	for _, g := range c.gens {
		if slices.Contains(g[0], key) || slices.Contains(g[1], key) {
			return true
		}
	}
	return false
}

func (c *pageCache) get(key string) ([]byte, bool) {
	c.mu.Lock()
	defer c.mu.Unlock()
	svg, ok := c.svgs[key]
	return svg, ok
}

// page serves a preview page image. Its URL names its content, so it never changes.
func (s *server) page(w http.ResponseWriter, r *http.Request) {
	key, ok := strings.CutSuffix(r.PathValue("file"), ".svg")
	svg, found := s.pages.get(key)
	if !ok || !found {
		http.NotFound(w, r)
		return
	}
	w.Header().Set("Content-Type", "image/svg+xml")
	w.Header().Set("Cache-Control", "private, max-age=31536000, immutable")
	// Shown only as <img>, where SVG never runs script; this also covers opening it directly.
	w.Header().Set("Content-Security-Policy", "script-src 'none'")
	w.Write(svg)
}

// a11yChecks checks the resume's PDF tags. Reading them takes about a second,
// so it's separate from preview and never holds up the pages.
func (s *server) a11yChecks(w http.ResponseWriter, r *http.Request) {
	raw, doc, err := readDoc(r)
	if err != nil {
		httpError(w, http.StatusBadRequest, err)
		return
	}
	tpl, err := s.templateFile(doc.Style.Template)
	if err != nil {
		httpError(w, http.StatusBadRequest, err)
		return
	}
	out, err := renderResume(r.Context(), tpl, raw, false)
	if err != nil {
		renderError(w, err)
		return
	}
	defer out.Close()
	writeJSON(w, screenReaderChecks(r.Context(), out, doc))
}

// checkLinks requests the resume's web links. It's separate from preview so
// slow sites never hold up rendering.
func (s *server) checkLinks(w http.ResponseWriter, r *http.Request) {
	_, doc, err := readDoc(r)
	if err != nil {
		httpError(w, http.StatusBadRequest, err)
		return
	}
	checks, err := s.links.check(r.Context(), doc)
	if err != nil {
		return // the editor moved on
	}
	writeJSON(w, checks)
}

var unsafeFilename = regexp.MustCompile(`[^\w .-]+`)

func (s *server) pdf(w http.ResponseWriter, r *http.Request) {
	raw, doc, err := readDoc(r)
	if err != nil {
		httpError(w, http.StatusBadRequest, err)
		return
	}
	tpl, err := s.templateFile(doc.Style.Template)
	if err != nil {
		httpError(w, http.StatusBadRequest, err)
		return
	}
	out, err := renderResume(r.Context(), tpl, raw, false)
	if err != nil {
		renderError(w, err)
		return
	}
	defer out.Close()

	attachment(w, docName(doc), "Resume", "application/pdf", "pdf")
	http.ServeFile(w, r, out.PDFPath)
}

func docx(w http.ResponseWriter, r *http.Request) {
	_, doc, err := readDoc(r)
	if err != nil {
		httpError(w, http.StatusBadRequest, err)
		return
	}
	b, err := docxResume(r.Context(), doc)
	if err != nil {
		httpError(w, http.StatusInternalServerError, err)
		return
	}
	attachment(w, docName(doc), "Resume", "application/vnd.openxmlformats-officedocument.wordprocessingml.document", "docx")
	w.Write(b)
}

func markdown(w http.ResponseWriter, r *http.Request) {
	_, doc, err := readDoc(r)
	if err != nil {
		httpError(w, http.StatusBadRequest, err)
		return
	}
	attachment(w, docName(doc), "Resume", "text/markdown; charset=utf-8", "md")
	w.Write(markdownResume(doc))
}

func docName(doc Doc) string {
	if doc.Basics == nil {
		return ""
	}
	return doc.Basics.Name
}

// attachment sets download headers naming the file "<owner> - <what>".
func attachment(w http.ResponseWriter, owner, what, contentType, ext string) {
	name := unsafeFilename.ReplaceAllString(owner, "")
	if name == "" {
		name = what
	} else {
		name += " - " + what
	}
	w.Header().Set("Content-Type", contentType)
	w.Header().Set("Content-Disposition", fmt.Sprintf(`attachment; filename="%s.%s"`, name, ext))
}

// readDoc reads a resume document from the request body, returning the raw
// JSON and its parsed form.
func readDoc(r *http.Request) ([]byte, Doc, error) {
	raw, err := io.ReadAll(io.LimitReader(r.Body, maxBody))
	if err != nil {
		return nil, Doc{}, err
	}
	doc, err := decodeDoc(raw)
	if err != nil {
		return nil, doc, err
	}
	return raw, doc, nil
}

// decodeDoc parses a resume document, without its hidden parts. The shape
// check keeps obviously wrong payloads from overwriting the saved resume.
func decodeDoc(raw []byte) (Doc, error) {
	var doc Doc
	if err := json.Unmarshal(raw, &doc); err != nil {
		return doc, fmt.Errorf("invalid resume JSON: %w", err)
	}
	if doc.Basics == nil || doc.Sections == nil || doc.Style == nil {
		return doc, errors.New("resume JSON needs basics, sections and style")
	}
	doc.dropHidden()
	return doc, nil
}

func renderError(w http.ResponseWriter, err error) {
	var ce *compileError
	if errors.As(err, &ce) {
		writeJSONStatus(w, http.StatusUnprocessableEntity, map[string]string{"error": ce.Output})
		return
	}
	httpError(w, http.StatusInternalServerError, err)
}

func httpError(w http.ResponseWriter, status int, err error) {
	writeJSONStatus(w, status, map[string]string{"error": err.Error()})
}

func writeJSON(w http.ResponseWriter, v any) { writeJSONStatus(w, http.StatusOK, v) }

func writeJSONStatus(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	json.NewEncoder(w).Encode(v)
}
