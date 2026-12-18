package auth

import (
	"golang.org/x/crypto/bcrypt"
	"testing"
	"time"
)

func TestLogin(t *testing.T) {
	hash, err := bcrypt.GenerateFromPassword([]byte("test"), bcrypt.MinCost)
	if err != nil {
		t.Fatal(err)
	}
	tokens := Tokens{[]byte("test-key"), time.Minute}
	if _, err = tokens.Login("admin", string(hash), "wrong"); err == nil {
		t.Fatal("accepted wrong password")
	}
	raw, err := tokens.Login("admin", string(hash), "test")
	if err != nil {
		t.Fatal(err)
	}
	if sub, err := tokens.Subject(raw); err != nil || sub != "admin" {
		t.Fatal(sub, err)
	}
	if _, err = tokens.Subject(raw + "."); err == nil {
		t.Fatal("accepted tampered token")
	}
	tokens.Lifetime = -time.Minute
	raw, err = tokens.Login("admin", string(hash), "test")
	if err != nil {
		t.Fatal(err)
	}
	if _, err = tokens.Subject(raw); err == nil {
		t.Fatal("accepted expired token")
	}
}
