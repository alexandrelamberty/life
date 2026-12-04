package auth

import (
	"regexp"
	"testing"
	"time"
)

func TestToken(t *testing.T) {
	tok, hash := NewToken()
	tok2, _ := NewToken()
	if len(tok) != 43 || tok == tok2 {
		t.Errorf("token %q", tok)
	}
	if HashToken(tok) != hash || len(hash) != 64 {
		t.Error("hash mismatch")
	}
}

func TestPairingCode(t *testing.T) {
	code, hash := NewPairingCode()
	if !regexp.MustCompile(`^[0-9A-HJKMNP-TV-Z]{5}-[0-9A-HJKMNP-TV-Z]{5}$`).MatchString(code) {
		t.Fatalf("code %q", code)
	}
	for _, typed := range []string{code, " " + code[:5] + code[6:] + " ", toLower(code)} {
		if HashPairingCode(typed) != hash {
			t.Errorf("%q does not match %q", typed, code)
		}
	}
	if HashPairingCode("O0IL1-AAAAA") != HashPairingCode("00111-aaaaa") {
		t.Error("look-alike letters not normalised")
	}
}

func toLower(s string) string {
	b := []byte(s)
	for i, c := range b {
		if c >= 'A' && c <= 'Z' {
			b[i] = c + 32
		}
	}
	return string(b)
}

func TestLimiter(t *testing.T) {
	now := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	l := NewLimiter(3, time.Minute)
	l.Now = func() time.Time { return now }
	for range 3 {
		if l.Blocked("ip") {
			t.Fatal("blocked too early")
		}
		l.Fail("ip")
	}
	if !l.Blocked("ip") {
		t.Fatal("not blocked after 3 failures")
	}
	if l.Blocked("other") {
		t.Error("other key blocked")
	}
	now = now.Add(time.Minute)
	if l.Blocked("ip") {
		t.Error("still blocked after the window")
	}
}
