package service

import (
	"sort"
	"time"

	"opensource-hub/internal/domain"
	"opensource-hub/internal/repository"
)

type Stats struct {
	ProjectCount   int                 `json:"project_count"`
	TotalStars     int                 `json:"total_stars"`
	TotalForks     int                 `json:"total_forks"`
	LanguageCounts map[string]int      `json:"language_counts"`
	StatusCounts   map[string]int      `json:"status_counts"`
	TagCounts      map[string]int      `json:"tag_counts"`
	Popular        []domain.Repository `json:"popular"`
	Activity       []ActivityPoint     `json:"activity"`
	InfluenceScore int                 `json:"influence_score"`
}

type ActivityPoint struct {
	Date  string `json:"date"`
	Count int    `json:"count"`
}

type StatsService struct {
	store *repository.Store
}

func NewStatsService(store *repository.Store) *StatsService {
	return &StatsService{store: store}
}

func (s *StatsService) Build(userID string) Stats {
	stats := Stats{
		LanguageCounts: map[string]int{},
		StatusCounts:   map[string]int{},
		TagCounts:      map[string]int{},
		Activity:       make([]ActivityPoint, 0, 30),
	}
	var projects []domain.Repository
	for _, project := range s.store.Snapshot().Repositories {
		matchesUser := userID == "" || project.UserID == userID
		if !matchesUser {
			continue
		}
		projects = append(projects, project)
		stats.ProjectCount++
		stats.TotalStars += project.Stars
		stats.TotalForks += project.Forks
		if project.Language == "" {
			stats.LanguageCounts["Other"]++
		} else {
			stats.LanguageCounts[project.Language]++
		}
		stats.StatusCounts[project.Status]++
		for _, tag := range project.Tags {
			stats.TagCounts[tag]++
		}
	}
	sort.Slice(projects, func(i, j int) bool { return projects[i].Stars > projects[j].Stars })
	if len(projects) > 5 {
		projects = projects[:5]
	}
	stats.Popular = projects
	stats.InfluenceScore = stats.TotalStars*3 + stats.TotalForks*2 + stats.ProjectCount*10
	for i := 29; i >= 0; i-- {
		day := time.Now().AddDate(0, 0, -i)
		count := 0
		for _, project := range projects {
			if project.LastCommitAt != nil && sameDay(*project.LastCommitAt, day) {
				count++
			}
			if project.LastSyncedAt != nil && sameDay(*project.LastSyncedAt, day) {
				count++
			}
		}
		stats.Activity = append(stats.Activity, ActivityPoint{Date: day.Format("01/02"), Count: count})
	}
	return stats
}

func sameDay(left, right time.Time) bool {
	y1, m1, d1 := left.Date()
	y2, m2, d2 := right.Date()
	return y1 == y2 && m1 == m2 && d1 == d2
}
