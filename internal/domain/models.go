package domain

import "time"

type Theme struct {
	Template    string `json:"template"`
	Primary     string `json:"primary"`
	Mode        string `json:"mode"`
	Radius      string `json:"radius"`
	FontScale   string `json:"font_scale"`
	Layout      string `json:"layout"`
	PageTitle   string `json:"page_title"`
	PageSummary string `json:"page_summary"`
}

type SocialLinks struct {
	GitHub   string `json:"github"`
	Gitee    string `json:"gitee"`
	Website  string `json:"website"`
	LinkedIn string `json:"linkedin"`
}

type User struct {
	ID           string      `json:"id"`
	Username     string      `json:"username"`
	Email        string      `json:"email"`
	PasswordHash string      `json:"password_hash"`
	PasswordSalt string      `json:"password_salt"`
	AvatarURL    string      `json:"avatar_url"`
	Bio          string      `json:"bio"`
	Social       SocialLinks `json:"social"`
	Theme        Theme       `json:"theme"`
	CreatedAt    time.Time   `json:"created_at"`
	UpdatedAt    time.Time   `json:"updated_at"`
}

type Screenshot struct {
	ID        string `json:"id"`
	URL       string `json:"url"`
	Caption   string `json:"caption"`
	SortOrder int    `json:"sort_order"`
}

type Version struct {
	ID         string    `json:"id"`
	Version    string    `json:"version"`
	ReleasedAt time.Time `json:"released_at"`
	ChangeLog  string    `json:"change_log"`
}

type Repository struct {
	ID           string       `json:"id"`
	UserID       string       `json:"user_id"`
	Name         string       `json:"name"`
	Description  string       `json:"description"`
	URL          string       `json:"url"`
	Language     string       `json:"language"`
	Stars        int          `json:"stars"`
	Forks        int          `json:"forks"`
	LastCommitAt *time.Time   `json:"last_commit_at,omitempty"`
	Status       string       `json:"status"`
	Tags         []string     `json:"tags"`
	Intro        string       `json:"intro"`
	QuickStart   string       `json:"quick_start"`
	DeployURL    string       `json:"deploy_url"`
	DemoURL      string       `json:"demo_url"`
	CoverURL     string       `json:"cover_url"`
	Screenshots  []Screenshot `json:"screenshots"`
	Versions     []Version    `json:"versions"`
	IsPinned     bool         `json:"is_pinned"`
	SortOrder    int          `json:"sort_order"`
	CreatedAt    time.Time    `json:"created_at"`
	UpdatedAt    time.Time    `json:"updated_at"`
	LastSyncedAt *time.Time   `json:"last_synced_at,omitempty"`
}

// NormalizeOptionalCollections 将未提供的局部更新集合物化为空集合。
func (r Repository) NormalizeOptionalCollections() Repository {
	if r.Tags == nil {
		r.Tags = []string{}
	}
	if r.Screenshots == nil {
		r.Screenshots = []Screenshot{}
	}
	if r.Versions == nil {
		r.Versions = []Version{}
	}
	return r
}

type SyncLog struct {
	ID           string    `json:"id"`
	UserID       string    `json:"user_id"`
	RepositoryID string    `json:"repository_id"`
	Status       string    `json:"status"`
	Message      string    `json:"message"`
	CreatedAt    time.Time `json:"created_at"`
}

type Data struct {
	Users        []User       `json:"users"`
	Repositories []Repository `json:"repositories"`
	SyncLogs     []SyncLog    `json:"sync_logs"`
}
