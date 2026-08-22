package handler

import (
	"encoding/json"
	"errors"
	"net/http"
	"strings"

	"opensource-hub/internal/domain"
	"opensource-hub/internal/middleware"
	"opensource-hub/internal/repository"
	"opensource-hub/internal/service"
)

type Handler struct {
	auth     *service.AuthService
	projects *service.ProjectService
	stats    *service.StatsService
	syncer   *service.SyncService
	page     *service.PageService
}

func New(auth *service.AuthService, projects *service.ProjectService, stats *service.StatsService, syncer *service.SyncService) *Handler {
	return &Handler{auth: auth, projects: projects, stats: stats, syncer: syncer}
}

// SetPageService 注入公开页服务（SSR/徽标/详情）。允许为空以兼容未配置 SSR 的场景。
func (h *Handler) SetPageService(page *service.PageService) {
	h.page = page
}

func (h *Handler) API(w http.ResponseWriter, r *http.Request) {
	path := strings.Trim(strings.TrimPrefix(r.URL.Path, "/api/v1/"), "/")
	switch {
	case path == "auth/register" && r.Method == http.MethodPost:
		h.register(w, r)
	case path == "auth/login" && r.Method == http.MethodPost:
		h.login(w, r)
	case path == "profile" && r.Method == http.MethodGet:
		h.profile(w, r)
	case path == "profile" && r.Method == http.MethodPut:
		h.updateProfile(w, r)
	case path == "repos" && r.Method == http.MethodGet:
		h.listProjects(w, r)
	case path == "repos" && r.Method == http.MethodPost:
		h.createProject(w, r)
	case path == "repos/github/import" && r.Method == http.MethodPost:
		h.importGitHub(w, r)
	case path == "repos/gitee/import" && r.Method == http.MethodPost:
		h.importGitee(w, r)
	case path == "profile/password" && r.Method == http.MethodPost:
		h.changePassword(w, r)
	case path == "auth/password/reset/request" && r.Method == http.MethodPost:
		h.requestReset(w, r)
	case path == "auth/password/reset" && r.Method == http.MethodPost:
		h.resetPassword(w, r)
	case strings.HasPrefix(path, "repos/"):
		h.projectAction(w, r, strings.TrimPrefix(path, "repos/"))
	case path == "stats" && r.Method == http.MethodGet:
		h.statsResponse(w, r)
	case path == "tags" && r.Method == http.MethodGet:
		h.tags(w, r)
	case path == "sync-logs" && r.Method == http.MethodGet:
		logs := h.syncer.Logs(middleware.UserID(r.Context()), "", 50)
		writeJSON(w, http.StatusOK, map[string]any{"items": logs, "total": len(logs)})
	case strings.HasPrefix(path, "page/") && r.Method == http.MethodGet:
		h.publicPage(w, r, strings.TrimPrefix(path, "page/"))
	default:
		writeError(w, http.StatusNotFound, "接口不存在")
	}
}

func (h *Handler) register(w http.ResponseWriter, r *http.Request) {
	var input struct {
		Username string `json:"username"`
		Email    string `json:"email"`
		Password string `json:"password"`
	}
	if !decodeJSON(w, r, &input) {
		return
	}
	user, token, err := h.auth.Register(input.Username, input.Email, input.Password)
	if err != nil {
		writeServiceError(w, err)
		return
	}
	writeJSON(w, http.StatusCreated, map[string]any{"user": user, "token": token})
}

func (h *Handler) login(w http.ResponseWriter, r *http.Request) {
	var input struct {
		Identifier string `json:"identifier"`
		Password   string `json:"password"`
	}
	if !decodeJSON(w, r, &input) {
		return
	}
	user, token, err := h.auth.Login(input.Identifier, input.Password)
	if err != nil {
		writeServiceError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"user": user, "token": token})
}

func (h *Handler) profile(w http.ResponseWriter, r *http.Request) {
	userID := strings.TrimSpace(middleware.UserID(r.Context()))
	if userID == "" {
		writeError(w, http.StatusUnauthorized, "未登录")
		return
	}
	user, err := h.auth.User(userID)
	if err != nil {
		writeServiceError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, user)
}

func (h *Handler) updateProfile(w http.ResponseWriter, r *http.Request) {
	var input domain.User
	if !decodeJSON(w, r, &input) {
		return
	}
	user, err := h.auth.UpdateProfile(middleware.UserID(r.Context()), input)
	if err != nil {
		writeServiceError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, user)
}

func (h *Handler) statsResponse(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, h.stats.Build(middleware.UserID(r.Context())))
}

func (h *Handler) tags(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, map[string]any{"items": h.projects.Tags(middleware.UserID(r.Context()))})
}

func (h *Handler) changePassword(w http.ResponseWriter, r *http.Request) {
	var input struct {
		CurrentPassword string `json:"current_password"`
		NewPassword     string `json:"new_password"`
	}
	if !decodeJSON(w, r, &input) {
		return
	}
	user, err := h.auth.ChangePassword(middleware.UserID(r.Context()), input.CurrentPassword, input.NewPassword)
	if err != nil {
		writeServiceError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, user)
}

func (h *Handler) requestReset(w http.ResponseWriter, r *http.Request) {
	var input struct {
		Email string `json:"email"`
	}
	if !decodeJSON(w, r, &input) {
		return
	}
	token, _ := h.auth.RequestPasswordReset(input.Email)
	// 永远返回 200 requested:true，避免泄露邮箱是否存在（防用户枚举）。
	// 仅在开发态（OPENFOLIO_RESET_ALLOW=1）返回 token。
	response := map[string]any{"requested": true}
	if token != "" {
		response["token"] = token
	}
	writeJSON(w, http.StatusOK, response)
}

func (h *Handler) resetPassword(w http.ResponseWriter, r *http.Request) {
	var input struct {
		Token       string `json:"token"`
		NewPassword string `json:"new_password"`
	}
	if !decodeJSON(w, r, &input) {
		return
	}
	user, token, err := h.auth.ResetPassword(input.Token, input.NewPassword)
	if err != nil {
		writeServiceError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"user": user, "token": token})
}

func decodeJSON(w http.ResponseWriter, r *http.Request, target any) bool {
	defer r.Body.Close()
	if err := json.NewDecoder(r.Body).Decode(target); err != nil {
		writeError(w, http.StatusBadRequest, "请求数据格式错误")
		return false
	}
	return true
}

func writeJSON(w http.ResponseWriter, status int, value any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(value)
}

func writeError(w http.ResponseWriter, status int, message string) {
	writeJSON(w, status, map[string]string{"error": message})
}

func writeServiceError(w http.ResponseWriter, err error) {
	switch {
	case errors.Is(err, service.ErrInvalidInput):
		writeError(w, http.StatusBadRequest, "输入内容不完整或不合法")
	case errors.Is(err, service.ErrConflict):
		writeError(w, http.StatusConflict, "用户名或邮箱已存在")
	case errors.Is(err, service.ErrUnauthorized):
		writeError(w, http.StatusUnauthorized, "账号或密码错误")
	case errors.Is(err, repository.ErrNotFound):
		writeError(w, http.StatusNotFound, "资源不存在")
	default:
		writeError(w, http.StatusBadGateway, err.Error())
	}
}
