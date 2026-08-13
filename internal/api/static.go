package api

import (
	"net/http"
	"os"
	"path/filepath"
	"strings"
)

func spaHandler(root string) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if root == "" {
			problem(w, http.StatusNotFound, "frontend is not built")
			return
		}
		clean := strings.TrimPrefix(filepath.Clean(r.URL.Path), string(filepath.Separator))
		candidate := filepath.Join(root, clean)
		if info, err := os.Stat(candidate); err == nil && !info.IsDir() {
			http.ServeFile(w, r, candidate)
			return
		}
		if info, err := os.Stat(candidate + ".html"); err == nil && !info.IsDir() {
			http.ServeFile(w, r, candidate+".html")
			return
		}
		index := filepath.Join(root, "index.html")
		if _, err := os.Stat(index); err != nil {
			problem(w, http.StatusNotFound, "page not found")
			return
		}
		http.ServeFile(w, r, index)
	})
}
