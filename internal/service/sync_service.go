package service

import (
	"fmt"
	"log"
	"net/url"
	"sort"
	"strings"
	"time"

	"opensource-hub/internal/domain"
	"opensource-hub/internal/repository"
	"opensource-hub/pkg/gitee"
	"opensource-hub/pkg/github"
)

type SyncService struct {
	store *repository.Store
	gh    *github.Client
	ge    *gitee.Client
	retry func(userID, projectID string) // 可选：失败后异步重试钩子，由 worker 注入
}

func NewSyncService(store *repository.Store, gh *github.Client, ge *gitee.Client) *SyncService {
	return &SyncService{store: store, gh: gh, ge: ge}
}

// SetRetry 注入异步重试回调，nil-safe。
func (s *SyncService) SetRetry(fn func(userID, projectID string)) {
	s.retry = fn
}

// remoteRepo 是 GitHub/Gitee 仓库的归一化结构，供同步逻辑统一处理。
type remoteRepo struct {
	Name          string
	Description   string
	HTMLURL       string
	Language      string
	DefaultBranch string
	Stars         int
	Forks         int
	PushedAt      time.Time
	Topics        []string
}

func fromGitHub(r github.Repository) remoteRepo {
	return remoteRepo{
		Name: r.Name, Description: r.Description, HTMLURL: r.HTMLURL,
		Language: r.Language, DefaultBranch: r.DefaultBranch,
		Stars: r.Stars, Forks: r.Forks, PushedAt: r.PushedAt, Topics: r.Topics,
	}
}

func fromGitee(r gitee.Repository) remoteRepo {
	return remoteRepo{
		Name: r.Name, Description: r.Description, HTMLURL: r.HTMLURL,
		Language: r.Language, DefaultBranch: r.DefaultBranch,
		Stars: r.Stars, Forks: r.Forks, PushedAt: r.PushedAt, Topics: r.Topics,
	}
}

// provider 标识仓库来源平台。
type provider int

const (
	providerUnknown provider = iota
	providerGitHub
	providerGitee
)

func resolveProvider(repoURL string) (provider, error) {
	parsed, err := url.Parse(repoURL)
	if err != nil || parsed.Host == "" {
		return providerUnknown, fmt.Errorf("无法解析仓库地址")
	}
	switch parsed.Host {
	case "github.com", "www.github.com":
		return providerGitHub, nil
	case "gitee.com", "www.gitee.com":
		return providerGitee, nil
	default:
		return providerUnknown, fmt.Errorf("暂不支持的代码托管平台：%s", parsed.Host)
	}
}

func (s *SyncService) fetchRemote(repoURL string) (remoteRepo, error) {
	kind, err := resolveProvider(repoURL)
	if err != nil {
		return remoteRepo{}, err
	}
	switch kind {
	case providerGitHub:
		repo, err := s.gh.GetRepository(repoURL)
		if err != nil {
			return remoteRepo{}, err
		}
		return fromGitHub(repo), nil
	case providerGitee:
		repo, err := s.ge.GetRepository(repoURL)
		if err != nil {
			return remoteRepo{}, err
		}
		return fromGitee(repo), nil
	}
	return remoteRepo{}, fmt.Errorf("暂不支持的代码托管平台")
}

// Sync 同步单个项目。手动封面永远优先；仅当项目无封面时尝试从 README 提取。
// 任何封面提取错误都静默跳过，绝不影响同步主流程。
func (s *SyncService) Sync(userID, projectID string) (domain.Repository, error) {
	var current domain.Repository
	found := false
	for _, project := range s.store.Snapshot().Repositories {
		if project.ID == projectID && project.UserID == userID {
			current, found = project, true
			break
		}
	}
	if !found {
		return domain.Repository{}, repository.ErrNotFound
	}
	remote, err := s.fetchRemote(current.URL)
	now := time.Now()
	if err != nil {
		_ = s.appendLog(userID, projectID, "failed", err.Error())
		return domain.Repository{}, err
	}
	err = s.store.Update(func(data *domain.Data) error {
		for i := range data.Repositories {
			if data.Repositories[i].ID != projectID {
				continue
			}
			project := &data.Repositories[i]
			project.Stars = remote.Stars
			project.Forks = remote.Forks
			project.Language = remote.Language
			if remote.Description != "" {
				project.Description = remote.Description
			}
			project.LastCommitAt = &remote.PushedAt
			project.LastSyncedAt = &now
			project.UpdatedAt = now
			if len(project.Tags) == 0 {
				project.Tags = remote.Topics
			}
			// 封面提取：仅当当前无封面时尝试，失败静默跳过。
			if strings.TrimSpace(project.CoverURL) == "" {
				if cover := s.extractCover(current.URL, remote); cover != "" {
					project.CoverURL = cover
				}
			}
			current = *project
			return nil
		}
		return repository.ErrNotFound
	})
	if err != nil {
		return domain.Repository{}, err
	}
	_ = s.appendLog(userID, projectID, "success", "项目数据已同步")
	return current, nil
}

