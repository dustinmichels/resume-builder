package main

// The resume library: a user-chosen data folder holding one subfolder per
// resume, each with its saved versions.
//
//	<dataDir>/<resume name>/resume.json
//	<dataDir>/profile.json   (the Profile page, shared by every resume; optional)
//	<dataDir>/references.json   (the References page, shared by every resume; optional)
//	<dataDir>/transcripts/<name>.pdf   (the Transcripts page, see transcripts.go)
//	<dataDir>/<resume name>/cover-letters/<letter name>.md   (see letters.go)
//	<dataDir>/<resume name>/versions/<YYYYMMDD-HHMMSS>[ <label>]/resume.json, cover-letters/…   (a snapshot of the above)
//	<dataDir>/<resume name>/[versions/<version id>/]resume.md, out/resume.docx, .pdf     (exports, see sync.go)
//	<dataDir>/<resume name>/[versions/<version id>/]cover-letters/out/<name>.docx, .pdf
//	<dataDir>/.trash/<resume name> <YYYYMMDD-HHMMSS>/
//	<dataDir>/.trash/<resume name> – <letter name> <YYYYMMDD-HHMMSS>.md

import (
	"bytes"
	"cmp"
	"crypto/sha256"
	_ "embed"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"log"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"
)

//go:embed starter.json
var starterJSON []byte

const (
	resumeFile     = "resume.json"
	starFile       = "starred" // empty marker: the resume is starred
	appliedFile    = "applied" // marker holding the date applied (YYYY-MM-DD)
	profileFile    = "profile.json"
	referencesFile = "references.json"
	versionsDir    = "versions"
	additionalDir  = "additional"
	trashDir       = ".trash"
	stampLayout    = "20060102-150405"
	maxNameLen     = 80
)

var errNoDataDir = errors.New("choose a data folder first")

// config is what the server remembers between runs.
type config struct {
	DataDir string `json:"dataDir"`
}

type settings struct {
	DataDir        string `json:"dataDir"`
	DefaultDataDir string `json:"defaultDataDir"`
	// Desktop is set in the desktop app, where the editor asks the server for
	// what a web view can't do (see shell.go).
	Desktop bool `json:"desktop"`
}

func settingsFor(dataDir string) settings {
	return settings{DataDir: dataDir, DefaultDataDir: defaultDataDir(), Desktop: native != nil}
}

// summary describes a saved resume or cover letter: its id (the name shown
// in the editor) and when it last changed.
type summary struct {
	ID       string    `json:"id"`
	Modified time.Time `json:"modified"`
	Starred  bool      `json:"starred,omitempty"` // resumes only
	Applied  string    `json:"applied,omitempty"` // resumes only: date applied, YYYY-MM-DD
}

// newestFirst sorts by modification time, newest first, then by id.
func newestFirst(list []summary) {
	slices.SortFunc(list, func(a, b summary) int {
		return cmp.Or(b.Modified.Compare(a.Modified), strings.Compare(a.ID, b.ID))
	})
}

type version struct {
	ID      string    `json:"id"`
	Label   string    `json:"label"`
	Created time.Time `json:"created"`
	seq     int       // orders versions saved within the same second
}

func defaultConfigPath() (string, error) {
	dir, err := os.UserConfigDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(dir, "resume-builder", "config.json"), nil
}

func defaultDataDir() string {
	home, err := os.UserHomeDir()
	if err != nil {
		return "resume-builder"
	}
	return filepath.Join(home, "resume-builder")
}

func loadConfig(path string) (config, error) {
	var c config
	b, err := os.ReadFile(path)
	if errors.Is(err, fs.ErrNotExist) {
		return c, nil
	}
	if err != nil {
		return c, err
	}
	if err := json.Unmarshal(b, &c); err != nil {
		return c, fmt.Errorf("%s: %w", path, err)
	}
	return c, nil
}

func saveConfig(path string, c config) error {
	b, err := json.MarshalIndent(c, "", "  ")
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	return writeFileAtomic(path, append(b, '\n'))
}

