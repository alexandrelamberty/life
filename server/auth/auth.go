// Package auth holds the server's credentials logic (sections 7, 14): device
// tokens, DAV app passwords, one-time pairing codes and the rate limiter for
// failed attempts.
package auth

import (
	"crypto/rand"
	"crypto/sha256"
	"encoding/base32"
	"encoding/base64"
	"encoding/hex"
	"strings"
	"sync"
	"time"
)

// NewToken returns a new 256-bit device token and the hash the server stores.
func NewToken() (token, hash string) {
	b := make([]byte, 32)
	rand.Read(b) // never fails (crypto/rand, Go 1.24+)
	token = base64.RawURLEncoding.EncodeToString(b)
	return token, HashToken(token)
}

// HashToken returns the stored form of a token: hex SHA-256.
func HashToken(token string) string {
	sum := sha256.Sum256([]byte(token))
	return hex.EncodeToString(sum[:])
}

// Pairing codes are 10 Crockford base32 characters (50 bits), shown as
// XXXXX-XXXXX. They are short-lived, single-use and rate limited.
var crockford = base32.NewEncoding("0123456789ABCDEFGHJKMNPQRSTVWXYZ").WithPadding(base32.NoPadding)

// PairingTTL is how long a pairing code stays valid.
const PairingTTL = 10 * time.Minute

// NewPairingCode returns a code to show the user and its stored hash.
func NewPairingCode() (code, hash string) {
	b := make([]byte, 7)
	rand.Read(b)
	c := crockford.EncodeToString(b)[:10]
	return c[:5] + "-" + c[5:], HashPairingCode(c)
}

// HashPairingCode normalises a code as typed (case, dashes, spaces, the
// look-alike letters O, I and L) and hashes it.
func HashPairingCode(code string) string {
	r := strings.NewReplacer("-", "", " ", "", "O", "0", "I", "1", "L", "1")
	sum := sha256.Sum256([]byte(r.Replace(strings.ToUpper(strings.TrimSpace(code)))))
	return hex.EncodeToString(sum[:])
}

// NewAppPassword returns a DAV app password (section 7) and its stored hash:
// 120 random bits as 24 Crockford base32 characters, shown in lower case in
// groups of six so it can be typed on a phone or a Mac.
func NewAppPassword() (password, hash string) {
	b := make([]byte, 15)
	rand.Read(b)
	c := strings.ToLower(crockford.EncodeToString(b))
	return c[:6] + "-" + c[6:12] + "-" + c[12:18] + "-" + c[18:], HashAppPassword(c)
}

// HashAppPassword normalises a password as typed, like a pairing code, and
// hashes it.
func HashAppPassword(password string) string { return HashPairingCode(password) }

// Limiter counts failed authentication attempts per key (an IP address or a
// device) in a sliding window and blocks a key that has too many.
type Limiter struct {
	Max    int
	Window time.Duration
	Now    func() time.Time // nil = time.Now

	mu    sync.Mutex
	fails map[string][]time.Time
}

// NewLimiter allows max failures per key in window.
func NewLimiter(max int, window time.Duration) *Limiter {
	return &Limiter{Max: max, Window: window, fails: map[string][]time.Time{}}
}

func (l *Limiter) now() time.Time {
	if l.Now != nil {
		return l.Now()
	}
	return time.Now()
}

// prune drops failures older than the window; the caller holds mu.
func (l *Limiter) prune(key string, now time.Time) []time.Time {
	fs := l.fails[key]
	i := 0
	for i < len(fs) && now.Sub(fs[i]) >= l.Window {
		i++
	}
	fs = fs[i:]
	if len(fs) == 0 {
		delete(l.fails, key)
	} else {
		l.fails[key] = fs
	}
	return fs
}

// Blocked reports whether key has used up its failures.
func (l *Limiter) Blocked(key string) bool {
	l.mu.Lock()
	defer l.mu.Unlock()
	return len(l.prune(key, l.now())) >= l.Max
}

// Fail records a failure for key.
func (l *Limiter) Fail(key string) {
	l.mu.Lock()
	defer l.mu.Unlock()
	now := l.now()
	l.fails[key] = append(l.prune(key, now), now)
	if len(l.fails) > 10000 { // bound memory: forget the quietest keys
		for k := range l.fails {
			l.prune(k, now)
		}
	}
}
