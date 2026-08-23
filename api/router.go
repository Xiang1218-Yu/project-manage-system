package api

import (
	"io/fs"
	"net/http"
	"strings"

	"opensource-hub/internal/handler"
	"opensource-hub/internal/middleware"
	"opensource-hub/pkg/auth"
)

func NewRouter(h *handler.Handler, tokens *auth.TokenManager, staticFS fs.FS) http.Handler {
	apiHandler := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		path := strings.TrimPrefix(r.URL.Path, "/api/v1/")
		public := strings.HasPrefix(path, "auth/") || strings.HasPrefix(path, "page/")
		if public {
			w.Header().Set("Cache-Control", "public, max-age=600")
			h.API(w, r)
			return
		}
		middleware.RequireAuth(tokens, http.HandlerFunc(h.API)).ServeHTTP(w, r)
	})
	mux := http.NewServeMux()
	mux.Handle("/api/v1/", apiHandler)
	// 公开页 SSR / 徽标 / 详情（比 / 文件服务器更具体，故优先匹配）。
	mux.HandleFunc("/u/{username}/p/{projectID}", h.PublicProjectSSR)
	mux.HandleFunc("/u/{username}", h.PublicPageSSR)
	mux.HandleFunc("/badge/{username}", h.BadgeSVG)
	// 旧路径 ?user=name 301 跳转到 SSR 公开页，利于 SEO。
	mux.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/" && r.URL.Query().Has("user") {
			target := "/u/" + r.URL.Query().Get("user")
			http.Redirect(w, r, target, http.StatusMovedPermanently)
			return
		}
		http.FileServer(http.FS(staticFS)).ServeHTTP(w, r)
	})
	return middleware.Logging(middleware.CORS(mux))
}
