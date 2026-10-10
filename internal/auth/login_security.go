package auth

import (
	"net"
	"net/url"
	"strings"
	"sync"
	"time"
)

var loginLimiter = struct {
	sync.Mutex
	attempts map[string][]time.Time
}{attempts: map[string][]time.Time{}}

const loginMaxAttempts = 5
const loginWindow = 5 * time.Minute

func loginKey(remoteAddr string) string {
	if host, _, err := net.SplitHostPort(remoteAddr); err == nil {
		return host
	}
	return strings.TrimSpace(remoteAddr)
}

func TooManyLoginAttempts(remoteAddr string) bool {
	key := loginKey(remoteAddr)
	now := time.Now()
	loginLimiter.Lock()
	defer loginLimiter.Unlock()
	kept := loginLimiter.attempts[key][:0]
	for _, t := range loginLimiter.attempts[key] {
		if now.Sub(t) < loginWindow {
			kept = append(kept, t)
		}
	}
	loginLimiter.attempts[key] = kept
	return len(kept) >= loginMaxAttempts
}

func RecordLoginAttempt(remoteAddr string) {
	key := loginKey(remoteAddr)
	loginLimiter.Lock()
	loginLimiter.attempts[key] = append(loginLimiter.attempts[key], time.Now())
	loginLimiter.Unlock()
}

func ClearLoginAttempts(remoteAddr string) {
	key := loginKey(remoteAddr)
	loginLimiter.Lock()
	delete(loginLimiter.attempts, key)
	loginLimiter.Unlock()
}

func SafeNextURL(candidate, fallback string) string {
	if candidate == "" {
		return fallback
	}
	u, err := url.Parse(candidate)
	if err != nil || u.IsAbs() || u.Host != "" || strings.HasPrefix(candidate, "//") || strings.Contains(candidate, "\\") || !strings.HasPrefix(candidate, "/") {
		return fallback
	}
	return candidate
}
