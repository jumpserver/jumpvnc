package svncpassword

import "testing"

func TestMinimumCharacters(t *testing.T) {
	for _, password := range []string{"1234567", "一二三四五六七"} {
		if Validate([]byte(password)) == nil {
			t.Fatal("accepted seven characters")
		}
	}
	for _, password := range []string{"12345678", "一二三四五六七八"} {
		if err := Validate([]byte(password)); err != nil {
			t.Fatalf("rejected eight characters: %v", err)
		}
	}
}

func TestFullPasswordVectors(t *testing.T) {
	for password, want := range map[string]string{
		"test-access-password-A": "dcEgwzCN",
		"test-access-password-B": "ExJCB0Xb",
		"长口令测试-1234567890AB":     "9sXnYaKC",
	} {
		if err := Validate([]byte(password)); err != nil {
			t.Fatal(err)
		}
		if got := Desktop([]byte(password)); got != want {
			t.Errorf("derivation mismatch: got %s, want %s", got, want)
		}
	}
}
