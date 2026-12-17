package main

// Transcripts: PDFs kept in the data folder for applications, shared by
// every resume and never rendered.
//
//	<dataDir>/transcripts/<name>.pdf

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"time"
)

const (
	transcriptsDir   = "transcripts"
	maxTranscriptLen = 50 << 20
)

// listTranscripts lists the transcripts, newest first; ids are file names
// without .pdf.
func (s *server) listTranscripts(w http.ResponseWriter, r *http.Request) {
	dir, unlock, ok := s.lockDir(w, false)
	if !ok {
		return
	}
	defer unlock()
	out := []summary{}
	entries, err := os.ReadDir(filepath.Join(dir, transcriptsDir))
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		httpError(w, http.StatusInternalServerError, err)
		return
	}
	for _, e := range entries {
		id, isPDF := strings.CutSuffix(e.Name(), ".pdf")
		if !isPDF || !e.Type().IsRegular() || !validID(id) {
			continue
		}
		if fi, err := e.Info(); err == nil {
			out = append(out, summary{ID: id, Modified: fi.ModTime()})
		}
	}
	newestFirst(out)
	writeJSON(w, out)
}

// addTranscript saves the request body, a PDF, as ?name= (made unique).
func (s *server) addTranscript(w http.ResponseWriter, r *http.Request) {
	data, err := io.ReadAll(http.MaxBytesReader(w, r.Body, maxTranscriptLen))
	if err != nil {
		httpError(w, http.StatusBadRequest, err)
		return
	}
	if !bytes.HasPrefix(data, []byte("%PDF-")) {
		httpError(w, http.StatusBadRequest, errors.New("only PDF files can be added"))
		return
	}
	name := strings.TrimLeft(sanitize(strings.TrimSuffix(r.URL.Query().Get("name"), ".pdf")), ". ")
	if name == "" {
		name = "Transcript"
	}
	dir, unlock, ok := s.lockDir(w, true)
	if !ok {
		return
	}
	defer unlock()
	tdir := filepath.Join(dir, transcriptsDir)
	if err := os.MkdirAll(tdir, 0o755); err != nil {
		httpError(w, http.StatusInternalServerError, err)
		return
	}
	id := uniqueName(tdir, name, ".pdf")
	if err := writeFileAtomic(filepath.Join(tdir, id+".pdf"), data); err != nil {
		httpError(w, http.StatusInternalServerError, err)
		return
	}
	writeJSON(w, map[string]string{"id": id})
}

// transcriptFile is the path of transcript id, or an error response.
func transcriptFile(w http.ResponseWriter, dir, id string) (string, bool) {
	p, err := childPath(filepath.Join(dir, transcriptsDir), id, ".pdf")
	if err != nil {
		httpError(w, http.StatusBadRequest, err)
		return "", false
	}
	if !exists(p) {
		httpError(w, http.StatusNotFound, fmt.Errorf("no transcript named %q", id))
		return "", false
	}
	return p, true
}

func (s *server) getTranscript(w http.ResponseWriter, r *http.Request) {
	dir, unlock, ok := s.lockDir(w, false)
	if !ok {
		return
	}
	defer unlock()
	if p, ok := transcriptFile(w, dir, r.PathValue("id")); ok {
		w.Header().Set("Content-Type", "application/pdf")
		http.ServeFile(w, r, p)
	}
}

// deleteTranscript moves a transcript to the data folder's trash.
func (s *server) deleteTranscript(w http.ResponseWriter, r *http.Request) {
	dir, unlock, ok := s.lockDir(w, true)
	if !ok {
		return
	}
	defer unlock()
	id := r.PathValue("id")
	p, ok := transcriptFile(w, dir, id)
	if !ok {
		return
	}
	trash := filepath.Join(dir, trashDir)
	if err := os.MkdirAll(trash, 0o755); err != nil {
		httpError(w, http.StatusInternalServerError, err)
		return
	}
	name := fmt.Sprintf("%s – %s %s", transcriptsDir, id, time.Now().Format(stampLayout))
	target := filepath.Join(trash, name+".pdf")
	for n := 2; exists(target); n++ {
		target = filepath.Join(trash, fmt.Sprintf("%s-%d.pdf", name, n))
	}
	if err := os.Rename(p, target); err != nil {
		httpError(w, http.StatusInternalServerError, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}
