package main

import (
	"bytes"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/http/cookiejar"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/naufalraism/aemeath/db/sqlite"

	"github.com/naufalraism/aemeath-konten/auth"
	"github.com/naufalraism/aemeath-konten/models"
)

// browser talks to a test server the way the web app does: it keeps cookies
// and sends the CSRF token on every write.
type browser struct {
	t       *testing.T
	base    string
	client  *http.Client
	token   string
	uploads string // where the server stores attachments
}

func newServer(t *testing.T) (*browser, func(name, email, password string)) {
	t.Helper()
	return newServerWithLog(t, io.Discard)
}

// newServerWithLog writes what the app logs to w, as JSON.
func newServerWithLog(t *testing.T, w io.Writer) (*browser, func(name, email, password string)) {
	t.Helper()
	database, err := sqlite.Open(filepath.Join(t.TempDir(), "test.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = database.Close() })
	if err := models.Migrate(database.DB); err != nil {
		t.Fatal(err)
	}
	uploads := filepath.Join(t.TempDir(), "uploads")
	app, err := newApp(database, config{InsecureCookies: true, UploadDir: uploads})
	if err != nil {
		t.Fatal(err)
	}
	app.SetLogger(slog.New(slog.NewJSONHandler(w, nil)))
	srv := httptest.NewServer(app)
	t.Cleanup(srv.Close)

	addUser := func(name, email, password string) {
		hash, err := auth.Hash(password)
		if err != nil {
			t.Fatal(err)
		}
		if err := database.DB.Create(&models.User{Name: name, Email: email, PasswordHash: hash}).Error; err != nil {
			t.Fatal(err)
		}
	}
	b := newBrowser(t, srv.URL)
	b.uploads = uploads
	return b, addUser
}

func newBrowser(t *testing.T, base string) *browser {
	jar, _ := cookiejar.New(nil)
	return &browser{t: t, base: base, client: &http.Client{Jar: jar, Timeout: 30 * time.Second}}
}

// refreshToken asks for a CSRF token, as the web app does at start and after
// a login.
func (b *browser) refreshToken() {
	b.t.Helper()
	code, body := b.do("GET", "/api/csrf", "")
	if code != 200 {
		b.t.Fatalf("GET /api/csrf: %d %s", code, body)
	}
	var out struct{ Token string }
	if err := json.Unmarshal([]byte(body), &out); err != nil || out.Token == "" {
		b.t.Fatalf("GET /api/csrf: %s", body)
	}
	b.token = out.Token
}

func (b *browser) do(method, path, body string) (int, string) {
	b.t.Helper()
	var rd io.Reader
	if body != "" {
		rd = strings.NewReader(body)
	}
	req, err := http.NewRequest(method, b.base+path, rd)
	if err != nil {
		b.t.Fatal(err)
	}
	if body != "" {
		req.Header.Set("Content-Type", "application/json")
	}
	if b.token != "" {
		req.Header.Set("X-CSRF-Token", b.token)
	}
	res, err := b.client.Do(req)
	if err != nil {
		b.t.Fatal(err)
	}
	defer res.Body.Close()
	out, _ := io.ReadAll(res.Body)
	return res.StatusCode, string(bytes.TrimSpace(out))
}

func TestLoginLogoutAndMe(t *testing.T) {
	b, addUser := newServer(t)
	addUser("Naufal", "naufal@example.com", "rahasia-sekali")

	if code, _ := b.do("GET", "/api/me", ""); code != 401 {
		t.Fatalf("GET /api/me before login: %d, want 401", code)
	}

	b.refreshToken()
	code, body := b.do("POST", "/api/login", `{"email":"Naufal@Example.com","password":"rahasia-sekali"}`)
	if code != 200 || !strings.Contains(body, `"name":"Naufal"`) || strings.Contains(body, "pbkdf2") {
		t.Fatalf("login: %d %s", code, body)
	}

	if code, body := b.do("GET", "/api/me", ""); code != 200 || !strings.Contains(body, `"email":"naufal@example.com"`) {
		t.Fatalf("GET /api/me after login: %d %s", code, body)
	}

	// The session id changed at login, and with it the CSRF secret.
	if code, _ := b.do("POST", "/api/logout", ""); code != 403 {
		t.Fatalf("logout with the token from before the login: %d, want 403", code)
	}
	b.refreshToken()
	if code, body := b.do("POST", "/api/logout", ""); code != 204 || body != "" {
		t.Fatalf("logout: %d %q", code, body)
	}
	if code, _ := b.do("GET", "/api/me", ""); code != 401 {
		t.Fatalf("GET /api/me after logout: %d, want 401", code)
	}
}

func TestLoginRefusals(t *testing.T) {
	b, addUser := newServer(t)
	addUser("Naufal", "naufal@example.com", "rahasia-sekali")
	b.refreshToken()

	cases := []struct{ name, body, want string }{
		{"wrong password", `{"email":"naufal@example.com","password":"salah-salah"}`, "email atau password salah"},
		{"no such email", `{"email":"siapa@example.com","password":"rahasia-sekali"}`, "email atau password salah"},
	}
	for _, c := range cases {
		code, body := b.do("POST", "/api/login", c.body)
		if code != 401 || !strings.Contains(body, c.want) {
			t.Errorf("%s: %d %s", c.name, code, body)
		}
	}

	// Validation: 422 with the rule and its value, for the web app's own message.
	code, body := b.do("POST", "/api/login", `{"email":"bukan-email","password":""}`)
	if code != 422 || !strings.Contains(body, `"rule":"email"`) || !strings.Contains(body, `"rule":"required"`) {
		t.Fatalf("invalid body: %d %s", code, body)
	}

	// Without the CSRF token the write is refused before the handler runs.
	b.token = ""
	if code, _ := b.do("POST", "/api/login", `{"email":"naufal@example.com","password":"rahasia-sekali"}`); code != 403 {
		t.Fatalf("login without a CSRF token: %d, want 403", code)
	}
}

func TestLoginIsRateLimited(t *testing.T) {
	b, _ := newServer(t)
	b.refreshToken()
	var codes []int
	for range 6 {
		code, _ := b.do("POST", "/api/login", `{"email":"a@example.com","password":"x"}`)
		codes = append(codes, code)
	}
	for i, code := range codes[:5] {
		if code != 401 {
			t.Fatalf("attempt %d: %d, want 401 (all: %v)", i+1, code, codes)
		}
	}
	if codes[5] != 429 {
		t.Fatalf("attempt 6: %d, want 429 (all: %v)", codes[5], codes)
	}
}

func TestChangePassword(t *testing.T) {
	b, addUser := newServer(t)
	addUser("Naufal", "naufal@example.com", "rahasia-sekali")
	b.refreshToken()
	if code, body := b.do("POST", "/api/login", `{"email":"naufal@example.com","password":"rahasia-sekali"}`); code != 200 {
		t.Fatalf("login: %d %s", code, body)
	}
	b.refreshToken()

	code, body := b.do("PUT", "/api/me/password", `{"old_password":"rahasia-sekali","new_password":"pendek"}`)
	if code != 422 || !strings.Contains(body, `"rule":"min"`) || !strings.Contains(body, `"param":"8"`) {
		t.Fatalf("too short: %d %s", code, body)
	}
	if code, body := b.do("PUT", "/api/me/password", `{"old_password":"bukan-ini","new_password":"password-baru-1"}`); code != 422 || !strings.Contains(body, "password lama salah") {
		t.Fatalf("wrong old password: %d %s", code, body)
	}
	if code, body := b.do("PUT", "/api/me/password", `{"old_password":"rahasia-sekali","new_password":"password-baru-1"}`); code != 204 {
		t.Fatalf("change: %d %s", code, body)
	}
	// Still logged in after the change (the session got a new id).
	if code, _ := b.do("GET", "/api/me", ""); code != 200 {
		t.Fatalf("GET /api/me after the change: %d", code)
	}

	// Only the new password works now.
	other := newBrowser(t, b.base)
	other.refreshToken()
	if code, _ := other.do("POST", "/api/login", `{"email":"naufal@example.com","password":"rahasia-sekali"}`); code != 401 {
		t.Fatalf("old password still works: %d", code)
	}
	if code, _ := other.do("POST", "/api/login", `{"email":"naufal@example.com","password":"password-baru-1"}`); code != 200 {
		t.Fatalf("new password refused: %d", code)
	}
}

func TestPasswordHash(t *testing.T) {
	h1, err := auth.Hash("rahasia")
	if err != nil {
		t.Fatal(err)
	}
	h2, _ := auth.Hash("rahasia")
	if h1 == h2 || !strings.HasPrefix(h1, "pbkdf2-sha256$600000$") {
		t.Fatalf("hashes %q %q: want a random salt and the scheme prefix", h1, h2)
	}
	if ok, err := auth.Check(h1, "rahasia"); !ok || err != nil {
		t.Fatalf("right password: %v %v", ok, err)
	}
	if ok, _ := auth.Check(h1, "Rahasia"); ok {
		t.Fatal("wrong password accepted")
	}
	for _, bad := range []string{"", "plain", "md5$1$a$b", "pbkdf2-sha256$x$AAAA$AAAA", "pbkdf2-sha256$1$$AAAA"} {
		if _, err := auth.Check(bad, "x"); err == nil {
			t.Errorf("Check(%q): no error", bad)
		}
	}
}

func TestSeed(t *testing.T) {
	database, err := sqlite.Open(filepath.Join(t.TempDir(), "seed.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = database.Close() })

	for _, args := range [][]string{nil, {"Naufal"}, {"", "a@example.com"}, {"Naufal", "bukan email"}, {"Naufal", "Naufal <a@example.com>"}} {
		if err := seed(database.DB, args); err == nil {
			t.Errorf("seed(%q): no error", args)
		}
	}
	if err := seed(database.DB, []string{"Naufal", "Naufal@Example.com"}); err != nil {
		t.Fatal(err)
	}
	var first models.User
	if err := database.DB.First(&first, "email = ?", "naufal@example.com").Error; err != nil {
		t.Fatal(err)
	}
	// Again for the same email: the same account, a new password.
	if err := seed(database.DB, []string{"Naufal R", "naufal@example.com"}); err != nil {
		t.Fatal(err)
	}
	var again models.User
	database.DB.First(&again, first.ID)
	var count int64
	database.DB.Model(&models.User{}).Count(&count)
	if count != 1 || again.Name != "Naufal R" || again.PasswordHash == first.PasswordHash {
		t.Fatalf("after a second seed: %d users, %+v", count, again)
	}
}

// A reload on a page of the React app gets index.html, not 404.
func TestWebPagesServeTheApp(t *testing.T) {
	dir := t.TempDir()
	if err := os.MkdirAll(filepath.Join(dir, "web", "dist"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "web", "dist", "index.html"), []byte("<div id=root></div>"), 0o644); err != nil {
		t.Fatal(err)
	}
	t.Chdir(dir)
	b, _ := newServer(t)
	for _, page := range append([]string{"/"}, webPages...) {
		page = strings.ReplaceAll(page, "{id}", "7")
		if code, body := b.do("GET", page, ""); code != 200 || !strings.Contains(body, "root") {
			t.Errorf("GET %s: %d %q", page, code, body)
		}
	}
	if code, _ := b.do("GET", "/tidak-ada", ""); code != 404 {
		t.Errorf("GET /tidak-ada: %d, want 404", code)
	}
}
