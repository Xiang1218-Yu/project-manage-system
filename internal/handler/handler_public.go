package handler

import (
	"net/http"
	"net/url"
	"strings"

	"opensource-hub/internal/service"
)

func (h *Handler) publicPage(w http.ResponseWriter, r *http.Request, username string) {
	username, _ = url.PathUnescape(username)
	if h.page != nil {
		data, err := h.page.PageJSON(username)
		if err != nil {
			writeServiceError(w, err)
			return
		}
		writeJSON(w, http.StatusOK, data)
		return
	}
	user, err := h.auth.UserByUsername(username)
	if err != nil {
		writeServiceError(w, err)
		return
	}
	projects := h.projects.List(user.ID, service.ProjectFilter{})
	stats := h.stats.Build("")
	response := map[string]any{"user": user, "projects": projects, "stats": stats}
	writeJSON(w, http.StatusOK, response)
}

// PublicPageSSR 渲染服务端 HTML 公开页。
func (h *Handler) PublicPageSSR(w http.ResponseWriter, r *http.Request) {
	if h.page == nil {
		http.NotFound(w, r)
		return
	}
	h.page.RenderHTML(w, r.PathValue("username"))
}

// PublicProjectSSR 渲染服务端 HTML 项目详情页。
func (h *Handler) PublicProjectSSR(w http.ResponseWriter, r *http.Request) {
	if h.page == nil {
		http.NotFound(w, r)
		return
	}
	h.page.ProjectDetail(w, r.PathValue("username"), r.PathValue("projectID"))
}

// BadgeSVG 输出个人开源徽标 SVG。
func (h *Handler) BadgeSVG(w http.ResponseWriter, r *http.Request) {
	if h.page == nil {
		http.NotFound(w, r)
		return
	}
	// 去掉可能的 .svg 后缀再查用户。
	username := strings.TrimSuffix(r.PathValue("username"), ".svg")
	h.page.Badge(w, username)
}
