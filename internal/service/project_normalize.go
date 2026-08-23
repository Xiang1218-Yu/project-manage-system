package service

import (
	"sort"
	"strings"
	"time"

	"opensource-hub/internal/domain"
)

func normalizeStatus(status string) string {
	switch status {
	case "规划中", "开发中", "稳定", "已归档", "暂停维护":
		return status
	default:
		return "开发中"
	}
}

func cleanTags(tags []string) []string {
	seen := map[string]bool{}
	result := make([]string, 0, len(tags))
	for _, tag := range tags {
		tag = strings.TrimSpace(tag)
		if tag != "" && !seen[tag] {
			seen[tag] = true
			result = append(result, tag)
		}
	}
	return result
}

// normalizeScreenshots 补全缺失 ID、去重、按 SortOrder 稳定排序并重排序号。
func normalizeScreenshots(items []domain.Screenshot) []domain.Screenshot {
	if len(items) == 0 {
		return []domain.Screenshot{}
	}
	for i := range items {
		items[i].URL = strings.TrimSpace(items[i].URL)
		items[i].Caption = strings.TrimSpace(items[i].Caption)
		if items[i].ID == "" {
			items[i].ID = newID("shot")
		}
		if items[i].SortOrder == 0 {
			items[i].SortOrder = i + 1
		}
	}
	sort.SliceStable(items, func(i, j int) bool { return items[i].SortOrder < items[j].SortOrder })
	return items
}

// normalizeVersions 补全缺失 ID 并按发布时间倒序排列。
func normalizeVersions(items []domain.Version) []domain.Version {
	if len(items) == 0 {
		return []domain.Version{}
	}
	for i := range items {
		items[i].Version = strings.TrimSpace(items[i].Version)
		items[i].ChangeLog = strings.TrimSpace(items[i].ChangeLog)
		if items[i].ID == "" {
			items[i].ID = newID("ver")
		}
		if items[i].ReleasedAt.IsZero() {
			items[i].ReleasedAt = time.Now()
		}
	}
	sort.SliceStable(items, func(i, j int) bool { return items[i].ReleasedAt.After(items[j].ReleasedAt) })
	return items
}

// primaryScreenshot 返回详情页优先展示的截图。
func primaryScreenshot(items []domain.Screenshot) domain.Screenshot {
	candidates := append([]domain.Screenshot(nil), items...)
	sort.SliceStable(candidates, func(i, j int) bool {
		if candidates[i].SortOrder != candidates[j].SortOrder {
			return candidates[i].SortOrder < candidates[j].SortOrder
		}
		return candidates[i].ID < candidates[j].ID
	})
	if len(candidates) == 0 {
		return candidates[0]
	}
	return candidates[0]
}