// expandDir resolves a user-typed folder: a leading ~ is the home folder and
// relative paths are taken from the working directory.
func expandDir(p string) (string, error) {
	p = strings.TrimSpace(p)
	if p == "" {
		return "", errors.New("the data folder is empty")
	}
	if p == "~" || strings.HasPrefix(p, "~/") || strings.HasPrefix(p, `~\`) {
		home, err := os.UserHomeDir()
		if err != nil {
			return "", err
		}
		p = filepath.Join(home, p[1:])
	}
	return filepath.Abs(p)
}

// writeFileAtomic writes to a sibling temp file and renames it into place, so
// a crash never leaves a half-written file behind. A file already at path
// keeps its permissions; a new one gets the temp file's (0600).
func writeFileAtomic(path string, data []byte) error {
	tmp, err := os.CreateTemp(filepath.Dir(path), "."+filepath.Base(path)+"-*")
	if err != nil {
		return err
	}
	defer os.Remove(tmp.Name())
	_, err = tmp.Write(data)
	if fi, serr := os.Lstat(path); err == nil && serr == nil && fi.Mode().IsRegular() {
		err = tmp.Chmod(fi.Mode().Perm())
	}
	if err == nil {
		// On disk before it replaces path, so a crash can't leave path empty.
		err = tmp.Sync()
	}
	if cerr := tmp.Close(); err == nil {
		err = cerr
	}
	if err != nil {
		return err
	}
	return os.Rename(tmp.Name(), path)
}

// fileTag is the ETag of a file's bytes (nil for a missing file). The editor
// sends it back with a save (If-Match), so a save can't silently overwrite
// what another app (an agent, a text editor) wrote since the editor read it.
func fileTag(b []byte) string {
	sum := sha256.Sum256(b)
	return `"` + hex.EncodeToString(sum[:8]) + `"`
}

// writeUnchanged saves data as path and answers 204 with its new ETag, or
// 409 if the request's If-Match isn't the file's current ETag. Call it with
// the data folder locked for writing.
func writeUnchanged(w http.ResponseWriter, r *http.Request, path string, data []byte) {
	if tag := r.Header.Get("If-Match"); tag != "" {
		old, err := os.ReadFile(path)
		if err != nil && !errors.Is(err, fs.ErrNotExist) {
			httpError(w, http.StatusInternalServerError, err)
			return
		}
		if fileTag(old) != tag {
			httpError(w, http.StatusConflict, fmt.Errorf("%s was changed in another app", filepath.Base(path)))
			return
		}
	}
	if err := writeFileAtomic(path, data); err != nil {
		httpError(w, http.StatusInternalServerError, err)
		return
	}
	w.Header().Set("ETag", fileTag(data))
	w.WriteHeader(http.StatusNoContent)
}

// sanitize makes s safe as part of a file name: characters file systems
// reject are dropped, whitespace runs become one space, and the result is
// capped at maxNameLen characters.
func sanitize(s string) string {
	var b strings.Builder
	for _, r := range s {
		switch {
		case r == utf8.RuneError || strings.ContainsRune(`/\:*?"<>|`, r):
		case unicode.IsControl(r):
			b.WriteByte(' ')
		default:
			b.WriteRune(r)
		}
	}
	s = strings.Join(strings.Fields(b.String()), " ")
	if r := []rune(s); len(r) > maxNameLen {
		s = strings.TrimSpace(string(r[:maxNameLen]))
	}
	return s
}

// sanitizeName turns a requested resume name into a folder name.
func sanitizeName(s string) string {
	s = strings.TrimLeft(sanitize(s), ". ")
	if s == "" {
		return "Resume"
	}
	return s
}

