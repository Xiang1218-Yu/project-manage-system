package github

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"strings"
	"time"
)

type Repository struct {
	Name          string    `json:"name"`
	Description   string    `json:"description"`
	HTMLURL       string    `json:"html_url"`
	Language      string    `json:"language"`
	DefaultBranch string    `json:"default_branch"`
	Stars         int       `json:"stargazers_count"`
	Forks         int       `json:"forks_count"`
	PushedAt      time.Time `json:"pushed_at"`
	Topics        []string  `json:"topics"`
	Archived      bool      `json:"archived"`
}

// ReadmeContent 映射 GitHub README 接口返回。
type ReadmeContent struct {
	Content  string `json:"content"`
	Encoding string `json:"encoding"`
}

type Client struct {
	httpClient *http.Client
	token      string
}

func NewClient(token string) *Client {
	return &Client{httpClient: &http.Client{Timeout: 12 * time.Second}, token: token}
}

func (c *Client) ListUserRepositories(username string) ([]Repository, error) {
	endpoint := "https://api.github.com/users/" + url.PathEscape(username) + "/repos?per_page=100&sort=updated"
	var repos []Repository
	if err := c.get(endpoint, &repos); err != nil {
		return nil, err
	}
	return repos, nil
}

func (c *Client) GetRepository(repoURL string) (Repository, error) {
	owner, name, err := ParseRepositoryURL(repoURL)
	if err != nil {
		return Repository{}, err
	}
	var repo Repository
	if err := c.get(fmt.Sprintf("https://api.github.com/repos/%s/%s", owner, name), &repo); err != nil {
		return Repository{}, err
	}
	if repo.DefaultBranch == "" {
		repo.DefaultBranch = "main"
	}
	return repo, nil
}

// FetchReadme 拉取仓库 README 内容（通常 base64 编码）。
func (c *Client) FetchReadme(repoURL string) (content, encoding string, err error) {
	owner, name, err := ParseRepositoryURL(repoURL)
	if err != nil {
		return "", "", err
	}
	var readme ReadmeContent
	endpoint := fmt.Sprintf("https://api.github.com/repos/%s/%s/readme", owner, name)
	if err := c.get(endpoint, &readme); err != nil {
		return "", "", err
	}
	return readme.Content, readme.Encoding, nil
}

func ParseRepositoryURL(raw string) (owner, name string, err error) {
	parsed, err := url.Parse(raw)
	if err != nil || parsed.Host != "github.com" {
		return "", "", fmt.Errorf("unsupported GitHub repository URL")
	}
	parts := strings.Split(strings.Trim(parsed.Path, "/"), "/")
	if len(parts) < 2 || parts[0] == "" || parts[1] == "" {
		return "", "", fmt.Errorf("invalid GitHub repository URL")
	}
	return parts[0], strings.TrimSuffix(parts[1], ".git"), nil
}

func (c *Client) get(endpoint string, target any) error {
	req, err := http.NewRequest(http.MethodGet, endpoint, nil)
	if err != nil {
		return err
	}
	req.Header.Set("Accept", "application/vnd.github+json")
	req.Header.Set("User-Agent", "opensource-hub")
	if c.token != "" {
		req.Header.Set("Authorization", "Bearer "+c.token)
	}
	resp, err := c.httpClient.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode >= 300 {
		return fmt.Errorf("GitHub API returned %s", resp.Status)
	}
	return json.NewDecoder(resp.Body).Decode(target)
}
