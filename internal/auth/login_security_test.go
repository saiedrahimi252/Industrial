package auth

import "testing"

func TestLoginLimiter(t *testing.T) {
	ip := "127.0.0.1:65123"
	ClearLoginAttempts(ip)
	for i := 0; i < loginMaxAttempts; i++ {
		if TooManyLoginAttempts(ip) {
			t.Fatal("limited too early")
		}
		RecordLoginAttempt(ip)
	}
	if !TooManyLoginAttempts(ip) {
		t.Fatal("expected limit")
	}
	ClearLoginAttempts(ip)
	if TooManyLoginAttempts(ip) {
		t.Fatal("clear failed")
	}
}
