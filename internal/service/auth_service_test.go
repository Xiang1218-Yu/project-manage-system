package service

import (
	"path/filepath"
	"testing"
	"time"

	"opensource-hub/internal/domain"
	"opensource-hub/internal/repository"
	"opensource-hub/pkg/auth"
)

// TestUpdateProfilePreservesIdentity 防止个人资料局部更新清空账号
// 用户名与邮箱，从而导致后续登录与密码找回失败。
//
// 回归场景：handler 层在 PUT /profile 时仅回传 bio/avatar/social/theme，
// Username/Email 为空串。若 UpdateProfile 用输入值覆盖身份字段，
// 账号身份即被清空。本测试覆盖以下断言：
//   - 仅更新个人简介后，用户名与邮箱保持原值；
//   - 更新后仍可用原用户名/邮箱登录；
//   - 更新后请求密码重置仍能命中该用户。
func TestUpdateProfilePreservesIdentity(t *testing.T) {
	store := newTestStore(t)
	tokens := auth.NewTokenManager("test-secret", time.Hour)
	svc := NewAuthService(store, tokens)
	// 开启开发态重置 token 直返，便于断言密码找回命中。
	svc.SetAllowResetTokens(true)

	const (
		username = "alice"
		email    = "alice@example.com"
		password = "secret123"
	)
	registered, _, err := svc.Register(username, email, password)
	if err != nil {
		t.Fatalf("Register: unexpected error: %v", err)
	}

	// 仅提交个人简介与头像（身份字段留空，模拟 handler 实际请求体）。
	patch := domain.User{
		Bio:       "专注开源的基础设施工程师",
		AvatarURL: "https://cdn.example.com/alice.png",
	}
	if _, err := svc.UpdateProfile(registered.ID, patch); err != nil {
		t.Fatalf("UpdateProfile: unexpected error: %v", err)
	}

	// 直接断言持久化数据，确保身份字段未被清空。
	stored, err := svc.User(registered.ID)
	if err != nil {
		t.Fatalf("User: unexpected error: %v", err)
	}
	if stored.Username != username {
		t.Errorf("Username = %q, want %q (profile update must not blank identity)", stored.Username, username)
	}
	if stored.Email != email {
		t.Errorf("Email = %q, want %q (profile update must not blank identity)", stored.Email, email)
	}
	if stored.Bio != patch.Bio {
		t.Errorf("Bio = %q, want %q", stored.Bio, patch.Bio)
	}
	if stored.AvatarURL != patch.AvatarURL {
		t.Errorf("AvatarURL = %q, want %q", stored.AvatarURL, patch.AvatarURL)
	}

	// 更新后仍可用原用户名登录。
	if _, _, err := svc.Login(username, password); err != nil {
		t.Errorf("Login by username after profile update: unexpected error: %v", err)
	}
	// 更新后仍可用原邮箱登录。
	if _, _, err := svc.Login(email, password); err != nil {
		t.Errorf("Login by email after profile update: unexpected error: %v", err)
	}
	// 更新后请求密码重置仍能命中该用户（非空 token 即命中）。
	resetToken, err := svc.RequestPasswordReset(email)
	if err != nil {
		t.Fatalf("RequestPasswordReset: unexpected error: %v", err)
	}
	if resetToken == "" {
		t.Errorf("RequestPasswordReset returned empty token: email lookup failed (identity was likely cleared)")
	}
}

// TestUpdateProfilePatchFieldsOnly 确保密码哈希不被局部更新碰触，
// 且局部更新不会改写已存在的社交链接之外的敏感字段。
func TestUpdateProfilePatchFieldsOnly(t *testing.T) {
	store := newTestStore(t)
	tokens := auth.NewTokenManager("test-secret", time.Hour)
	svc := NewAuthService(store, tokens)

	user, _, err := svc.Register("bob", "bob@example.com", "hunter222")
	if err != nil {
		t.Fatalf("Register: unexpected error: %v", err)
	}
	originalSalt := snapshotUser(store, user.ID).PasswordSalt

	patch := domain.User{
		Bio:    "新的简介",
		Social: domain.SocialLinks{GitHub: "https://github.com/bob"},
	}
	if _, err := svc.UpdateProfile(user.ID, patch); err != nil {
		t.Fatalf("UpdateProfile: unexpected error: %v", err)
	}

	stored := snapshotUser(store, user.ID)
	if stored.PasswordSalt != originalSalt {
		t.Errorf("PasswordSalt changed after profile-only update: got %q, want %q", stored.PasswordSalt, originalSalt)
	}
	if stored.PasswordHash == "" {
		t.Errorf("PasswordHash must not be cleared by profile-only update")
	}
	if stored.Social.GitHub != "https://github.com/bob" {
		t.Errorf("Social.GitHub = %q, want the patched value", stored.Social.GitHub)
	}
}

// newTestStore 返回一个使用临时存储文件的 Store，测试结束自动清理。
func newTestStore(t *testing.T) *repository.Store {
	t.Helper()
	path := filepath.Join(t.TempDir(), "store.json")
	store, err := repository.NewStore(path)
	if err != nil {
		t.Fatalf("NewStore: unexpected error: %v", err)
	}
	return store
}

// snapshotUser 读取某用户当前持久化状态（含密码哈希等敏感字段）。
func snapshotUser(store *repository.Store, userID string) domain.User {
	for _, u := range store.Snapshot().Users {
		if u.ID == userID {
			return u
		}
	}
	return domain.User{}
}
