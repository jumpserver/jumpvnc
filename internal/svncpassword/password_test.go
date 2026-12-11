package svncpassword

import "testing"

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
