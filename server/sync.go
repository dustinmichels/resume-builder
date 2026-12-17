package main

// Exported copies of a resume's documents: resume.json, every cover letter and
// the same in every saved version get a Word and a PDF file of the same name in
// an out/ folder beside it, and the resume a Markdown copy beside it (a letter
// is Markdown already),
//
//	<dataDir>/<resume name>/resume.md, out/resume.docx, out/resume.pdf
//	<dataDir>/<resume name>/cover-letters/out/<letter name>.docx, .pdf
//	<dataDir>/<resume name>/versions/<version id>/resume.md, out/…

import (
	"bytes"
	"context"
	"errors"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"time"
)

// exportsDir holds the Word and PDF copies, beside the documents they copy.
const exportsDir = "out"

// exportBase is the path, less extension, of the Word and PDF copies of the
// document at name (resume.json or cover-letters/<letter>.md) in folder.
func exportBase(folder, name string) string {
	return filepath.Join(folder, filepath.Dir(name), exportsDir, strings.TrimSuffix(filepath.Base(name), filepath.Ext(name)))
}

type syncFailure struct {
	File  string `json:"file"`
	Error string `json:"error"`
}

type syncResult struct {
	// Written lists the files created or updated, relative to the resume folder.
	Written []string      `json:"written"`
	Failed  []syncFailure `json:"failed"`
}

// syncFiles brings the Markdown, Word and PDF copies of resume.json and each
// cover letter of a resume and of each of its versions up to date. A document
// that fails to render is reported and the rest still sync.
func (s *server) syncFiles(w http.ResponseWriter, r *http.Request) {
	dir, unlock, ok := s.lockDir(w, false)
	if !ok {
		return
	}
	defer unlock()
	rdir, ok := resumeDir(w, dir, r.PathValue("id"))
	if !ok {
		return
	}
	versions, err := listVersions(rdir)
	if err != nil {
		httpError(w, http.StatusInternalServerError, err)
		return
	}
	res := syncResult{Written: []string{}, Failed: []syncFailure{}}
	s.exportFolder(r.Context(), rdir, "", &res)
	for _, v := range versions {
		s.exportVersion(r.Context(), rdir, v.ID, &res)
	}
	writeJSON(w, res)
}

// exportVersion brings the exports of version vid of the resume in rdir up to
// date, adding them to res.
func (s *server) exportVersion(ctx context.Context, rdir, vid string, res *syncResult) {
	rel := filepath.Join(versionsDir, vid)
	s.exportFolder(ctx, filepath.Join(rdir, rel), rel, res)
}

// exportFolder brings the exports of resume.json and each cover letter in
// folder up to date, adding them to res. folder is a resume's, or the version
// at rel inside it; res holds paths relative to the resume's folder.
func (s *server) exportFolder(ctx context.Context, folder, rel string, res *syncResult) {
	record := func(name string, written []string, err error) {
		for _, p := range written {
			if r, rerr := filepath.Rel(folder, p); rerr == nil {
				res.Written = append(res.Written, filepath.ToSlash(filepath.Join(rel, r)))
			}
		}
		if err != nil {
			res.Failed = append(res.Failed, syncFailure{File: filepath.ToSlash(filepath.Join(rel, name)), Error: err.Error()})
		}
	}
	resumePath := filepath.Join(folder, resumeFile)
	written, err := s.syncResume(ctx, folder)
	record(resumeFile, written, err)

	letters, err := listLetters(folder)
	if err != nil {
		record(lettersDir, nil, err)
		return
	}
	if len(letters) == 0 {
		return
	}
	// A letter's PDF shows its resume's name and style, so it is redrawn
	// when the resume or its letter template changes too.
	resumeRaw, rerr := os.ReadFile(resumePath)
	rfi, ferr := os.Stat(resumePath)
	depsErr := errors.Join(rerr, ferr)
	for _, l := range letters {
		name := filepath.Join(lettersDir, l.ID+".md")
		if depsErr != nil {
			record(name, nil, depsErr)
			continue
		}
		written, err := s.syncLetter(ctx, folder, name, resumeRaw, rfi.ModTime())
		record(name, written, err)
	}
}

