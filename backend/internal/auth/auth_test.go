package auth

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func TestPasswordsAndRecovery(t *testing.T) {
	hash, err := HashPassword("correct horse 42")
	if err != nil || !CheckPassword(hash, "correct horse 42") || CheckPassword(hash, "correct horse 43") || NeedsRehash(hash) {
		t.Fatal("password round trip")
	}
	if CheckPassword("garbage", "x") || !NeedsRehash("pbkdf2-sha256$1000$a$b") {
		t.Fatal("malformed hashes")
	}
	key, h, _ := NewRecoveryKey()
	if !strings.HasPrefix(key, "FP-") || !CheckRecoveryKey(h, strings.ToLower(key)) || !CheckRecoveryKey(h, strings.ReplaceAll(key, "-", " ")) {
		t.Fatal("recovery key should tolerate case and separators")
	}
	if ValidatePassword("short") == nil {
		t.Fatal("short password accepted")
	}
}

func cookieRequest(w *httptest.ResponseRecorder) *http.Request {
	r := httptest.NewRequest("GET", "/", nil)
	for _, c := range w.Result().Cookies() {
		r.AddCookie(c)
	}
	return r
}

func TestSessionsUnlocksAndCSRF(t *testing.T) {
	c, err := NewCookies(strings.Repeat("k", 32), true, time.Hour)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := NewCookies("short", true, 0); err == nil {
		t.Fatal("short secret accepted")
	}
	w := httptest.NewRecorder()
	c.SetSession(w, 7)
	if v, ok := c.SessionVersion(cookieRequest(w)); !ok || v != 7 {
		t.Fatal("session round trip")
	}
	forged := httptest.NewRequest("GET", "/", nil)
	forged.AddCookie(&http.Cookie{Name: SessionName, Value: "8:9999999999.AAAA"})
	if _, ok := c.SessionVersion(forged); ok {
		t.Fatal("forged session accepted")
	}
	c.Now = func() time.Time { return time.Now().Add(2 * time.Hour) }
	if _, ok := c.SessionVersion(cookieRequest(w)); ok {
		t.Fatal("expired session accepted")
	}
	c.Now = time.Now
	w = httptest.NewRecorder()
	c.SetUnlock(w, "node1", "hashA")
	r := cookieRequest(w)
	if !c.Unlocked(r, "node1", "hashA") || c.Unlocked(r, "node1", "hashB") || c.Unlocked(r, "node2", "hashA") {
		t.Fatal("unlocks must bind node and password")
	}
	w = httptest.NewRecorder()
	c.EnsureCSRF(w, httptest.NewRequest("GET", "/", nil))
	r = cookieRequest(w)
	token := w.Result().Cookies()[0].Value
	if c.ValidCSRF(r) {
		t.Fatal("CSRF valid without the header")
	}
	r.Header.Set("X-CSRF-Token", token)
	if !c.ValidCSRF(r) {
		t.Fatal("CSRF pair refused")
	}
}