// SyncWithRetry 带 exponential backoff 的重试：2s, 4s, 8s。每次失败已有 appendLog 记录。
func (s *SyncService) SyncWithRetry(userID, projectID string, attempts int) (domain.Repository, error) {
	if attempts < 1 {
		attempts = 1
	}
	var lastErr error
	for attempt := 0; attempt < attempts; attempt++ {
		project, err := s.Sync(userID, projectID)
		if err == nil {
			return project, nil
		}
		lastErr = err
		if attempt < attempts-1 {
			time.Sleep(time.Duration(1<<(attempt+1)) * time.Second)
		}
	}
	return domain.Repository{}, lastErr
}

// Import 按平台导入用户全部仓库，每个建为 status 稳定。
func (s *SyncService) Import(userID, platform, username string) ([]domain.Repository, error) {
	platform = strings.ToLower(strings.TrimSpace(platform))
	var remote []remoteRepo
	switch platform {
	case "github", "gh":
		list, e := s.gh.ListUserRepositories(username)
		if e != nil {
			return nil, e
		}
		for _, r := range list {
			remote = append(remote, fromGitHub(r))
		}
	case "gitee":
		list, e := s.ge.ListUserRepositories(username)
		if e != nil {
			return nil, e
		}
		for _, r := range list {
			remote = append(remote, fromGitee(r))
		}
	default:
		return nil, fmt.Errorf("不支持的平台：%s", platform)
	}
	created := make([]domain.Repository, 0, len(remote))
	for _, item := range remote {
		project := domain.Repository{
			Name:         item.Name,
			Description:  item.Description,
			URL:          item.HTMLURL,
			Language:     item.Language,
			Stars:        item.Stars,
			Forks:        item.Forks,
			Status:       "稳定",
			Tags:         item.Topics,
			LastCommitAt: &item.PushedAt,
		}
		createdProject, err := (&ProjectService{store: s.store}).Create(userID, project)
		if err != nil {
			log.Printf("import repo %s failed: %v", item.Name, err)
			continue
		}
		created = append(created, createdProject)
	}
	return created, nil
}

// ImportAsyncRetry 是手动同步失败后供 worker 注入的钩子入口，这里仅暴露给 handler 使用。
func (s *SyncService) EnqueueRetry(userID, projectID string) {
	userID = strings.TrimSpace(userID)
	projectID = strings.TrimSpace(projectID)
	if s.retry != nil {
		s.retry(userID, projectID)
	}
}

// AppendLog 供 worker 等外部调用方记录同步日志，确保重试耗尽等终态
// 也能落到 SyncLogs，否则前端只能看到中途的 failed 而看不到收敛结果。
func (s *SyncService) AppendLog(userID, projectID, status, message string) error {
	return s.appendLog(userID, projectID, status, message)
}

func (s *SyncService) appendLog(userID, projectID, status, message string) error {
	return s.store.Update(func(data *domain.Data) error {
		data.SyncLogs = append(data.SyncLogs, domain.SyncLog{
			ID: newID("sync"), UserID: userID, RepositoryID: projectID,
			Status: status, Message: message, CreatedAt: time.Now(),
		})
		return nil
	})
}

// Logs 返回同步日志，按时间倒序。projectID 为空时返回该用户全部日志。
func (s *SyncService) Logs(userID, projectID string, limit int) []domain.SyncLog {
	if limit <= 0 {
		limit = 50
	}
	var logs []domain.SyncLog
	for _, entry := range s.store.Snapshot().SyncLogs {
		if entry.UserID != userID {
			continue
		}
		if projectID != "" && entry.RepositoryID != projectID {
			continue
		}
		logs = append(logs, entry)
	}
	sort.Slice(logs, func(i, j int) bool { return logs[i].CreatedAt.After(logs[j].CreatedAt) })
	if len(logs) > limit {
		logs = logs[:limit]
	}
	return logs
}
