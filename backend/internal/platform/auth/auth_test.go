package auth

import (
	"testing"
	"time"

	"github.com/google/uuid"
)

func TestJWTGenerateAndVerify(t *testing.T) {
	mgr := NewJWTManager("super-secret-key", time.Hour)
	uid := uuid.Must(uuid.NewV7())

	token, err := mgr.Generate(uid, "alice")
	if err != nil {
		t.Fatalf("Generate failed: %v", err)
	}

	claims, err := mgr.Verify(token)
	if err != nil {
		t.Fatalf("Verify failed: %v", err)
	}
	if claims.UserID != uid {
		t.Fatalf("expected userID %s, got %s", uid, claims.UserID)
	}
	if claims.Username != "alice" {
		t.Fatalf("expected username alice, got %s", claims.Username)
	}

	// Wrong secret must fail
	otherMgr := NewJWTManager("different-secret", time.Hour)
	if _, err := otherMgr.Verify(token); err == nil {
		t.Fatal("expected verification failure with wrong secret")
	}
}

func TestJWTExpired(t *testing.T) {
	mgr := NewJWTManager("super-secret-key", -time.Minute)
	uid := uuid.Must(uuid.NewV7())

	token, err := mgr.Generate(uid, "alice")
	if err != nil {
		t.Fatalf("Generate failed: %v", err)
	}
	if _, err := mgr.Verify(token); err == nil {
		t.Fatal("expected expired token to fail verification")
	}
}

func TestPasswordHashAndCompare(t *testing.T) {
	hash, err := HashPassword("my-password-123")
	if err != nil {
		t.Fatalf("HashPassword failed: %v", err)
	}
	if !ComparePassword(hash, "my-password-123") {
		t.Fatal("expected matching password to succeed")
	}
	if ComparePassword(hash, "wrong-password") {
		t.Fatal("expected mismatched password to fail")
	}
}
