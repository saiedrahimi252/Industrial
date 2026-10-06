package auth

import "testing"

func TestSafeNextURL(t *testing.T) {
	if got:=SafeNextURL("/section-select?next=/x","/"); got!="/section-select?next=/x" { t.Fatal(got) }
	for _,bad:=range []string{"https://evil.example","//evil.example","\\evil","evil"} {
		if got:=SafeNextURL(bad,"/"); got!="/" { t.Fatalf("%q => %q",bad,got) }
	}
}

func TestLoginLimiter(t *testing.T) {
	ip:="127.0.0.1:65123"
	ClearLoginAttempts(ip)
	for i:=0;i<loginMaxAttempts;i++ { if TooManyLoginAttempts(ip) { t.Fatal("limited too early") }; RecordLoginAttempt(ip) }
	if !TooManyLoginAttempts(ip) { t.Fatal("expected limit") }
	ClearLoginAttempts(ip)
	if TooManyLoginAttempts(ip) { t.Fatal("clear failed") }
}
