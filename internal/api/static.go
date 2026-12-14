package api

import (
	"net/http"
	"os"
	"path/filepath"
	"strings"
)

func spaHandler(root string) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/api" || strings.HasPrefix(r.URL.Path, "/api/") {
			problem(w, http.StatusNotFound, "endpoint not found")
			return
		}
		if root == "" {
			problem(w, http.StatusNotFound, "frontend is not built")
			return
		}
		absRoot, err := filepath.Abs(root)
		if err != nil {
			problem(w, http.StatusNotFound, "frontend is not built")
			return
		}

		relPath := strings.TrimPrefix(filepath.Clean(filepath.FromSlash(r.URL.Path)), string(filepath.Separator))
		if relPath != "" && relPath != "." {
			candidate := filepath.Join(absRoot, relPath)
			if rel, relErr := filepath.Rel(absRoot, candidate); relErr == nil &&
				rel != ".." &&
				!strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
				if info, statErr := os.Stat(candidate); statErr == nil && !info.IsDir() {
					if strings.HasPrefix(r.URL.Path, "/assets/") {
						w.Header().Set("Cache-Control", "public, max-age=31536000, immutable")
					}
					http.ServeFile(w, r, candidate)
					return
				}
			}
		}

		index := filepath.Join(absRoot, "index.html")
		info, err := os.Stat(index)
		if err != nil || info.IsDir() {
			problem(w, http.StatusNotFound, "page not found")
			return
		}
		file, err := os.Open(index)
		if err != nil {
			problem(w, http.StatusNotFound, "page not found")
			return
		}
		defer file.Close()
		w.Header().Set("Cache-Control", "no-cache")
		http.ServeContent(w, r, "index.html", info.ModTime(), file)
	})
}
