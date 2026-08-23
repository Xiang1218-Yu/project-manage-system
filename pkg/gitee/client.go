package gitee

import (
	"encoding/base64"
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"strings"
	"time"
)

// Repository 映射 Gitee v5 仓库对象。注意字段名与 GitHub 不同（star_count 而非 stargazers_count）。
type Repository struct {
	Name          string    `json:"name"`
	Description   string    `json:"description"`
	HTMLURL       string    `json:"html_url"`
	Language      string    `json:"language"`
	DefaultBranch string    `json:"default_branch"`
	Stars         int       `json:"star_count"`
	Forks         int       `json:"forks_count"`
	PushedAt      time.Time `json:"pushed_at"`
	Topics        []string  `json:"project_creator"` // Gitee 仓库列表无 topics 字段，留空即可
	Archived      bool      `json:"archived"`
}

// ReadmeContent 映射 Gitee readme 接口返回。
type ReadmeContent struct {
	Content  string `json:"content"`
	Encoding string `json:"encoding"`
	Type     string `json:"type"`
}

type Client struct {
	httpClient *http.Client
	token      string
}

func NewClient(token string) *Client {
	return &Client{httpClient: &http.Client{Timeout: 12 * time.Second}, token: token}
}

func (c *Client) ListUserRepositories(username string) ([]Repository, error) {
	endpoint := "https://gitee.com/api/v5/users/" + url.PathEscape(username) + "/repos?per_page=100&sort=pushed"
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
	if err := c.get(fmt.Sprintf("https://gitee.com/api/v5/repos/%s/%s", owner, name), &repo); err != nil {
		return Repository{}, err
	}
	if repo.DefaultBranch == "" {
		repo.DefaultBranch = "master"
	}
	return repo, nil
}

// FetchReadme 拉取仓库 README 内容（可能为 base64 编码）。
func (c *Client) FetchReadme(repoURL string) (content, encoding string, err error) {
	owner, name, err := ParseRepositoryURL(repoURL)
	if err != nil {
		return "", "", err
	}
	var readme ReadmeContent
	endpoint := fmt.Sprintf("https://gitee.com/api/v5/repos/%s/%s/readme", owner, name)
	if err := c.get(endpoint, &readme); err != nil {
		return "", "", err
	}
	return readme.Content, readme.Encoding, nil
}

// ParseRepositoryURL 解析 gitee.com 的仓库地址，返回 owner 与 repo 名。
func ParseRepositoryURL(raw string) (owner, name string, err error) {
	parsed, err := url.Parse(raw)
	if err != nil || (parsed.Host != "gitee.com" && parsed.Host != "www.gitee.com") {
		return "", "", fmt.Errorf("unsupported Gitee repository URL")
	}
	parts := strings.Split(strings.Trim(parsed.Path, "/"), "/")
	if len(parts) < 2 || parts[0] == "" || parts[1] == "" {
		return "", "", fmt.Errorf("invalid Gitee repository URL")
	}
	return parts[0], strings.TrimSuffix(parts[1], ".git"), nil
}

func (c *Client) get(endpoint string, target any) error {
	req, err := http.NewRequest(http.MethodGet, endpoint, nil)
	if err != nil {
		return err
	}
	req.Header.Set("Accept", "application/json")
	req.Header.Set("User-Agent", "opensource-hub")
	if c.token != "" {
		// Gitee 同时支持 query 参数 access_token 与 Header，这里用 query 更稳妥。
		req.URL.RawQuery = appendParam(req.URL.RawQuery, "access_token", c.token)
	}
	resp, err := c.httpClient.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode >= 300 {
		return fmt.Errorf("Gitee API returned %s", resp.Status)
	}
	return json.NewDecoder(resp.Body).Decode(target)
}

func appendParam(existing, key, value string) string {
	if existing == "" {
		return fmt.Sprintf("%s=%s", key, url.QueryEscape(value))
	}
	return existing + "&" + fmt.Sprintf("%s=%s", key, url.QueryEscape(value))
}

// DecodeReadme 将 base64 编码的 README 解码为原始 markdown 文本。
func DecodeReadme(content, encoding string) (string, error) {
	if encoding == "base64" {
		decoded, err := base64.StdEncoding.DecodeString(content)
		if err != nil {
			// Gitee 偶尔返回带换行的 base64，尝试清理后再解。
			cleaned := strings.Map(func(r rune) rune {
				if r == '\n' || r == '\r' || r == ' ' {
					return -1
				}
				return r
			}, content)
			decoded, err = base64.StdEncoding.DecodeString(cleaned)
			if err != nil {
				return "", err
			}
		}
		return string(decoded), nil
	}
	return content, nil
}
