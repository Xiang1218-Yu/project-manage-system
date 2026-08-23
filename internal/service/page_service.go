package service

import (
	"encoding/json"
	"fmt"
	"html/template"
	"net/http"
	"strings"
	"time"

	"opensource-hub/internal/domain"
)

// tmplFuncs 是公开页/详情页模板共用的自定义函数。
var tmplFuncs = template.FuncMap{
	"radius":     radiusPx,
	"fontScale":  fontScale,
	"firstChar":  firstChar,
	"formatDate": formatDate,
	"upper":      strings.ToUpper,
}

func firstChar(s string) string {
	s = strings.TrimSpace(s)
	if s == "" {
		return "O"
	}
	// 取首个 rune 以支持多字节字符。
	runes := []rune(s)
	return string(runes[0])
}

func formatDate(t time.Time) string {
	if t.IsZero() {
		return "—"
	}
	return t.Format("2006-01-02")
}

// PageService 负责公开展示页的服务端渲染（SEO/OG 友好）、徽标 SVG 生成与 JSON 数据输出。
// 公开页由 Go 模板权威渲染，前端 app.js 仅从内嵌 JSON island hydrate（交互/modal/分享）。
type PageService struct {
	auth     *AuthService
	projects *ProjectService
	stats    *StatsService
	public   *template.Template
	detail   *template.Template
}

func NewPageService(auth *AuthService, projects *ProjectService, stats *StatsService, public, detail *template.Template) *PageService {
	return &PageService{auth: auth, projects: projects, stats: stats, public: public, detail: detail}
}

// ParseTemplates 从 embed.FS 解析公开页与详情页模板，应用 tmplFuncs。
func ParseTemplates(files map[string]string) (public, detail *template.Template, err error) {
	for name, content := range files {
		t, e := template.New(name).Funcs(tmplFuncs).Parse(content)
		if e != nil {
			return nil, nil, e
		}
		switch name {
		case "public":
			public = t
		case "project":
			detail = t
		}
	}
	if public == nil {
		return nil, nil, fmt.Errorf("public template missing")
	}
	return public, detail, nil
}

// pageData 是公开页模板与 JSON island 共享的数据结构。
type pageData struct {
	User       domain.User   `json:"user"`
	Projects   []projectCard `json:"projects"`
	Stats      Stats         `json:"stats"`
	Theme      domain.Theme  `json:"theme"`
	JSON       template.JS   `json:"-"` // 预序列化的 JSON island，已做 </ 转义
	JSONDetail template.JS   `json:"-"` // 首屏详情项目 JSON（仅详情页用）
}

// projectCard 既承载项目数据，也附详情链接，供模板与 JSON island 复用。
type projectCard struct {
	domain.Repository
	DetailURL string `json:"detail_url"`
}

// Data 聚合用户公开页所需全部数据。被 SSR、徽标、legacy JSON 三处复用（DRY）。
func (p *PageService) Data(username string) (pageData, error) {
	user, err := p.auth.UserByUsername(username)
	if err != nil {
		return pageData{}, err
	}
	projects := p.projects.List(user.ID, ProjectFilter{})
	stats := p.stats.Build(user.ID)
	cards := make([]projectCard, 0, len(projects))
	for _, proj := range projects {
		cards = append(cards, projectCard{Repository: proj, DetailURL: fmt.Sprintf("/u/%s/p/%s", username, proj.ID)})
	}
	return pageData{User: user, Projects: cards, Stats: stats, Theme: user.Theme}, nil
}

// jsonIsland 将 pageData 序列化为可安全嵌入 <script type="application/json"> 的字符串。
// 把 </ 替换为 <\/ 防止提前闭合 script 标签。
func jsonIsland(data any) template.JS {
	raw, err := json.Marshal(data)
	if err != nil {
		return template.JS("{}")
	}
	safe := strings.ReplaceAll(string(raw), "</", "<\\/")
	return template.JS(safe)
}

