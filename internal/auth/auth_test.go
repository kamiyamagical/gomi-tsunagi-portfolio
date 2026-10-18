package auth

import "testing"

func TestPassword(t *testing.T) {
	hash, err := Hash("demo-password-long")
	if err != nil {
		t.Fatal(err)
	}
	if !Verify("demo-password-long", hash) || Verify("wrong-password", hash) || Verify("demo-password-long", "broken") {
		t.Fatal("password verification")
	}
	other, err := Hash("demo-password-long")
	if err != nil || hash == other {
		t.Fatal("salt not random")
	}
	if _, err = Hash("short"); err == nil {
		t.Fatal("short password")
	}
}