func latest(a, b time.Time) time.Time {
	if b.After(a) {
		return b
	}
	return a
}

// syncResume updates the exports of resume.json in folder (a resume's or a
// version's) and returns the paths it wrote; its PDF is also redrawn when
// older than its template.
func (s *server) syncResume(ctx context.Context, folder string) ([]string, error) {
	path := filepath.Join(folder, resumeFile)
	fi, err := os.Stat(path)
	if err != nil {
		return nil, err
	}
	raw, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	doc, err := decodeDoc(raw)
	if err != nil {
		return nil, err
	}
	tpl, err := s.templateFile(doc.Style.Template)
	if err != nil {
		return nil, err
	}
	tfi, err := os.Stat(tpl)
	if err != nil {
		return nil, err
	}
	docx, err := docxResume(ctx, doc)
	if err != nil {
		return nil, err
	}
	return writeExports(strings.TrimSuffix(path, ".json")+".md", markdownResume(doc), exportBase(folder, resumeFile), docx, latest(fi.ModTime(), tfi.ModTime()), func() (*rendered, error) {
		return renderResume(ctx, tpl, raw, false)
	})
}

// syncLetter updates the exports of the letter at name in folder and returns
// the paths it wrote; its PDF is also redrawn when older than the resume
// (modified at resumeModified) or the resume template's letter template.
func (s *server) syncLetter(ctx context.Context, folder, name string, resumeRaw []byte, resumeModified time.Time) ([]string, error) {
	path := filepath.Join(folder, name)
	fi, err := os.Stat(path)
	if err != nil {
		return nil, err
	}
	raw, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	l, err := decodeLetterFile(raw)
	if err != nil {
		return nil, err
	}
	data, ld, err := letterData(resumeRaw, l)
	if err != nil {
		return nil, err
	}
	tpl, err := s.letterTemplateFile(ld.Style.Template)
	if err != nil {
		return nil, err
	}
	tfi, err := os.Stat(tpl)
	if err != nil {
		return nil, err
	}
	docx, err := docxLetter(ld)
	if err != nil {
		return nil, err
	}
	return writeExports("", nil, exportBase(folder, name), docx, latest(fi.ModTime(), latest(resumeModified, tfi.ModTime())), func() (*rendered, error) {
		return render(ctx, tpl, map[string][]byte{"data.json": data}, false)
	})
}

// writeExports writes md to mdPath (unless md is nil), out.docx and out.pdf and
// returns the paths it wrote. The Markdown and Word files are rewritten when their
// content differs (both are built deterministically); the PDF when it is
// older than newest.
func writeExports(mdPath string, md []byte, out string, docx []byte, newest time.Time, renderPDF func() (*rendered, error)) ([]string, error) {
	if err := os.MkdirAll(filepath.Dir(out), 0o755); err != nil {
		return nil, err
	}
	var written []string
	for _, f := range []struct {
		path string
		body []byte
	}{{mdPath, md}, {out + ".docx", docx}} {
		if f.body == nil {
			continue
		}
		if old, err := os.ReadFile(f.path); err == nil && bytes.Equal(old, f.body) {
			continue
		}
		if err := writeFileAtomic(f.path, f.body); err != nil {
			return written, err
		}
		written = append(written, f.path)
	}

	pdfPath := out + ".pdf"
	if pdf, err := os.Stat(pdfPath); err == nil && !pdf.ModTime().Before(newest) {
		return written, nil
	}
	r, err := renderPDF()
	if err != nil {
		return written, err
	}
	defer r.Close()
	pdf, err := os.ReadFile(r.PDFPath)
	if err != nil {
		return written, err
	}
	if err := writeFileAtomic(pdfPath, pdf); err != nil {
		return written, err
	}
	return append(written, pdfPath), nil
}
