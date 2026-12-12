// Package auth holds the owner's credentials and the signed cookies Flowerpress
// issues: the session, the CSRF token, and per-node unlocks for
// password-protected resources.
package auth

import (
	"crypto/hmac"
	"crypto/pbkdf2"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/base32"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"fmt"
	"net/http"
	"strconv"
	"strings"
	"time"
)

const (
	iterations  = 600_000
	saltBytes   = 16
	keyBytes    = 32
	hashPrefix  = "pbkdf2-sha256"
	SessionName = "flowerpress_session"
	CSRFName    = "flowerpress_csrf"
	unlockName  = "flowerpress_unlock_"
)

// HashPassword returns a self-describing PBKDF2-SHA256 hash.
func HashPassword(password string) (string, error) {
	salt := make([]byte, saltBytes)
	if _, err := rand.Read(salt); err != nil {
		return "", err
	}
	key, err := pbkdf2.Key(sha256.New, password, salt, iterations, keyBytes)
	if err != nil {
		return "", err
	}
	return fmt.Sprintf("%s$%d$%s$%s", hashPrefix, iterations,
		base64.RawStdEncoding.EncodeToString(salt), base64.RawStdEncoding.EncodeToString(key)), nil
}

// CheckPassword compares in constant time.
func CheckPassword(hash, password string) bool {
	parts := strings.Split(hash, "$")
	if len(parts) != 4 || parts[0] != hashPrefix {
		return false
	}
	n, err := strconv.Atoi(parts[1])
	if err != nil || n < 1 {
		return false
	}
	salt, err1 := base64.RawStdEncoding.DecodeString(parts[2])
	want, err2 := base64.RawStdEncoding.DecodeString(parts[3])
	if err1 != nil || err2 != nil {
		return false
	}
	got, err := pbkdf2.Key(sha256.New, password, salt, n, len(want))
	return err == nil && subtle.ConstantTimeCompare(got, want) == 1
}

// NeedsRehash reports a hash made with fewer iterations than today's.
func NeedsRehash(hash string) bool {
	parts := strings.Split(hash, "$")
	n, _ := strconv.Atoi(parts[min(1, len(parts)-1)])
	return len(parts) != 4 || n < iterations
}

// ValidatePassword sets the floor for owner passwords.
func ValidatePassword(password string) error {
	if len(password) < 12 {
		return errors.New("use a password of at least 12 characters")
	}
	if len(password) > 1024 {
		return errors.New("that password is too long")
	}
	return nil
}

// NewRecoveryKey returns a key shown once (FP-XXXX-XXXX-XXXX-XXXX, 80 bits)
// and the hash to store.
func NewRecoveryKey() (key, hash string, err error) {
	raw := make([]byte, 10)
	if _, err := rand.Read(raw); err != nil {
		return "", "", err
	}
	text := base32.StdEncoding.WithPadding(base32.NoPadding).EncodeToString(raw)
	key = "FP-" + text[0:4] + "-" + text[4:8] + "-" + text[8:12] + "-" + text[12:16]
	return key, HashToken(normalizeRecovery(key)), nil
}

// CheckRecoveryKey compares a typed key with the stored hash.
func CheckRecoveryKey(hash, key string) bool {
	return EqualToken(HashToken(normalizeRecovery(key)), hash)
}

func normalizeRecovery(key string) string {
	var b strings.Builder
	for _, r := range strings.ToUpper(key) {
		if r >= 'A' && r <= 'Z' || r >= '0' && r <= '9' {
			b.WriteRune(r)
		}
	}
	out := b.String()
	if len(out) == 18 && strings.HasPrefix(out, "FP") {
		out = out[2:]
	}
	return out
}

// RandomToken returns n random bytes as URL-safe base64.
func RandomToken(n int) string {
	b := make([]byte, n)
	if _, err := rand.Read(b); err != nil {
		panic(err)
	}
	return base64.RawURLEncoding.EncodeToString(b)
}

// HashToken is the stored form of a bearer token.
func HashToken(token string) string {
	sum := sha256.Sum256([]byte(token))
	return hex.EncodeToString(sum[:])
}

// EqualToken compares two strings in constant time.
func EqualToken(a, b string) bool {
	return subtle.ConstantTimeCompare([]byte(a), []byte(b)) == 1
}

// Cookies signs and checks Flowerpress's cookies.
type Cookies struct {
	secret   []byte
	Secure   bool
	Lifetime time.Duration
	Now      func() time.Time
}

