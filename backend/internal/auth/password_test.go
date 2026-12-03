package auth

import "testing"

func TestHashAndVerifyPassword(t *testing.T) {
	pw := "CorrectHorseBatteryStaple!"
	hash1, err := HashPassword(pw, 12)
	if err != nil {
		t.Fatalf("unexpected hash error: %v", err)
	}
	hash2, err := HashPassword(pw, 12)
	if err != nil {
		t.Fatalf("unexpected hash error: %v", err)
	}

	// Each call must produce a unique salted hash.
	if hash1 == hash2 {
		t.Fatal("expected distinct salted hashes for identical passwords")
	}
	if !VerifyPassword(hash1, pw) {
		t.Fatal("expected password verification to succeed")
	}
	if VerifyPassword(hash1, "wrong-password") {
		t.Fatal("expected password verification to fail for wrong password")
	}
}

func TestHashPasswordBounds(t *testing.T) {
	if _, err := HashPassword("short", 12); err != ErrPasswordTooShort {
		t.Fatalf("expected ErrPasswordTooShort, got %v", err)
	}
	long := string(make([]byte, 73))
	if _, err := HashPassword(long, 12); err != ErrPasswordTooLong {
		t.Fatalf("expected ErrPasswordTooLong, got %v", err)
	}
}
