package main

import (
	"bytes"
	"net/http"
	"strings"
	"sync"
	"testing"
	"time"
)

func (b *browser) login(email, password string) {
	b.t.Helper()
	b.refreshToken()
	if code, body := b.do("POST", "/api/login", `{"email":"`+email+`","password":"`+password+`"}`); code != 200 {
		b.t.Fatalf("login %s: %d %s", email, code, body)
	}
	b.refreshToken()
}

type safeBuffer struct {
	mu sync.Mutex
	b  bytes.Buffer
}

func (s *safeBuffer) Write(p []byte) (int, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.b.Write(p)
}

// line returns the log line that has all the parts, waiting a moment: a line
// is written after the answer has been sent.
func (s *safeBuffer) line(parts ...string) string {
	for range 100 {
		s.mu.Lock()
		text := s.b.String()
		s.mu.Unlock()
	next:
		for l := range strings.Lines(text) {
			for _, p := range parts {
				if !strings.Contains(l, p) {
					continue next
				}
			}
			return l
		}
		time.Sleep(20 * time.Millisecond)
	}
	return ""
}

// Who, when and from where: the log answers all three for a deleted content.
func TestLogSaysWho(t *testing.T) {
	log := &safeBuffer{}
	b, addUser := newServerWithLog(t, log)
	addUser("Naufal", "naufal@example.com", "rahasia-sekali")
	addUser("Teman", "teman@example.com", "rahasia-teman")
	b.login("naufal@example.com", "rahasia-sekali")
	if code, body := b.do("POST", "/api/contents", `{"title":"Ide","kind":"reel"}`); code != 201 {
		t.Fatalf("create: %d %s", code, body)
	}
	friend := newBrowser(t, b.base)
	friend.login("teman@example.com", "rahasia-teman")
	if code, body := friend.do("DELETE", "/api/contents/1", ""); code != 204 {
		t.Fatalf("delete: %d %s", code, body)
	}
	for _, parts := range [][]string{
		{`"path":"/api/login"`, `"user":"1"`},
		{`"path":"/api/login"`, `"user":"2"`},
		{`"method":"DELETE"`, `"path":"/api/contents/1"`, `"user":"2"`, `"time":`, `"remote":"127.0.0.1`},
	} {
		if log.line(parts...) == "" {
			t.Errorf("no log line with %v", parts)
		}
	}
}

// Behind "tailscale serve" every connection comes from this computer; the
// real address is in X-Forwarded-For. Without it, two people would share the
// five login attempts, and the log could not say from where.
func TestAddressBehindTailscale(t *testing.T) {
	log := &safeBuffer{}
	b, _ := newServerWithLog(t, log)
	get := func(ip string) {
		req, _ := http.NewRequest("GET", b.base+"/api/me", nil)
		req.Header.Set("X-Forwarded-For", ip)
		res, err := b.client.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		_ = res.Body.Close()
	}
	get("100.101.102.103")
	if log.line(`"remote":"100.101.102.103`) == "" {
		t.Error("the log has the proxy's address instead of the visitor's")
	}
}

// The docs list every route and its fields: only for the two of us.
func TestDocsNeedALogin(t *testing.T) {
	b, addUser := newServer(t)
	addUser("Naufal", "naufal@example.com", "rahasia-sekali")
	pages := []string{"/docs", "/openapi.json", "/client.ts", "/schemas.ts", "/hooks.ts"}
	for _, p := range pages {
		if code, _ := b.do("GET", p, ""); code != 401 {
			t.Errorf("%s without a login: %d, want 401", p, code)
		}
	}
	b.login("naufal@example.com", "rahasia-sekali")
	for _, p := range pages {
		if code, _ := b.do("GET", p, ""); code != 200 {
			t.Errorf("%s after the login: %d, want 200", p, code)
		}
	}
}
