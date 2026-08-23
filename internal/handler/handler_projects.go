package handler

import (
	"net/http"
	"strings"

	"opensource-hub/internal/domain"
	"opensource-hub/internal/middleware"
	"opensource-hub/internal/service"
)

func (h *Handler) listProjects(w http.ResponseWriter, r *http.Request) {
	query := r.URL.Query()
	projects := h.projects.List(middleware.UserID(r.Context()), service.ProjectFilter{
		Query: query.Get("q"), Status: query.Get("status"),
		Language: query.Get("language"), Tag: query.Get("tag"),
	})
	writeJSON(w, http.StatusOK, map[string]any{"items": projects, "total": len(projects)})
}

func (h *Handler) createProject(w http.ResponseWriter, r *http.Request) {
	var input domain.Repository
	if !decodeJSON(w, r, &input) {
		return
	}
	project, err := h.projects.Create(middleware.UserID(r.Context()), input)
	if err != nil {
		writeServiceError(w, err)
		return
	}
	writeJSON(w, http.StatusCreated, project)
}

func (h *Handler) projectAction(w http.ResponseWriter, r *http.Request, path string) {
	parts := strings.Split(strings.Trim(path, "/"), "/")
	if len(parts) == 0 || parts[0] == "" {
		writeError(w, http.StatusNotFound, "项目不存在")
		return
	}
	id, userID := parts[0], middleware.UserID(r.Context())
	if len(parts) == 2 {
		switch {
		case parts[1] == "sync" && r.Method == http.MethodPost:
			project, err := h.syncer.Sync(userID, id)
			if err != nil {
				// 手动同步失败丢给 worker 异步重试，请求保持快速。
				h.syncer.EnqueueRetry(userID, id)
				writeServiceError(w, err)
				return
			}
			writeJSON(w, http.StatusOK, project)
			return
		case parts[1] == "pin" && r.Method == http.MethodPost:
			project, err := h.projects.Pin(userID, id)
			if err != nil {
				writeServiceError(w, err)
				return
			}
			writeJSON(w, http.StatusOK, project)
			return
		case parts[1] == "order" && r.Method == http.MethodPost:
			var input struct {
				Direction string `json:"direction"`
			}
			if !decodeJSON(w, r, &input) {
				return
			}
			project, err := h.projects.Move(userID, id, input.Direction)
			if err != nil {
				writeServiceError(w, err)
				return
			}
			writeJSON(w, http.StatusOK, project)
			return
		case parts[1] == "sync-logs" && r.Method == http.MethodGet:
			logs := h.syncer.Logs(userID, id, 50)
			writeJSON(w, http.StatusOK, map[string]any{"items": logs, "total": len(logs)})
			return
		}
	}
	switch r.Method {
	case http.MethodGet:
		project, err := h.projects.Get(userID, id)
		if err != nil {
			writeServiceError(w, err)
			return
		}
		writeJSON(w, http.StatusOK, project)
	case http.MethodPut:
		var input domain.Repository
		if !decodeJSON(w, r, &input) {
			return
		}
		input = input.NormalizeOptionalCollections()
		project, err := h.projects.Update(userID, id, input)
		if err != nil {
			writeServiceError(w, err)
			return
		}
		writeJSON(w, http.StatusOK, project)
	case http.MethodDelete:
		if err := h.projects.Delete(userID, id); err != nil {
			writeServiceError(w, err)
			return
		}
		writeJSON(w, http.StatusOK, map[string]bool{"deleted": true})
	default:
		writeError(w, http.StatusMethodNotAllowed, "不支持的操作")
	}
}

func (h *Handler) importGitHub(w http.ResponseWriter, r *http.Request) {
	var input struct {
		Username string `json:"username"`
	}
	if !decodeJSON(w, r, &input) {
		return
	}
	projects, err := h.syncer.Import(middleware.UserID(r.Context()), "github", input.Username)
	if err != nil {
		writeServiceError(w, err)
		return
	}
	writeJSON(w, http.StatusCreated, map[string]any{"items": projects, "total": len(projects)})
}

func (h *Handler) importGitee(w http.ResponseWriter, r *http.Request) {
	var input struct {
		Username string `json:"username"`
	}
	if !decodeJSON(w, r, &input) {
		return
	}
	projects, err := h.syncer.Import(middleware.UserID(r.Context()), "gitee", input.Username)
	if err != nil {
		writeServiceError(w, err)
		return
	}
	writeJSON(w, http.StatusCreated, map[string]any{"items": projects, "total": len(projects)})
}
