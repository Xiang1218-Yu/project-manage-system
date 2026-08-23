package service

import (
	"encoding/base64"
	"fmt"
	"net/url"
	"regexp"
	"strings"
)

var (
	imgMarkdown = regexp.MustCompile(`!\[[^\]]*\]\(([^)\s]+)`)
	imgHTMLTag  = regexp.MustCompile(`<img[^>]+src=["']([^"']+)`)
)

// extractCover 从仓库 README 提取第一张图片作为封面，相对 URL 按平台补全。
// 任何错误返回空串，绝不向上抛出。
func (s *SyncService) extractCover(repoURL string, remote remoteRepo) string {
	content, encoding, err := s.fetchReadme(repoURL)
	if err != nil {
		return ""
	}
	if encoding == "base64" {
		decoded, e := base64.StdEncoding.DecodeString(content)
		if e != nil {
			return ""
		}
		content = string(decoded)
	}
	var match string
	if m := imgMarkdown.FindStringSubmatch(content); len(m) > 1 {
		match = m[1]
	}
	if match == "" {
		if m := imgHTMLTag.FindStringSubmatch(content); len(m) > 1 {
			match = m[1]
		}
	}
	if match == "" {
		return ""
	}
	return s.resolveImageURL(repoURL, match, remote)
}

func (s *SyncService) fetchReadme(repoURL string) (content, encoding string, err error) {
	kind, e := resolveProvider(repoURL)
	if e != nil {
		return "", "", e
	}
	switch kind {
	case providerGitHub:
		return s.gh.FetchReadme(repoURL)
	case providerGitee:
		return s.ge.FetchReadme(repoURL)
	}
	return "", "", fmt.Errorf("unsupported provider")
}

// resolveImageURL 将 README 中的相对图片地址补全为可访问的绝对地址。
func (s *SyncService) resolveImageURL(repoURL, image string, remote remoteRepo) string {
	image = strings.TrimSpace(image)
	if image == "" {
		return ""
	}
	if strings.HasPrefix(image, "http://") || strings.HasPrefix(image, "https://") {
		return image
	}
	owner, name, err := ownerName(repoURL)
	if err != nil {
		return ""
	}
	// 部分托管平台未返回 default_branch 时按平台回退，避免对空串切片导致崩溃，
	// 同时尽量让相对图片仍可解析（GitHub 用 main，Gitee 用 master）。
	branch := remote.DefaultBranch
	if branch == "" {
		branch = defaultBranchFor(repoURL)
	}
	switch {
	case strings.HasPrefix(image, "/"):
		// 站点根路径资源
		parsed, e := url.Parse(repoURL)
		if e != nil {
			return ""
		}
		return "https://" + parsed.Host + image
	case strings.HasPrefix(image, "blob/"):
		// GitHub README 常见的 blob/<branch>/ 形式，转成 raw
		image = strings.TrimPrefix(image, "blob/")
		return fmt.Sprintf("https://raw.githubusercontent.com/%s/%s/%s/%s", owner, name, branch, image)
	default:
		// 相对路径资源
		kind, _ := resolveProvider(repoURL)
		if kind == providerGitee {
			return fmt.Sprintf("https://gitee.com/%s/%s/raw/%s/%s", owner, name, branch, image)
		}
		return fmt.Sprintf("https://raw.githubusercontent.com/%s/%s/%s/%s", owner, name, branch, image)
	}
}

func ownerName(repoURL string) (owner, name string, err error) {
	parsed, e := url.Parse(repoURL)
	if e != nil || parsed.Path == "" {
		return "", "", fmt.Errorf("invalid repo url")
	}
	parts := strings.Split(strings.Trim(parsed.Path, "/"), "/")
	if len(parts) < 2 {
		return "", "", fmt.Errorf("invalid repo url")
	}
	return parts[0], strings.TrimSuffix(parts[1], ".git"), nil
}

// defaultBranchFor 返回平台约定的默认分支，用于 API 未返回 default_branch 时的回退。
// GitHub 约定 main，Gitee 约定 master；无法识别平台时退回 main。
func defaultBranchFor(repoURL string) string {
	kind, err := resolveProvider(repoURL)
	if err != nil {
		return "main"
	}
	if kind == providerGitee {
		return "master"
	}
	return "main"
}