// RenderHTML 服务端渲染公开页，输出 text/html 并设置缓存。
func (p *PageService) RenderHTML(w http.ResponseWriter, username string) {
	data, err := p.Data(username)
	if err != nil {
		http.NotFound(w, nil)
		return
	}
	// JSON island 携带原始项目数据（不含 DetailURL 冗余也无所谓，前端用得着 detail_url）。
	data.JSON = jsonIsland(struct {
		User     domain.User   `json:"user"`
		Projects []projectCard `json:"projects"`
		Stats    Stats         `json:"stats"`
		Theme    domain.Theme  `json:"theme"`
	}{data.User, data.Projects, data.Stats, data.Theme})
	p.execTemplate(w, p.public, data, "text/html; charset=utf-8", "public, max-age=60")
}

// ProjectDetail 服务端渲染单个项目详情页（SEO + 可分享链接）。
func (p *PageService) ProjectDetail(w http.ResponseWriter, username, projectID string) {
	user, err := p.auth.UserByUsername(username)
	if err != nil {
		http.NotFound(w, nil)
		return
	}
	project, err := p.projects.Get(user.ID, projectID)
	if err != nil {
		http.NotFound(w, nil)
		return
	}
	stats := p.stats.Build(user.ID)
	card := projectCard{
		Repository: project,
		DetailURL:  fmt.Sprintf("/u/%s/p/%s", username, projectID),
	}
	if card.CoverURL == "" {
		screenshot := primaryScreenshot(project.Screenshots)
		card.CoverURL = strings.TrimSpace(screenshot.URL)
		card.Intro = strings.TrimSpace(card.Intro)
	}
	data := pageData{
		User:       user,
		Projects:   []projectCard{card},
		Stats:      stats,
		Theme:      user.Theme,
		JSONDetail: jsonIsland(card),
	}
	p.execTemplate(w, p.detail, data, "text/html; charset=utf-8", "public, max-age=60")
}

// PageJSON 返回 legacy JSON 接口 /api/v1/page/:username 的数据。
func (p *PageService) PageJSON(username string) (map[string]any, error) {
	data, err := p.Data(username)
	if err != nil {
		return nil, err
	}
	return map[string]any{"user": data.User, "projects": data.Projects, "stats": data.Stats}, nil
}

// Badge 生成个人开源徽标 SVG。
func (p *PageService) Badge(w http.ResponseWriter, username string) {
	data, err := p.Data(username)
	if err != nil {
		http.NotFound(w, nil)
		return
	}
	theme := data.User.Theme
	if theme.Primary == "" {
		theme.Primary = "#ff6b4a"
	}
	right := fmt.Sprintf("%d 项目 · ★ %d · ⑂ %d · %d 分",
		data.Stats.ProjectCount, data.Stats.TotalStars, data.Stats.TotalForks, data.Stats.InfluenceScore)
	svg := fmt.Sprintf(`<svg xmlns="http://www.w3.org/2000/svg" width="340" height="40" viewBox="0 0 340 40" role="img" aria-label="%[1]s">
<rect width="340" height="40" rx="8" fill="#17313b"/>
<rect x="0" width="110" height="40" rx="8" fill="%[2]s"/>
<text x="55" y="25" text-anchor="middle" font-family="Verdana,Geneva,sans-serif" font-size="12" font-weight="700" fill="#fff">Open Source</text>
<text x="120" y="26" font-family="Verdana,Geneva,sans-serif" font-size="11" font-weight="500" fill="#fff">%[3]s</text>
</svg>`, template.HTMLEscapeString(theme.PageTitle), theme.Primary, template.HTMLEscapeString(right))
	w.Header().Set("Content-Type", "image/svg+xml; charset=utf-8")
	w.Header().Set("Cache-Control", "public, max-age=3600")
	_, _ = w.Write([]byte(svg))
}

func (p *PageService) execTemplate(w http.ResponseWriter, t *template.Template, data pageData, contentType, cache string) {
	w.Header().Set("Content-Type", contentType)
	w.Header().Set("Cache-Control", cache)
	if t == nil {
		http.Error(w, "template not configured", http.StatusInternalServerError)
		return
	}
	if err := t.Execute(w, data); err != nil {
		http.Error(w, "render error", http.StatusInternalServerError)
		return
	}
}
