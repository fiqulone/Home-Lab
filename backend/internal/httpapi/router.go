package httpapi

import (
	"io/fs"
	"net/http"
	"strings"

	"homelabs/internal/httpapi/middleware"
	"homelabs/internal/platform/assets"
)

func Router() http.Handler {
	root, err := fs.Sub(assets.Files, "dist")
	if err != nil {
		panic(err)
	}
	static := http.FileServerFS(root)
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		middleware.Headers(w)
		path := r.URL.Path
		if path == "/lab" || strings.HasPrefix(path, "/lab/") {
			failure(w, http.StatusNotFound, "NOT_FOUND", "Endpoint tidak ditemukan")
			return
		}
		if r.Method != http.MethodGet && r.Method != http.MethodHead {
			w.Header().Set("Allow", "GET, HEAD")
			w.WriteHeader(http.StatusMethodNotAllowed)
			return
		}
		if strings.HasPrefix(path, "/assets/") {
			if strings.HasSuffix(path, ".mjs") {
				w.Header().Set("Content-Type", "text/javascript")
			}
			file, err := fs.Stat(root, path[1:])
			if err != nil || file.IsDir() {
				http.NotFound(w, r)
				return
			}
		} else {
			r = r.Clone(r.Context())
			r.URL.Path = "/"
		}
		static.ServeHTTP(w, r)
	})
}
