package service

import (
	"sort"
	"strings"
	"time"

	"opensource-hub/internal/domain"
	"opensource-hub/internal/repository"
)

type ProjectService struct {
	store *repository.Store
}

type ProjectFilter struct {
	Query    string
	Status   string
	Language string
	Tag      string
}

func NewProjectService(store *repository.Store) *ProjectService {
	return &ProjectService{store: store}
}

func (s *ProjectService) List(userID string, filter ProjectFilter) []domain.Repository {
	var projects []domain.Repository
	for _, project := range s.store.Snapshot().Repositories {
		if project.UserID != userID || !matches(project, filter) {
			continue
		}
		projects = append(projects, project)
	}
	sort.SliceStable(projects, func(i, j int) bool {
		if projects[i].IsPinned != projects[j].IsPinned {
			return projects[i].IsPinned
		}
		if projects[i].SortOrder != projects[j].SortOrder {
			return projects[i].SortOrder < projects[j].SortOrder
		}
		return projects[i].Stars > projects[j].Stars
	})
	return projects
}

func (s *ProjectService) Get(userID, projectID string) (domain.Repository, error) {
	for _, project := range s.store.Snapshot().Repositories {
		if project.ID == projectID && project.UserID == userID {
			return project, nil
		}
	}
	return domain.Repository{}, repository.ErrNotFound
}

func (s *ProjectService) Create(userID string, project domain.Repository) (domain.Repository, error) {
	if strings.TrimSpace(project.Name) == "" || strings.TrimSpace(project.URL) == "" {
		return domain.Repository{}, ErrInvalidInput
	}
	project.UserID = userID
	project.Name = strings.TrimSpace(project.Name)
	project.URL = strings.TrimSpace(project.URL)
	project.CoverURL = strings.TrimSpace(project.CoverURL)
	project.Status = normalizeStatus(project.Status)
	project.Tags = cleanTags(project.Tags)
	project.Screenshots = normalizeScreenshots(project.Screenshots)
	project.Versions = normalizeVersions(project.Versions)
	err := s.store.Update(func(data *domain.Data) error {
		// ID 生成与唯一性校验都在 store 写锁内完成，避免「锁外生成 ID → 锁内追加」
		// 期间另一并发 Create 生成相同 ID 一起入库的竞态。newID 已用 crypto/rand，
		// 碰撞概率忽略不计，循环兜底仅作防御，确保不会以重复 ID 追加记录。
		for {
			id := newID("repo")
			if repositoryIDExists(data.Repositories, id) {
				continue
			}
			project.ID = id
			break
		}
		now := time.Now()
		project.CreatedAt, project.UpdatedAt = now, now
		data.Repositories = append(data.Repositories, project)
		return nil
	})
	return project, err
}

// repositoryIDExists 判断给定 ID 是否已存在于仓库列表。O(n)，仅在 Create 临界区内调用。
func repositoryIDExists(repos []domain.Repository, id string) bool {
	for _, r := range repos {
		if r.ID == id {
			return true
		}
	}
	return false
}

func (s *ProjectService) Update(userID, projectID string, input domain.Repository) (domain.Repository, error) {
	var result domain.Repository
	err := s.store.Update(func(data *domain.Data) error {
		for i := range data.Repositories {
			project := &data.Repositories[i]
			if project.ID != projectID || project.UserID != userID {
				continue
			}
			input.ID, input.UserID = project.ID, project.UserID
			input.CreatedAt = project.CreatedAt
			input.UpdatedAt = time.Now()
			input.Name = strings.TrimSpace(input.Name)
			input.URL = strings.TrimSpace(input.URL)
			input.CoverURL = strings.TrimSpace(input.CoverURL)
			if input.Name == "" || input.URL == "" {
				return ErrInvalidInput
			}
			input.Status = normalizeStatus(input.Status)
			input.Tags = cleanTags(input.Tags)
			// 客户端发送 nil 表示不修改截图/版本；发送 [] 表示清空。
			if input.Screenshots == nil {
				input.Screenshots = project.Screenshots
			} else {
				input.Screenshots = normalizeScreenshots(input.Screenshots)
			}
			if input.Versions == nil {
				input.Versions = project.Versions
			} else {
				input.Versions = normalizeVersions(input.Versions)
			}
			*project = input
			result = input
			return nil
		}
		return repository.ErrNotFound
	})
	return result, err
}

