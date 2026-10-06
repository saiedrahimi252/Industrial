package auth

import "testing"

func TestSafeNextURL(t *testing.T) {
	tests := []struct {
		in, want string
	}{
		{"/section-select?next=/production/dashboard", "/section-select?next=/production/dashboard"},
		{"/production/dashboard", "/production/dashboard"},
		{"https://evil.example/", "/"},
		{"//evil.example/", "/"},
		{"\\evil.example", "/"},
		{"", "/"},
	}
	for _, tc := range tests {
		if got := SafeNextURL(tc.in, "/"); got != tc.want {
			t.Fatalf("SafeNextURL(%q) = %q, want %q", tc.in, got, tc.want)
		}
	}
}
