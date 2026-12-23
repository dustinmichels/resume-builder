package main

import (
	"net/http"
	"os/exec"
	"path/filepath"
	"runtime"
)

// reveal opens a resume's folder in the system file manager (Finder on macOS).
func (s *server) reveal(w http.ResponseWriter, r *http.Request) {
	dir, unlock, ok := s.lockDir(w, false)
	if !ok {
		return
	}
	defer unlock()
	rdir, ok := resumeDir(w, dir, r.PathValue("id"))
	if !ok {
		return
	}
	cmd := openCommand(rdir)
	if err := cmd.Start(); err != nil {
		httpError(w, http.StatusInternalServerError, err)
		return
	}
	// The file manager outlives the request; reap the launcher when it exits.
	go cmd.Wait()
	w.WriteHeader(http.StatusNoContent)
}

// revealCommand shows a file selected in its folder in the system file
// manager; elsewhere than macOS and Windows, it opens the folder.
func revealCommand(file string) *exec.Cmd {
	switch runtime.GOOS {
	case "darwin":
		return exec.Command("open", "-R", file)
	case "windows":
		return exec.Command("explorer", "/select,"+file)
	default:
		return exec.Command("xdg-open", filepath.Dir(file))
	}
}

// openCommand opens a folder or URL with the system's default handler.
func openCommand(target string) *exec.Cmd {
	switch runtime.GOOS {
	case "darwin":
		return exec.Command("open", target)
	case "windows":
		return exec.Command("explorer", target)
	default:
		return exec.Command("xdg-open", target)
	}
}
