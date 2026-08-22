package service

import (
	"errors"
	"log"
	"strings"
	"time"

	"opensource-hub/internal/domain"
	"opensource-hub/internal/repository"
	"opensource-hub/pkg/auth"
)

var (
	ErrInvalidInput = errors.New("invalid input")
	ErrConflict     = errors.New("resource already exists")
	ErrUnauthorized = errors.New("unauthorized")
)

type AuthService struct {
	store         *repository.Store
	tokens        *auth.TokenManager
	allowResetDev bool // 开发态允许直接返回重置 token（OPENFOLIO_RESET_ALLOW=1），生产环境应走邮件发送链接
}

func NewAuthService(store *repository.Store, tokens *auth.TokenManager) *AuthService {
	return &AuthService{store: store, tokens: tokens}
}

// SetAllowResetTokens 开启后，RequestPasswordReset 会把重置 token 直接返回给调用方，
// 仅用于本地开发或无邮件基础设施的演示环境。
func (s *AuthService) SetAllowResetTokens(allow bool) {
	s.allowResetDev = allow
}

func (s *AuthService) Register(username, email, password string) (domain.User, string, error) {
	username, email = strings.TrimSpace(username), strings.TrimSpace(email)
	if len(username) < 3 || len(password) < 6 || !strings.Contains(email, "@") {
		return domain.User{}, "", ErrInvalidInput
	}
	var user domain.User
	err := s.store.Update(func(data *domain.Data) error {
		for _, existing := range data.Users {
			if strings.EqualFold(existing.Username, username) || strings.EqualFold(existing.Email, email) {
				return ErrConflict
			}
		}
		hash, salt, err := auth.HashPassword(password)
		if err != nil {
			return err
		}
		// userID 在 store 写锁内生成并去重，避免锁外生成与并发注册撞车。
		var userID string
		for {
			candidate := newID("user")
			if !userIDExists(data.Users, candidate) {
				userID = candidate
				break
			}
		}
		now := time.Now()
		user = domain.User{
			ID:           userID,
			Username:     username,
			Email:        email,
			PasswordHash: hash,
			PasswordSalt: salt,
			Theme:        defaultTheme(username),
			CreatedAt:    now,
			UpdatedAt:    now,
		}
		data.Users = append(data.Users, user)
		return nil
	})
	if err != nil {
		return domain.User{}, "", err
	}
	token, err := s.tokens.Issue(user.ID)
	return publicUser(user), token, err
}

func (s *AuthService) Login(identifier, password string) (domain.User, string, error) {
	data := s.store.Snapshot()
	for _, user := range data.Users {
		if strings.EqualFold(user.Username, strings.TrimSpace(identifier)) || strings.EqualFold(user.Email, strings.TrimSpace(identifier)) {
			if !auth.CheckPassword(password, user.PasswordSalt, user.PasswordHash) {
				return domain.User{}, "", ErrUnauthorized
			}
			token, err := s.tokens.Issue(user.ID)
			return publicUser(user), token, err
		}
	}
	return domain.User{}, "", ErrUnauthorized
}

func (s *AuthService) User(userID string) (domain.User, error) {
	for _, user := range s.store.Snapshot().Users {
		if user.ID == userID {
			return publicUser(user), nil
		}
	}
	return domain.User{}, repository.ErrNotFound
}

func (s *AuthService) UserByUsername(username string) (domain.User, error) {
	for _, user := range s.store.Snapshot().Users {
		if strings.EqualFold(user.Username, strings.TrimSpace(username)) {
			return publicUser(user), nil
		}
	}
	return domain.User{}, repository.ErrNotFound
}

func (s *AuthService) UpdateProfile(userID string, input domain.User) (domain.User, error) {
	var result domain.User
	err := s.store.Update(func(data *domain.Data) error {
		for i := range data.Users {
			if data.Users[i].ID != userID {
				continue
			}
			user := &data.Users[i]
			user.Bio = strings.TrimSpace(input.Bio)
			user.AvatarURL = strings.TrimSpace(input.AvatarURL)
			user.Social = input.Social
			user.Theme = input.Theme
			user.UpdatedAt = time.Now()
			result = publicUser(*user)
			return nil
		}
		return repository.ErrNotFound
	})
	return result, err
}

// ChangePassword 校验旧密码后更新为新密码。
func (s *AuthService) ChangePassword(userID, current, new string) (domain.User, error) {
	if len(new) < 6 {
		return domain.User{}, ErrInvalidInput
	}
	var result domain.User
	err := s.store.Update(func(data *domain.Data) error {
		for i := range data.Users {
			if data.Users[i].ID != userID {
				continue
			}
			user := &data.Users[i]
			if !auth.CheckPassword(current, user.PasswordSalt, user.PasswordHash) {
				return ErrUnauthorized
			}
			hash, salt, err := auth.HashPassword(new)
			if err != nil {
				return err
			}
			user.PasswordHash = hash
			user.PasswordSalt = salt
			user.UpdatedAt = time.Now()
			result = publicUser(*user)
			return nil
		}
		return repository.ErrNotFound
	})
	return result, err
}

// RequestPasswordReset 按邮箱查找用户并签发 15 分钟有效的重置 token。
// 无邮件基础设施时：开发态（allowResetDev）直接返回 token；否则仅记录日志并返回空串，
// 但不返回错误，以免泄露邮箱是否存在（防用户枚举），由调用方统一回复 200。
func (s *AuthService) RequestPasswordReset(email string) (string, error) {
	var user domain.User
	found := false
	for _, existing := range s.store.Snapshot().Users {
		if strings.EqualFold(existing.Email, strings.TrimSpace(email)) {
			user, found = existing, true
			break
		}
	}
	if !found {
		return "", nil
	}
	token, err := s.tokens.IssueWithPurpose(user.ID, "reset", 15*time.Minute)
	if err != nil {
		return "", err
	}
	if s.allowResetDev {
		return token, nil
	}
	log.Printf("password reset token issued for %s: %s", user.Username, token)
	return "", nil
}

// ResetPassword 校验重置 token 后更新密码，并签发新的访问 token。
func (s *AuthService) ResetPassword(token, new string) (domain.User, string, error) {
	if len(new) < 6 {
		return domain.User{}, "", ErrInvalidInput
	}
	userID, err := s.tokens.ParsePurpose(token, "reset")
	if err != nil {
		return domain.User{}, "", ErrUnauthorized
	}
	var result domain.User
	err = s.store.Update(func(data *domain.Data) error {
		for i := range data.Users {
			if data.Users[i].ID != userID {
				continue
			}
			user := &data.Users[i]
			hash, salt, err := auth.HashPassword(new)
			if err != nil {
				return err
			}
			user.PasswordHash = hash
			user.PasswordSalt = salt
			user.UpdatedAt = time.Now()
			result = publicUser(*user)
			return nil
		}
		return repository.ErrNotFound
	})
	if err != nil {
		return domain.User{}, "", err
	}
	access, err := s.tokens.Issue(result.ID)
	return result, access, err
}

func publicUser(user domain.User) domain.User {
	user.PasswordHash, user.PasswordSalt = "", ""
	return user
}

// userIDExists 判断给定 ID 是否已存在于用户列表。O(n)，仅在 Register 临界区内调用。
func userIDExists(users []domain.User, id string) bool {
	for _, u := range users {
		if u.ID == id {
			return true
		}
	}
	return false
}
