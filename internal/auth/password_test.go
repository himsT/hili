package auth

import "testing"

func TestPasswordRoundTrip(t *testing.T) {
	hash, err := HashPassword("correct horse battery staple")
	if err != nil {
		t.Fatal(err)
	}
	ok, err := VerifyPassword("correct horse battery staple", hash)
	if err != nil || !ok {
		t.Fatalf("expected valid password, ok=%v err=%v", ok, err)
	}
	ok, err = VerifyPassword("wrong password", hash)
	if err != nil {
		t.Fatal(err)
	}
	if ok {
		t.Fatal("wrong password accepted")
	}
}

func TestPasswordHashIsSalted(t *testing.T) {
	a, _ := HashPassword("same password")
	b, _ := HashPassword("same password")
	if a == b {
		t.Fatal("two hashes of the same password are identical; salt is missing")
	}
}

func TestVerifyMalformedHash(t *testing.T) {
	if _, err := VerifyPassword("x", "not-a-hash"); err == nil {
		t.Fatal("malformed hash accepted")
	}
}

func TestAPIKeyRoundTrip(t *testing.T) {
	plain, hash, err := GenerateAPIKey()
	if err != nil {
		t.Fatal(err)
	}
	if len(plain) < 20 {
		t.Fatalf("key too short: %d", len(plain))
	}
	if !VerifyAPIKey(plain, hash) {
		t.Fatal("generated key does not verify")
	}
	if VerifyAPIKey(plain+"x", hash) {
		t.Fatal("tampered key verified")
	}
	if VerifyAPIKey(plain, "") {
		t.Fatal("empty hash verified")
	}
}

func TestValidUsername(t *testing.T) {
	good := []string{"ab", "user_name", "a.b-c", "林深", "张三丰"}
	for _, name := range good {
		if err := ValidUsername(name); err != nil {
			t.Errorf("%q rejected: %v", name, err)
		}
	}
	bad := []string{"", "a", "has space", "exclamation!", ".leading", "trailing.", string(make([]rune, 30))}
	for _, name := range bad {
		if err := ValidUsername(name); err == nil {
			t.Errorf("%q accepted", name)
		}
	}
}

func TestValidPassword(t *testing.T) {
	if err := ValidPassword("short"); err == nil {
		t.Fatal("short password accepted")
	}
	if err := ValidPassword("long enough"); err != nil {
		t.Fatal(err)
	}
}

func TestValidEmail(t *testing.T) {
	if err := ValidEmail("user@example.com"); err != nil {
		t.Fatalf("valid email rejected: %v", err)
	}
	for _, email := range []string{"", "user", "user@", "@example.com", "Name <user@example.com>"} {
		if err := ValidEmail(email); err == nil {
			t.Errorf("%q accepted", email)
		}
	}
}

func TestVerifyRejectsExtremeHashParameters(t *testing.T) {
	for _, hash := range []string{
		"$argon2id$v=19$m=999999999,t=3,p=2$c2FsdHNhbHQ$x",
		"$argon2id$v=19$m=65536,t=99,p=2$c2FsdHNhbHQ$x",
		"$argon2id$v=19$m=65536,t=3,p=99$c2FsdHNhbHQ$x",
		"$argon2id$v=19$m=64,t=3,p=2$c2FsdHNhbHQxc2FsdA$YWJjZGVmZ2hpamtsbW5vcA",
	} {
		if _, err := VerifyPassword("x", hash); err == nil {
			t.Errorf("extreme hash accepted: %s", hash)
		}
	}
}
