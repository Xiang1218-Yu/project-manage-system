package auth

import (
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"strings"
	"time"
)

var ErrInvalidToken = errors.New("invalid token")

type TokenManager struct {
	secret []byte
	ttl    time.Duration
}

type claims struct {
	Subject string `json:"sub"`
	Expiry  int64  `json:"exp"`
	Type    string `json:"type,omitempty"`
}

func NewTokenManager(secret string, ttl time.Duration) *TokenManager {
	return &TokenManager{secret: []byte(secret), ttl: ttl}
}

func (m *TokenManager) Issue(userID string) (string, error) {
	return m.IssueWithPurpose(userID, "", m.ttl)
}

// IssueWithPurpose 签发带用途的令牌：访问令牌 purpose 留空，重置令牌传 "reset"。
func (m *TokenManager) IssueWithPurpose(userID, purpose string, ttl time.Duration) (string, error) {
	header, err := json.Marshal(map[string]string{"alg": "HS256", "typ": "JWT"})
	if err != nil {
		return "", err
	}
	body, err := json.Marshal(claims{Subject: userID, Expiry: time.Now().Add(ttl).Unix(), Type: purpose})
	if err != nil {
		return "", err
	}
	encodedHeader := base64.RawURLEncoding.EncodeToString(header)
	encodedBody := base64.RawURLEncoding.EncodeToString(body)
	signingInput := encodedHeader + "." + encodedBody
	return signingInput + "." + m.sign(signingInput), nil
}

func (m *TokenManager) Parse(token string) (string, error) {
	return m.parse(token, "")
}

// ParseAccess 只接受访问令牌（无 type），拒绝重置令牌，防止重置 token 通过登录鉴权。
func (m *TokenManager) ParseAccess(token string) (string, error) {
	return m.parse(token, "__access_only__")
}

// ParsePurpose 校验签名/有效期且 type 必须等于指定 purpose。
func (m *TokenManager) ParsePurpose(token, purpose string) (string, error) {
	return m.parse(token, purpose)
}

func (m *TokenManager) parse(token, wantType string) (string, error) {
	parts := strings.Split(token, ".")
	if len(parts) != 3 || !hmac.Equal([]byte(parts[2]), []byte(m.sign(parts[0]+"."+parts[1]))) {
		return "", ErrInvalidToken
	}
	header, err := base64.RawURLEncoding.DecodeString(parts[0])
	if err != nil {
		return "", ErrInvalidToken
	}
	var headerData struct {
		Algorithm string `json:"alg"`
		Type      string `json:"typ"`
	}
	if err := json.Unmarshal(header, &headerData); err != nil || headerData.Algorithm != "HS256" || headerData.Type != "JWT" {
		return "", ErrInvalidToken
	}
	body, err := base64.RawURLEncoding.DecodeString(parts[1])
	if err != nil {
		return "", ErrInvalidToken
	}
	var c claims
	if err := json.Unmarshal(body, &c); err != nil || c.Subject == "" || time.Now().Unix() >= c.Expiry {
		return "", ErrInvalidToken
	}
	// wantType 为 "__access_only__" 表示只接受访问令牌（type 必须为空）。
	if wantType == "__access_only__" {
		if c.Type != "" {
			return "", ErrInvalidToken
		}
	} else if c.Type != wantType {
		return "", ErrInvalidToken
	}
	return c.Subject, nil
}

func (m *TokenManager) sign(value string) string {
	mac := hmac.New(sha256.New, m.secret)
	_, _ = mac.Write([]byte(value))
	return hex.EncodeToString(mac.Sum(nil))
}

func HashPassword(password string) (hash, salt string, err error) {
	buf := make([]byte, 16)
	if _, err := rand.Read(buf); err != nil {
		return "", "", err
	}
	salt = hex.EncodeToString(buf)
	sum := sha256.Sum256([]byte(salt + ":" + password))
	return hex.EncodeToString(sum[:]), salt, nil
}

func CheckPassword(password, salt, expected string) bool {
	sum := sha256.Sum256([]byte(salt + ":" + password))
	return hmac.Equal([]byte(hex.EncodeToString(sum[:])), []byte(expected))
}
