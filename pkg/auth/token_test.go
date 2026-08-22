package auth

import (
	"testing"
	"time"
)

func TestTokenIssueAndParse(t *testing.T) {
	manager := NewTokenManager("test-secret", time.Minute)
	token, err := manager.Issue("user-1")
	if err != nil {
		t.Fatal(err)
	}
	userID, err := manager.Parse(token)
	if err != nil || userID != "user-1" {
		t.Fatalf("parse token: user=%q err=%v", userID, err)
	}
	if _, err := manager.Parse(token + "x"); err == nil {
		t.Fatal("expected tampered token to fail")
	}
}

func TestPasswordHash(t *testing.T) {
	hash, salt, err := HashPassword("correct horse")
	if err != nil {
		t.Fatal(err)
	}
	if !CheckPassword("correct horse", salt, hash) {
		t.Fatal("password should match")
	}
	if CheckPassword("wrong", salt, hash) {
		t.Fatal("wrong password should not match")
	}
}

func TestPurposeTokens(t *testing.T) {
	manager := NewTokenManager("test-secret", time.Hour)
	reset, err := manager.IssueWithPurpose("user-9", "reset", 15*time.Minute)
	if err != nil {
		t.Fatal(err)
	}
	// ParsePurpose succeeds with correct purpose.
	id, err := manager.ParsePurpose(reset, "reset")
	if err != nil || id != "user-9" {
		t.Fatalf("parse purpose: id=%q err=%v", id, err)
	}
	// Wrong purpose must fail.
	if _, err := manager.ParsePurpose(reset, "access"); err == nil {
		t.Fatal("expected wrong-purpose parse to fail")
	}
}

func TestAccessRejectsResetToken(t *testing.T) {
	manager := NewTokenManager("test-secret", time.Hour)
	reset, _ := manager.IssueWithPurpose("user-9", "reset", 15*time.Minute)
	// ParseAccess must reject reset tokens.
	if _, err := manager.ParseAccess(reset); err == nil {
		t.Fatal("ParseAccess must reject a reset token")
	}
	// ParseAccess must accept a normal access token.
	access, _ := manager.Issue("user-9")
	id, err := manager.ParseAccess(access)
	if err != nil || id != "user-9" {
		t.Fatalf("ParseAccess should accept access token: id=%q err=%v", id, err)
	}
	// Legacy Parse still accepts access tokens (no type).
	if _, err := manager.Parse(access); err != nil {
		t.Fatalf("Parse should accept access token: %v", err)
	}
}
