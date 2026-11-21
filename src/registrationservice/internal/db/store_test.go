package db

import "testing"

func TestHashAndVerifyPassword(t *testing.T) {
	hash, err := HashPassword("admin1234")
	if err != nil {
		t.Fatalf("unexpected error hashing password: %v", err)
	}
	if hash == "admin1234" {
		t.Fatal("expected hashed password to differ from plaintext")
	}
	if !VerifyPassword(hash, "admin1234") {
		t.Fatal("expected VerifyPassword to succeed for matching password")
	}
	if VerifyPassword(hash, "wrong-password") {
		t.Fatal("expected VerifyPassword to fail for wrong password")
	}
}
