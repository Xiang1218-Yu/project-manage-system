package service

import (
	"testing"

	"opensource-hub/pkg/gitee"
	"opensource-hub/pkg/github"
)

// resolveImageURL 是修复的核心：default_branch 缺失时曾对空串切片 [:1] 导致 panic。
// 这里直接构造 SyncService 并精确覆盖各解析分支，store/gh/ge 在该方法中未被使用。
func TestResolveImageURL_MissingDefaultBranch_DoesNotPanic(t *testing.T) {
	s := &SyncService{gh: github.NewClient(""), ge: gitee.NewClient("")}

	cases := []struct {
		name    string
		repoURL string
		image   string
		remote  remoteRepo
		want    string
	}{
		{
			name:    "github relative image, empty default branch",
			repoURL: "https://github.com/acme/widgets",
			image:   "assets/cover.png",
			remote:  remoteRepo{DefaultBranch: ""}, // 平台未返回默认分支
			want:    "https://raw.githubusercontent.com/acme/widgets/main/assets/cover.png",
		},
		{
			name:    "gitee relative image, empty default branch",
			repoURL: "https://gitee.com/acme/widgets",
			image:   "assets/cover.png",
			remote:  remoteRepo{DefaultBranch: ""},
			want:    "https://gitee.com/acme/widgets/raw/master/assets/cover.png",
		},
		{
			name:    "github blob/ image, empty default branch",
			repoURL: "https://github.com/acme/widgets",
			image:   "blob/HEAD/assets/cover.png",
			remote:  remoteRepo{DefaultBranch: ""},
			want:    "https://raw.githubusercontent.com/acme/widgets/main/HEAD/assets/cover.png",
		},
		{
			name:    "explicit default branch still honored",
			repoURL: "https://github.com/acme/widgets",
			image:   "assets/cover.png",
			remote:  remoteRepo{DefaultBranch: "develop"},
			want:    "https://raw.githubusercontent.com/acme/widgets/develop/assets/cover.png",
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			// 修复前：此处对空串切片 [:1] 会直接 panic。
			got := s.resolveImageURL(tc.repoURL, tc.image, tc.remote)
			if got != tc.want {
				t.Fatalf("resolveImageURL(%q, %q) = %q, want %q", tc.repoURL, tc.image, got, tc.want)
			}
		})
	}
}