// NewCookies needs a secret of at least 32 bytes.
func NewCookies(secret string, secure bool, lifetime time.Duration) (*Cookies, error) {
	if len(secret) < 32 {
		return nil, errors.New("SESSION_SECRET must be at least 32 characters")
	}
	if lifetime <= 0 {
		lifetime = 30 * 24 * time.Hour
	}
	return &Cookies{secret: []byte(secret), Secure: secure, Lifetime: lifetime, Now: time.Now}, nil
}

func (c *Cookies) sign(purpose, value string) string {
	mac := hmac.New(sha256.New, c.secret)
	mac.Write([]byte(purpose))
	mac.Write([]byte{0})
	mac.Write([]byte(value))
	return value + "." + base64.RawURLEncoding.EncodeToString(mac.Sum(nil))
}

func (c *Cookies) verify(purpose, signed string) (string, bool) {
	i := strings.LastIndexByte(signed, '.')
	if i < 0 {
		return "", false
	}
	value := signed[:i]
	return value, hmac.Equal([]byte(c.sign(purpose, value)), []byte(signed))
}

func (c *Cookies) set(w http.ResponseWriter, name, value string, maxAge time.Duration, httpOnly bool) {
	http.SetCookie(w, &http.Cookie{
		Name: name, Value: value, Path: "/", MaxAge: int(maxAge.Seconds()),
		HttpOnly: httpOnly, Secure: c.Secure, SameSite: http.SameSiteLaxMode,
	})
}

func (c *Cookies) clear(w http.ResponseWriter, name string) {
	http.SetCookie(w, &http.Cookie{Name: name, Value: "", Path: "/", MaxAge: -1, HttpOnly: true, Secure: c.Secure, SameSite: http.SameSiteLaxMode})
}

// SetSession signs the owner in, bound to their session version.
func (c *Cookies) SetSession(w http.ResponseWriter, version int64) {
	expires := c.Now().Add(c.Lifetime).Unix()
	c.set(w, SessionName, c.sign("session", fmt.Sprintf("%d:%d", version, expires)), c.Lifetime, true)
}

// ClearSession signs out this browser.
func (c *Cookies) ClearSession(w http.ResponseWriter) { c.clear(w, SessionName) }

// SessionVersion returns the version a valid, unexpired session carries.
func (c *Cookies) SessionVersion(r *http.Request) (int64, bool) {
	cookie, err := r.Cookie(SessionName)
	if err != nil {
		return 0, false
	}
	value, ok := c.verify("session", cookie.Value)
	if !ok {
		return 0, false
	}
	version, expires, ok := strings.Cut(value, ":")
	v, err1 := strconv.ParseInt(version, 10, 64)
	e, err2 := strconv.ParseInt(expires, 10, 64)
	if !ok || err1 != nil || err2 != nil || c.Now().Unix() > e {
		return 0, false
	}
	return v, true
}

// EnsureCSRF issues the double-submit token cookie if missing. The frontend
// reads it and echoes it in X-CSRF-Token.
func (c *Cookies) EnsureCSRF(w http.ResponseWriter, r *http.Request) {
	if cookie, err := r.Cookie(CSRFName); err == nil && len(cookie.Value) >= 32 {
		return
	}
	c.set(w, CSRFName, RandomToken(32), 365*24*time.Hour, false)
}

// ValidCSRF checks the header against the cookie.
func (c *Cookies) ValidCSRF(r *http.Request) bool {
	cookie, err := r.Cookie(CSRFName)
	header := r.Header.Get("X-CSRF-Token")
	return err == nil && len(cookie.Value) >= 32 && EqualToken(cookie.Value, header)
}

// SetUnlock remembers, for this browser, that a password-protected node was
// unlocked with its current password (the hash prefix binds it, so changing
// the password revokes unlocks).
func (c *Cookies) SetUnlock(w http.ResponseWriter, nodeID, passwordHash string) {
	lifetime := 12 * time.Hour
	expires := c.Now().Add(lifetime).Unix()
	c.set(w, unlockName+nodeID, c.sign("unlock:"+nodeID+":"+passwordHash, strconv.FormatInt(expires, 10)), lifetime, true)
}

// Unlocked reports a valid unlock cookie for the node.
func (c *Cookies) Unlocked(r *http.Request, nodeID, passwordHash string) bool {
	cookie, err := r.Cookie(unlockName + nodeID)
	if err != nil {
		return false
	}
	value, ok := c.verify("unlock:"+nodeID+":"+passwordHash, cookie.Value)
	expires, err := strconv.ParseInt(value, 10, 64)
	return ok && err == nil && c.Now().Unix() <= expires
}
