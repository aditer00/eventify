package auth

import (
	"testing"
	"time"
)

func TestGenerateAndParseToken(t *testing.T) {
	mgr := NewManager("test-secret-key-32-chars-minimum", time.Hour)

	token, err := mgr.GenerateToken("admin@eventify.local")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	claims, err := mgr.ParseToken(token)
	if err != nil {
		t.Fatalf("expected valid token, got %v", err)
	}
	if claims.Email != "admin@eventify.local" {
		t.Errorf("expected email admin@eventify.local, got %q", claims.Email)
	}
}

func TestRejectWrongSecret(t *testing.T) {
	mgrA := NewManager("secret-a-32-chars-minimum-value", time.Hour)
	mgrB := NewManager("secret-b-32-chars-minimum-value", time.Hour)

	token, err := mgrA.GenerateToken("admin@eventify.local")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if _, err := mgrB.ParseToken(token); err == nil {
		t.Fatal("expected error when verifying token with wrong secret")
	}
}

func TestRejectExpiredToken(t *testing.T) {
	mgr := &Manager{secret: []byte("secret-value"), ttl: -1 * time.Minute}
	token, err := mgr.GenerateToken("admin@eventify.local")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if _, err := mgr.ParseToken(token); err == nil {
		t.Fatal("expected error for expired token")
	}
}