// Pin 切换项目置顶状态。
func (s *ProjectService) Pin(userID, projectID string) (domain.Repository, error) {
	var result domain.Repository
	err := s.store.Update(func(data *domain.Data) error {
		for i := range data.Repositories {
			if data.Repositories[i].ID != projectID || data.Repositories[i].UserID != userID {
				continue
			}
			project := &data.Repositories[i]
			project.IsPinned = !project.IsPinned
			project.UpdatedAt = time.Now()
			result = *project
			return nil
		}
		return repository.ErrNotFound
	})
	return result, err
}

// Move 在当前排序下将项目向上或向下移动一位，交换两者的 SortOrder。
func (s *ProjectService) Move(userID, projectID, direction string) (domain.Repository, error) {
	if direction != "up" && direction != "down" {
		return domain.Repository{}, ErrInvalidInput
	}
	ordered := s.List(userID, ProjectFilter{})
	index := -1
	for i, project := range ordered {
		if project.ID == projectID {
			index = i
			break
		}
	}
	if index < 0 {
		return domain.Repository{}, repository.ErrNotFound
	}
	neighbor := index - 1
	if direction == "down" {
		neighbor = index + 1
	}
	if neighbor < 0 || neighbor >= len(ordered) {
		return ordered[index], nil // 已到边界，保持不动
	}
	a, b := ordered[index].ID, ordered[neighbor].ID
	var result domain.Repository
	err := s.store.Update(func(data *domain.Data) error {
		// 若存在 SortOrder 相同（破平），先分配递增序号。
		if ordered[index].SortOrder == ordered[neighbor].SortOrder {
			for i := range data.Repositories {
				if data.Repositories[i].UserID != userID {
					continue
				}
				data.Repositories[i].SortOrder = i
			}
		}
		var pa, pb *domain.Repository
		for i := range data.Repositories {
			if data.Repositories[i].ID == a {
				pa = &data.Repositories[i]
			} else if data.Repositories[i].ID == b {
				pb = &data.Repositories[i]
			}
		}
		if pa == nil || pb == nil {
			return repository.ErrNotFound
		}
		pa.SortOrder, pb.SortOrder = pb.SortOrder, pa.SortOrder
		pa.UpdatedAt, pb.UpdatedAt = time.Now(), time.Now()
		result = *pa
		return nil
	})
	return result, err
}

func (s *ProjectService) Delete(userID, projectID string) error {
	return s.store.Update(func(data *domain.Data) error {
		for i, project := range data.Repositories {
			if project.ID == projectID && project.UserID == userID {
				data.Repositories = append(data.Repositories[:i], data.Repositories[i+1:]...)
				return nil
			}
		}
		return repository.ErrNotFound
	})
}

func (s *ProjectService) Tags(userID string) []string {
	seen := map[string]bool{}
	for _, project := range s.List(userID, ProjectFilter{}) {
		for _, tag := range project.Tags {
			seen[tag] = true
		}
	}
	tags := make([]string, 0, len(seen))
	for tag := range seen {
		tags = append(tags, tag)
	}
	sort.Strings(tags)
	return tags
}

func matches(project domain.Repository, filter ProjectFilter) bool {
	query := strings.ToLower(strings.TrimSpace(filter.Query))
	if query != "" && !strings.Contains(strings.ToLower(project.Name+" "+project.Description), query) {
		return false
	}
	if filter.Status != "" && project.Status != filter.Status {
		return false
	}
	if filter.Language != "" && !strings.EqualFold(project.Language, filter.Language) {
		return false
	}
	if filter.Tag != "" {
		found := false
		for _, tag := range project.Tags {
			if strings.EqualFold(tag, filter.Tag) {
				found = true
			}
		}
		if !found {
			return false
		}
	}
	return true
}