// validID reports whether id, taken from a URL, names a plain visible entry
// of a folder: no separators, no control characters, no leading dot.
func validID(id string) bool {
	if id == "" || strings.HasPrefix(id, ".") || strings.ContainsAny(id, `/\`) {
		return false
	}
	return !strings.ContainsFunc(id, unicode.IsControl)
}

// childPath joins dir and the URL-supplied name+ext, refusing anything that
// is not an immediate child of dir.
func childPath(dir, name, ext string) (string, error) {
	p := filepath.Join(dir, name+ext)
	if !validID(name) || filepath.Dir(p) != filepath.Clean(dir) {
		return "", fmt.Errorf("invalid id %q", name)
	}
	return p, nil
}

func exists(path string) bool {
	_, err := os.Lstat(path)
	return !errors.Is(err, fs.ErrNotExist)
}

// uniqueName returns name, or "name 2", "name 3"… if dir already has
// name+ext.
func uniqueName(dir, name, ext string) string {
	for n, c := 2, name; ; n++ {
		if !exists(filepath.Join(dir, c+ext)) {
			return c
		}
		c = fmt.Sprintf("%s %d", name, n)
	}
}

func listResumes(dir string) ([]summary, error) {
	out := []summary{}
	entries, err := os.ReadDir(dir)
	if errors.Is(err, fs.ErrNotExist) {
		return out, nil
	}
	if err != nil {
		return nil, err
	}
	for _, e := range entries {
		if strings.HasPrefix(e.Name(), ".") || !e.IsDir() {
			continue
		}
		fi, err := os.Stat(filepath.Join(dir, e.Name(), resumeFile))
		if err != nil || !fi.Mode().IsRegular() {
			continue
		}
		starred := exists(filepath.Join(dir, e.Name(), starFile))
		out = append(out, summary{ID: e.Name(), Modified: fi.ModTime(), Starred: starred,
			Applied: appliedDate(filepath.Join(dir, e.Name(), appliedFile))})
	}
	newestFirst(out)
	// Starred, then open, then applied; the sort is stable, so each group
	// stays newest first.
	slices.SortStableFunc(out, func(a, b summary) int {
		return cmp.Compare(listGroup(a), listGroup(b))
	})
	return out, nil
}

func listGroup(s summary) int {
	switch {
	case s.Starred:
		return 0
	case s.Applied == "":
		return 1
	}
	return 2
}

// appliedDate reads an applied marker: its date, the file's own date if it
// holds none, or "" if there is no marker.
func appliedDate(p string) string {
	b, err := os.ReadFile(p)
	if err != nil {
		return ""
	}
	if d := strings.TrimSpace(string(b)); d != "" {
		return d
	}
	if fi, err := os.Stat(p); err == nil {
		return fi.ModTime().Format(time.DateOnly)
	}
	return ""
}

// newFolder creates folder path holding files, keyed by their path in it
// (resume.json and any side files and cover letters).
func newFolder(path string, files map[string][]byte) error {
	if err := os.Mkdir(path, 0o755); err != nil {
		return err
	}
	for name, data := range files {
		p := filepath.Join(path, name)
		err := os.MkdirAll(filepath.Dir(p), 0o755)
		if err == nil {
			err = writeFileAtomic(p, data)
		}
		if err != nil {
			os.RemoveAll(path)
			return err
		}
	}
	return nil
}

// snapshot reads the documents in folder (a resume's, or one of its
// versions'): resume.json and the cover letters, keyed by their path in folder.
func snapshot(folder string) (map[string][]byte, error) {
	letters, err := listLetters(folder)
	if err != nil {
		return nil, err
	}
	names := []string{resumeFile}
	for _, l := range letters {
		names = append(names, filepath.Join(lettersDir, l.ID+".md"))
	}
	files := make(map[string][]byte, len(names))
	for _, name := range names {
		b, err := os.ReadFile(filepath.Join(folder, name))
		if err != nil {
			return nil, err
		}
		files[name] = b
	}
	return files, nil
}

// seed gives a data folder without resumes its first one: the pre-library
// data/resume.json when there is one, else the starter.
func (s *server) seed(dir string) error {
	list, err := listResumes(dir)
	if err != nil || len(list) > 0 {
		return err
	}
	data := starterJSON
	if s.legacyPath != "" {
		b, err := os.ReadFile(s.legacyPath)
		switch {
		case err == nil:
			data = b
		case !errors.Is(err, fs.ErrNotExist):
			return err
		}
	}
	return newFolder(filepath.Join(dir, uniqueName(dir, "Resume", "")), map[string][]byte{resumeFile: data})
}

// parseVersion reads a version id: "<YYYYMMDD-HHMMSS>[-N][ <label>]".
func parseVersion(id string) (version, bool) {
	stamp, label, _ := strings.Cut(id, " ")
	if len(stamp) < len(stampLayout) {
		return version{}, false
	}
	created, err := time.ParseInLocation(stampLayout, stamp[:len(stampLayout)], time.Local)
	if err != nil {
		return version{}, false
	}
	seq := 1
	if rest := stamp[len(stampLayout):]; rest != "" {
		n, err := strconv.Atoi(strings.TrimPrefix(rest, "-"))
		if !strings.HasPrefix(rest, "-") || err != nil || n < 2 {
			return version{}, false
		}
		seq = n
	}
	return version{ID: id, Label: label, Created: created, seq: seq}, true
}

// versionOf describes a version folder from its resume.json; folders not named
// by saveVersion fall back to their name as label and the file's modification time.
func versionOf(id string, fi fs.FileInfo) version {
	if v, ok := parseVersion(id); ok {
		return v
	}
	return version{ID: id, Label: id, Created: fi.ModTime(), seq: 1}
}

func listVersions(rdir string) ([]version, error) {
	out := []version{}
	entries, err := os.ReadDir(filepath.Join(rdir, versionsDir))
	if errors.Is(err, fs.ErrNotExist) {
		return out, nil
	}
	if err != nil {
		return nil, err
	}
	for _, e := range entries {
		name := e.Name()
		if strings.HasPrefix(name, ".") || !e.IsDir() {
			continue
		}
		fi, err := os.Stat(filepath.Join(rdir, versionsDir, name, resumeFile))
		if err != nil || !fi.Mode().IsRegular() {
			continue
		}
		out = append(out, versionOf(name, fi))
	}
	slices.SortFunc(out, func(a, b version) int {
		return cmp.Or(b.Created.Compare(a.Created), cmp.Compare(b.seq, a.seq), strings.Compare(b.ID, a.ID))
	})
	return out, nil
}

// saveVersion snapshots the saved documents in rdir (see snapshot) under
// label, in a folder of its own. It writes no exports (see exportVersion).
func saveVersion(rdir, label string, now time.Time) (version, error) {
	files, err := snapshot(rdir)
	if err != nil {
		return version{}, err
	}
	vdir := filepath.Join(rdir, versionsDir)
	if err := os.MkdirAll(vdir, 0o755); err != nil {
		return version{}, err
	}
	entries, err := os.ReadDir(vdir)
	if err != nil {
		return version{}, err
	}
	taken := func(stamp string) bool {
		return slices.ContainsFunc(entries, func(e fs.DirEntry) bool {
			return e.Name() == stamp || strings.HasPrefix(e.Name(), stamp+" ")
		})
	}
	base := now.Format(stampLayout)
	stamp := base
	for n := 2; taken(stamp); n++ {
		stamp = fmt.Sprintf("%s-%d", base, n)
	}
	id := stamp
	if label = sanitize(label); label != "" {
		id += " " + label
	}
	if err := newFolder(filepath.Join(vdir, id), files); err != nil {
		return version{}, err
	}
	v, _ := parseVersion(id)
	return v, nil
}

// lockDir locks the store, exclusively when write is set, and returns the
// data folder. With no folder chosen it answers 409 and leaves it unlocked.
func (s *server) lockDir(w http.ResponseWriter, write bool) (string, func(), bool) {
	lock, unlock := s.mu.RLock, s.mu.RUnlock
	if write {
		lock, unlock = s.mu.Lock, s.mu.Unlock
	}
	lock()
	if s.dataDir == "" {
		unlock()
		httpError(w, http.StatusConflict, errNoDataDir)
		return "", nil, false
	}
	return s.dataDir, unlock, true
}

// resumeDir returns the folder of resume id, answering 400 for ids that are
// not a plain folder name and 404 for resumes that don't exist.
func resumeDir(w http.ResponseWriter, dir, id string) (string, bool) {
	rdir, err := childPath(dir, id, "")
	if err != nil {
		httpError(w, http.StatusBadRequest, err)
		return "", false
	}
	_, ok := found(w, filepath.Join(rdir, resumeFile), "resume", id)
	return rdir, ok
}

// versionFile returns the snapshot file of version vid of the resume in rdir.
func versionFile(w http.ResponseWriter, rdir, vid string) (string, version, bool) {
	vdir, err := childPath(filepath.Join(rdir, versionsDir), vid, "")
	if err != nil {
		httpError(w, http.StatusBadRequest, err)
		return "", version{}, false
	}
	p := filepath.Join(vdir, resumeFile)
	fi, ok := found(w, p, "version", vid)
	if !ok {
		return "", version{}, false
	}
	return p, versionOf(vid, fi), true
}

// found stats the regular file at path, answering 404 (or 500 for other
// errors) when there is none.
func found(w http.ResponseWriter, path, what, id string) (fs.FileInfo, bool) {
	fi, err := os.Stat(path)
	switch {
	case err == nil && fi.Mode().IsRegular():
		return fi, true
	case err == nil || errors.Is(err, fs.ErrNotExist):
		httpError(w, http.StatusNotFound, fmt.Errorf("no %s %q", what, id))
	default:
		httpError(w, http.StatusInternalServerError, err)
	}
	return nil, false
}

func decodeJSON(r *http.Request, v any) error {
	if err := json.NewDecoder(io.LimitReader(r.Body, maxBody)).Decode(v); err != nil {
		return fmt.Errorf("invalid JSON: %w", err)
	}
	return nil
}

func writeRawJSON(w http.ResponseWriter, status int, data []byte) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	w.Write(data)
}

func serveJSONFile(w http.ResponseWriter, path string) {
	b, err := os.ReadFile(path)
	if err != nil {
		httpError(w, http.StatusInternalServerError, err)
		return
	}
	w.Header().Set("ETag", fileTag(b))
	writeRawJSON(w, http.StatusOK, b)
}

func (s *server) getSettings(w http.ResponseWriter, r *http.Request) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	writeJSON(w, settingsFor(s.dataDir))
}

func (s *server) putSettings(w http.ResponseWriter, r *http.Request) {
	var body struct {
		DataDir string `json:"dataDir"`
	}
	if err := decodeJSON(r, &body); err != nil {
		httpError(w, http.StatusBadRequest, err)
		return
	}
	dir, err := expandDir(body.DataDir)
	if err != nil {
		httpError(w, http.StatusBadRequest, err)
		return
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if err := os.MkdirAll(dir, 0o755); err != nil {
		httpError(w, http.StatusBadRequest, err)
		return
	}
	if err := s.seed(dir); err != nil {
		httpError(w, http.StatusInternalServerError, err)
		return
	}
	if err := migrateLetters(dir); err != nil {
		httpError(w, http.StatusInternalServerError, err)
		return
	}
	if err := saveConfig(s.configPath, config{DataDir: dir}); err != nil {
		httpError(w, http.StatusInternalServerError, err)
		return
	}
	s.dataDir = dir
	writeJSON(w, settingsFor(dir))
}

func (s *server) listResumes(w http.ResponseWriter, r *http.Request) {
	dir, unlock, ok := s.lockDir(w, false)
	if !ok {
		return
	}
	defer unlock()
	list, err := listResumes(dir)
	if err != nil {
		httpError(w, http.StatusInternalServerError, err)
		return
	}
	writeJSON(w, list)
}

func (s *server) createResume(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Name    string          `json:"name"`
		From    string          `json:"from"`
		Version string          `json:"version"`
		Doc     json.RawMessage `json:"doc"` // an imported resume
	}
	if err := decodeJSON(r, &body); err != nil {
		httpError(w, http.StatusBadRequest, err)
		return
	}
	files := map[string][]byte{resumeFile: starterJSON}
	var unknownTemplate string
	if body.Doc != nil {
		if body.From != "" || body.Version != "" {
			httpError(w, http.StatusBadRequest, errors.New("an imported resume is not a copy"))
			return
		}
		doc, unknown, err := s.importedResume(body.Doc)
		if err != nil {
			httpError(w, http.StatusBadRequest, err)
			return
		}
		files[resumeFile] = doc
		unknownTemplate = unknown
	}
	dir, unlock, ok := s.lockDir(w, true)
	if !ok {
		return
	}
	defer unlock()

	switch {
	case body.From != "":
		rdir, ok := resumeDir(w, dir, body.From)
		if !ok {
			return
		}
		src := rdir
		if body.Version != "" {
			p, _, ok := versionFile(w, rdir, body.Version)
			if !ok {
				return
			}
			src = filepath.Dir(p)
		}
		var err error
		if files, err = snapshot(src); err != nil {
			httpError(w, http.StatusInternalServerError, err)
			return
		}
		// A version with neither cover letters nor an additional folder (where
		// supervisors were kept) was saved before versions included them, so it
		// gets the current letters.
		if src != rdir && !exists(filepath.Join(src, additionalDir)) && !exists(filepath.Join(src, lettersDir)) {
			current, err := snapshot(rdir)
			if err != nil {
				httpError(w, http.StatusInternalServerError, err)
				return
			}
			current[resumeFile] = files[resumeFile]
			files = current
		}
	case body.Version != "":
		httpError(w, http.StatusBadRequest, errors.New("a version needs the resume it is from"))
		return
	}
	id := uniqueName(dir, sanitizeName(body.Name), "")
	if err := newFolder(filepath.Join(dir, id), files); err != nil {
		httpError(w, http.StatusInternalServerError, err)
		return
	}
	writeJSONStatus(w, http.StatusCreated, struct {
		ID              string `json:"id"`
		UnknownTemplate string `json:"unknownTemplate,omitempty"` // dropped from an imported resume
	}{id, unknownTemplate})
}

// importedResume checks an imported resume as a save does, and indents it.
// Style settings it lacks come from the starter's, so a file without a style
// gets the Classic template. A template this build doesn't have gives way to
// Classic too; unknown is its id.
func (s *server) importedResume(raw []byte) (doc []byte, unknown string, err error) {
	var top map[string]json.RawMessage
	if err := json.Unmarshal(raw, &top); err != nil {
		return nil, "", fmt.Errorf("invalid resume JSON: %w", err)
	}
	if top != nil {
		var style map[string]json.RawMessage
		if v, ok := top["style"]; ok {
			if err := json.Unmarshal(v, &style); err != nil {
				return nil, "", fmt.Errorf("invalid resume style: %w", err)
			}
		}
		// A template that isn't a string fails decodeDoc below.
		var template string
		if json.Unmarshal(style["template"], &template) == nil {
			if _, err := s.template(template); err != nil {
				delete(style, "template")
				unknown = template
			}
		}
		var starter struct{ Style map[string]json.RawMessage }
		if err := json.Unmarshal(starterJSON, &starter); err != nil {
			return nil, "", err
		}
		changed := style == nil || unknown != "" // style missing or null
		if style == nil {
			style = make(map[string]json.RawMessage, len(starter.Style))
		}
		for k, v := range starter.Style {
			if _, ok := style[k]; !ok {
				style[k] = v
				changed = true
			}
		}
		if changed {
			if top["style"], err = encodeJSON(style); err != nil {
				return nil, "", err
			}
			if raw, err = encodeJSON(top); err != nil {
				return nil, "", err
			}
		}
	}
	if _, err := decodeDoc(raw); err != nil {
		return nil, "", err
	}
	doc, err = indentJSON(raw)
	return doc, unknown, err
}

// encodeJSON marshals v without escaping <, > and &, which resume text uses.
func encodeJSON(v any) ([]byte, error) {
	var buf bytes.Buffer
	enc := json.NewEncoder(&buf)
	enc.SetEscapeHTML(false)
	err := enc.Encode(v)
	return bytes.TrimSuffix(buf.Bytes(), []byte("\n")), err
}

func (s *server) getResume(w http.ResponseWriter, r *http.Request) {
	dir, unlock, ok := s.lockDir(w, false)
	if !ok {
		return
	}
	defer unlock()
	if rdir, ok := resumeDir(w, dir, r.PathValue("id")); ok {
		serveJSONFile(w, filepath.Join(rdir, resumeFile))
	}
}

func (s *server) putResume(w http.ResponseWriter, r *http.Request) {
	raw, _, err := readDoc(r)
	if err != nil {
		httpError(w, http.StatusBadRequest, err)
		return
	}
	s.writeResumeFile(w, r, resumeFile, raw)
}

// writeResumeFile saves raw JSON, indented, as file name (a path relative to
// the folder, created as needed) of the resume in the URL.
func (s *server) writeResumeFile(w http.ResponseWriter, r *http.Request, name string, raw []byte) {
	pretty, err := indentJSON(raw)
	if err != nil {
		httpError(w, http.StatusBadRequest, err)
		return
	}

	dir, unlock, ok := s.lockDir(w, true)
	if !ok {
		return
	}
	defer unlock()
	rdir, ok := resumeDir(w, dir, r.PathValue("id"))
	if !ok {
		return
	}
	p := filepath.Join(rdir, name)
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		httpError(w, http.StatusInternalServerError, err)
		return
	}
	writeUnchanged(w, r, p, pretty)
}

// readObject reads the request body as document name, whose content is up to
// the editor; it only has to be a JSON object.
func readObject(w http.ResponseWriter, r *http.Request, name string) ([]byte, bool) {
	raw, err := io.ReadAll(io.LimitReader(r.Body, maxBody))
	if err != nil {
		httpError(w, http.StatusBadRequest, err)
		return nil, false
	}
	var obj map[string]json.RawMessage
	if err := json.Unmarshal(raw, &obj); err != nil || obj == nil {
		httpError(w, http.StatusBadRequest, fmt.Errorf("%s needs a JSON object", filepath.Base(name)))
		return nil, false
	}
	return raw, true
}

// getShared serves name, a file in the data folder shared by every resume
// (profile.json, references.json). Until one is saved it reads as what legacy
// builds from where it used to be kept; its ETag is a missing file's either way.
func (s *server) getShared(name string, legacy func(dir string) ([]byte, error)) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		dir, unlock, ok := s.lockDir(w, false)
		if !ok {
			return
		}
		defer unlock()
		b, err := os.ReadFile(filepath.Join(dir, name))
		w.Header().Set("ETag", fileTag(b))
		if errors.Is(err, fs.ErrNotExist) {
			b, err = legacy(dir)
		}
		if err != nil {
			httpError(w, http.StatusInternalServerError, err)
			return
		}
		writeRawJSON(w, http.StatusOK, b)
	}
}

// putShared saves name, a file in the data folder shared by every resume.
func (s *server) putShared(name string) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		raw, ok := readObject(w, r, name)
		if !ok {
			return
		}
		pretty, err := indentJSON(raw)
		if err != nil {
			httpError(w, http.StatusBadRequest, err)
			return
		}
		dir, unlock, ok := s.lockDir(w, true)
		if !ok {
			return
		}
		defer unlock()
		writeUnchanged(w, r, filepath.Join(dir, name), pretty)
	}
}

// legacyProfile is the most recently changed additional/contact.json of the
// resumes in dir, or {} without one.
func legacyProfile(dir string) ([]byte, error) {
	paths, err := filepath.Glob(filepath.Join(dir, "*", additionalDir, "contact.json"))
	if err != nil {
		return nil, err
	}
	newest, at := "", time.Time{}
	for _, p := range paths {
		if fi, err := os.Stat(p); err == nil && fi.ModTime().After(at) {
			newest, at = p, fi.ModTime()
		}
	}
	if newest == "" {
		return []byte("{}\n"), nil
	}
	return os.ReadFile(newest)
}

// legacyReferences merges the additional/supervisors.json files resumes used
// to keep, one reference per name (or, for a job with no one named yet, per
// job), preferring the most recently changed file; {"references": []} without any.
func legacyReferences(dir string) ([]byte, error) {
	paths, err := filepath.Glob(filepath.Join(dir, "*", additionalDir, "supervisors.json"))
	if err != nil {
		return nil, err
	}
	changed := make(map[string]time.Time, len(paths))
	for _, p := range paths {
		if fi, err := os.Stat(p); err == nil {
			changed[p] = fi.ModTime()
		}
	}
	slices.SortFunc(paths, func(a, b string) int { return changed[b].Compare(changed[a]) })
	refs := []map[string]any{}
	seen := map[string]bool{}
	for _, p := range paths {
		var f struct {
			Supervisors []map[string]any `json:"supervisors"`
		}
		b, err := os.ReadFile(p)
		if err != nil {
			return nil, err
		}
		if json.Unmarshal(b, &f) != nil {
			continue // a broken old file has nothing to offer
		}
		for _, sup := range f.Supervisors {
			name, _ := sup["name"].(string)
			job, _ := sup["job"].(string)
			key := "name:" + strings.ToLower(strings.Join(strings.Fields(name), " "))
			if name == "" {
				key = "job:" + job
			}
			if key == "job:" || seen[key] {
				continue
			}
			seen[key] = true
			sup["organization"] = job
			delete(sup, "job")
			delete(sup, "entryId")
			refs = append(refs, sup)
		}
	}
	raw, err := json.Marshal(map[string]any{"references": refs})
	if err != nil {
		return nil, err
	}
	return indentJSON(raw)
}

func (s *server) renameResume(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Name string `json:"name"`
	}
	if err := decodeJSON(r, &body); err != nil {
		httpError(w, http.StatusBadRequest, err)
		return
	}
	if strings.TrimSpace(body.Name) == "" {
		httpError(w, http.StatusBadRequest, errors.New("the name is empty"))
		return
	}
	dir, unlock, ok := s.lockDir(w, true)
	if !ok {
		return
	}
	defer unlock()
	id := r.PathValue("id")
	rdir, ok := resumeDir(w, dir, id)
	if !ok {
		return
	}
	newID := sanitizeName(body.Name)
	if newID != id {
		target := filepath.Join(dir, newID)
		// On case-insensitive file systems a change of case finds the
		// resume itself, which is not a conflict.
		if tfi, err := os.Lstat(target); err == nil {
			if sfi, err := os.Lstat(rdir); err != nil || !os.SameFile(sfi, tfi) {
				httpError(w, http.StatusConflict, fmt.Errorf("a resume named %q already exists", newID))
				return
			}
		} else if !errors.Is(err, fs.ErrNotExist) {
			httpError(w, http.StatusInternalServerError, err)
			return
		}
		if err := os.Rename(rdir, target); err != nil {
			httpError(w, http.StatusInternalServerError, err)
			return
		}
	}
	writeJSON(w, map[string]string{"id": newID})
}

// setMarker sets (PUT) or clears (DELETE) a marker file in a resume's folder:
// the star, or the applied status. The applied marker holds the date from
// the body {"date":"YYYY-MM-DD"}, today if there is none.
func (s *server) setMarker(file string) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		var content []byte
		if r.Method == http.MethodPut && file == appliedFile {
			var body struct {
				Date string `json:"date"`
			}
			if r.ContentLength != 0 {
				if err := decodeJSON(r, &body); err != nil {
					httpError(w, http.StatusBadRequest, err)
					return
				}
			}
			if body.Date == "" {
				body.Date = time.Now().Format(time.DateOnly)
			} else if _, err := time.Parse(time.DateOnly, body.Date); err != nil {
				httpError(w, http.StatusBadRequest, fmt.Errorf("date %q is not YYYY-MM-DD", body.Date))
				return
			}
			content = []byte(body.Date + "\n")
		}
		s.writeMarker(w, r, file, content)
	}
}

func (s *server) writeMarker(w http.ResponseWriter, r *http.Request, file string, content []byte) {
	dir, unlock, ok := s.lockDir(w, true)
	if !ok {
		return
	}
	defer unlock()
	rdir, ok := resumeDir(w, dir, r.PathValue("id"))
	if !ok {
		return
	}
	p := filepath.Join(rdir, file)
	var err error
	if r.Method == http.MethodPut {
		err = os.WriteFile(p, content, 0o644)
	} else if err = os.Remove(p); errors.Is(err, fs.ErrNotExist) {
		err = nil
	}
	if err != nil {
		httpError(w, http.StatusInternalServerError, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (s *server) deleteResume(w http.ResponseWriter, r *http.Request) {
	dir, unlock, ok := s.lockDir(w, true)
	if !ok {
		return
	}
	defer unlock()
	id := r.PathValue("id")
	rdir, ok := resumeDir(w, dir, id)
	if !ok {
		return
	}
	trash := filepath.Join(dir, trashDir)
	if err := os.MkdirAll(trash, 0o755); err != nil {
		httpError(w, http.StatusInternalServerError, err)
		return
	}
	name := id + " " + time.Now().Format(stampLayout)
	target := filepath.Join(trash, name)
	for n := 2; exists(target); n++ {
		target = filepath.Join(trash, fmt.Sprintf("%s-%d", name, n))
	}
	if err := os.Rename(rdir, target); err != nil {
		httpError(w, http.StatusInternalServerError, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (s *server) listVersions(w http.ResponseWriter, r *http.Request) {
	dir, unlock, ok := s.lockDir(w, false)
	if !ok {
		return
	}
	defer unlock()
	rdir, ok := resumeDir(w, dir, r.PathValue("id"))
	if !ok {
		return
	}
	list, err := listVersions(rdir)
	if err != nil {
		httpError(w, http.StatusInternalServerError, err)
		return
	}
	writeJSON(w, list)
}

func (s *server) createVersion(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Label string `json:"label"`
	}
	if err := decodeJSON(r, &body); err != nil {
		httpError(w, http.StatusBadRequest, err)
		return
	}
	dir, unlock, ok := s.lockDir(w, true)
	if !ok {
		return
	}
	defer unlock()
	rdir, ok := resumeDir(w, dir, r.PathValue("id"))
	if !ok {
		return
	}
	v, err := saveVersion(rdir, body.Label, time.Now())
	if err != nil {
		httpError(w, http.StatusInternalServerError, err)
		return
	}
	res := syncResult{Written: []string{}, Failed: []syncFailure{}}
	s.exportVersion(r.Context(), rdir, v.ID, &res)
	// The snapshot is kept when an export fails; Sync files retries it.
	writeJSONStatus(w, http.StatusCreated, struct {
		version
		Failed []syncFailure `json:"failed"`
	}{v, res.Failed})
}

func (s *server) getVersion(w http.ResponseWriter, r *http.Request) {
	dir, unlock, ok := s.lockDir(w, false)
	if !ok {
		return
	}
	defer unlock()
	rdir, ok := resumeDir(w, dir, r.PathValue("id"))
	if !ok {
		return
	}
	if p, _, ok := versionFile(w, rdir, r.PathValue("vid")); ok {
		serveJSONFile(w, p)
	}
}

func (s *server) restoreVersion(w http.ResponseWriter, r *http.Request) {
	dir, unlock, ok := s.lockDir(w, true)
	if !ok {
		return
	}
	defer unlock()
	rdir, ok := resumeDir(w, dir, r.PathValue("id"))
	if !ok {
		return
	}
	p, v, ok := versionFile(w, rdir, r.PathValue("vid"))
	if !ok {
		return
	}
	data, err := os.ReadFile(p)
	if err != nil {
		httpError(w, http.StatusInternalServerError, err)
		return
	}
	what := v.Label
	if what == "" {
		what = v.Created.Format("Jan 2 2006 3.04 PM")
	}
	backup, err := saveVersion(rdir, "Before restoring "+what, time.Now())
	if err != nil {
		httpError(w, http.StatusInternalServerError, err)
		return
	}
	res := syncResult{Written: []string{}, Failed: []syncFailure{}}
	s.exportVersion(r.Context(), rdir, backup.ID, &res)
	for _, f := range res.Failed {
		log.Printf("exporting %s: %s", f.File, f.Error)
	}
	if err := writeFileAtomic(filepath.Join(rdir, resumeFile), data); err != nil {
		httpError(w, http.StatusInternalServerError, err)
		return
	}
	writeRawJSON(w, http.StatusOK, data)
}

func (s *server) deleteVersion(w http.ResponseWriter, r *http.Request) {
	dir, unlock, ok := s.lockDir(w, true)
	if !ok {
		return
	}
	defer unlock()
	rdir, ok := resumeDir(w, dir, r.PathValue("id"))
	if !ok {
		return
	}
	p, _, ok := versionFile(w, rdir, r.PathValue("vid"))
	if !ok {
		return
	}
	// The version's folder holds its snapshot and the exports written by sync.
	if err := os.RemoveAll(filepath.Dir(p)); err != nil {
		httpError(w, http.StatusInternalServerError, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}
