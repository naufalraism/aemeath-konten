package main

import (
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/naufalraism/aemeath-konten/handlers"
	"github.com/naufalraism/aemeath-konten/models"
)

const phone = "Mozilla/5.0 (iPhone; CPU iPhone OS 18_0 like Mac OS X) Mobile/15E148 Instagram 300.0"

// visit opens a short link as a stranger, without following it.
func visit(t *testing.T, base, method, code, agent, referer string) *http.Response {
	t.Helper()
	req, _ := http.NewRequest(method, base+"/r/"+code, nil)
	req.Header.Set("User-Agent", agent)
	if referer != "" {
		req.Header.Set("Referer", referer)
	}
	client := &http.Client{CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	res, err := client.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	res.Body.Close()
	return res
}

func (b *browser) links() []handlers.LinkOut {
	b.t.Helper()
	code, body := b.do("GET", "/api/links", "")
	var out []handlers.LinkOut
	if err := json.Unmarshal([]byte(body), &out); code != 200 || err != nil {
		b.t.Fatalf("GET /api/links: %d %s", code, body)
	}
	return out
}

func at(t *testing.T, day string) {
	t.Helper()
	d, err := time.ParseInLocation(time.DateOnly, day, time.Local)
	if err != nil {
		t.Fatal(err)
	}
	handlers.Now = func() time.Time { return d.Add(12 * time.Hour) }
	t.Cleanup(func() { handlers.Now = time.Now })
}

func TestShortLinks(t *testing.T) {
	b := loggedIn(t)
	content := b.add("Episode 1").ID
	at(t, "2026-12-20")

	code, body := b.do("POST", "/api/links", fmt.Sprintf(`{"code":"ep1","target":"https://github.com/naufalraism/aemeath","content_id":%d}`, content))
	if code != 201 || !strings.Contains(body, `"active":true`) {
		t.Fatalf("make a link: %d %s", code, body)
	}
	res := visit(t, b.base, "GET", "ep1", phone, "https://l.instagram.com/story?u=secret")
	if res.StatusCode != 302 || res.Header.Get("Location") != "https://github.com/naufalraism/aemeath" || res.Header.Get("Cache-Control") != "no-store" {
		t.Fatalf("visit: %d %v", res.StatusCode, res.Header)
	}
	visit(t, b.base, "GET", "EP1", "Mozilla/5.0 (Windows NT 10.0)", "") // typed by hand, in capitals
	// Neither of these is a person who clicked.
	visit(t, b.base, "HEAD", "ep1", phone, "")
	visit(t, b.base, "GET", "ep1", "facebookexternalhit/1.1", "")

	at(t, "2026-12-27")
	visit(t, b.base, "GET", "ep1", phone, "")
	if l := b.links(); len(l) != 1 || l[0].Clicks != 3 || l[0].ClicksWeek != 1 || l[0].ContentID == nil || *l[0].ContentID != content {
		t.Errorf("links: %+v, want 3 clicks, 1 this week", l)
	}

	code, body = b.do("GET", "/api/links/1/clicks?days=8", "")
	var days []handlers.DayClicks
	if err := json.Unmarshal([]byte(body), &days); code != 200 || err != nil || len(days) != 8 {
		t.Fatalf("clicks: %d %s", code, body)
	}
	if days[0] != (handlers.DayClicks{Day: "2026-12-20", Clicks: 2}) || days[1].Clicks != 0 || days[7] != (handlers.DayClicks{Day: "2026-12-27", Clicks: 1}) {
		t.Errorf("clicks per day: %+v", days)
	}
	if code, body := b.do("GET", "/api/links/1/clicks", ""); code != 200 || strings.Count(body, `"day"`) != 30 {
		t.Errorf("30 days without days=: %d %s", code, body)
	}
	for _, q := range []string{"0", "91"} {
		if code, _ := b.do("GET", "/api/links/1/clicks?days="+q, ""); code != 422 {
			t.Errorf("days=%s: %d, want 422", q, code)
		}
	}

	// Switched off: 404 for visitors, and the clicks stay.
	if code, body := b.do("PATCH", "/api/links/1", `{"active":false}`); code != 200 {
		t.Fatalf("switch off: %d %s", code, body)
	}
	if res := visit(t, b.base, "GET", "ep1", phone, ""); res.StatusCode != 404 {
		t.Errorf("visit a link that is off: %d", res.StatusCode)
	}
	if code, body := b.do("PATCH", "/api/links/1", `{"active":true,"target":"https://example.com/"}`); code != 200 {
		t.Fatalf("change: %d %s", code, body)
	}
	if res := visit(t, b.base, "GET", "ep1", "facebookexternalhit/1.1", ""); res.Header.Get("Location") != "https://example.com/" {
		t.Errorf("after the change: %v", res.Header)
	}
	// The content goes, its link stays.
	b.do("DELETE", fmt.Sprintf("/api/contents/%d", content), "")
	if l := b.links(); len(l) != 1 || l[0].Clicks != 3 || l[0].ContentID != nil {
		t.Errorf("after deleting the content: %+v", l)
	}
}

func TestLinkRefusals(t *testing.T) {
	b := loggedIn(t)
	b.do("POST", "/api/links", `{"code":"ep1","target":"https://example.com"}`)
	for _, bad := range []struct {
		body, want string
		code       int
	}{
		{`{"code":"ep1","target":"https://example.com"}`, "sudah dipakai", 409},
		{`{"code":"EP 1","target":"https://example.com"}`, `"rule":"pattern"`, 422},
		{`{"code":"ab","target":"https://example.com"}`, `"rule":"pattern"`, 422},
		{`{"code":"ep2","target":"http://example.com"}`, `"rule":"https"`, 422},
		{`{"code":"ep2","target":"javascript:alert(1)"}`, `"rule":"url"`, 422},
		{`{"code":"ep2","target":"https://example.com","content_id":99}`, "konten tidak ditemukan", 404},
	} {
		if code, body := b.do("POST", "/api/links", bad.body); code != bad.code || !strings.Contains(body, bad.want) {
			t.Errorf("%s: %d %s", bad.body, code, body)
		}
	}
	if code, body := b.do("PATCH", "/api/links/1", `{"target":"http://example.com"}`); code != 422 {
		t.Errorf("change to http: %d %s", code, body)
	}
	if n := len(b.links()); n != 1 {
		t.Errorf("%d links after the refusals, want 1", n)
	}
	for _, r := range [][3]string{{"PATCH", "/api/links/9", `{"active":false}`}, {"GET", "/api/links/9/clicks", ""}, {"GET", "/r/tidak-ada", ""}} {
		if code, _ := b.do(r[0], r[1], r[2]); code != 404 {
			t.Errorf("%s %s: %d, want 404", r[0], r[1], code)
		}
	}
	stranger := newBrowser(t, b.base)
	stranger.refreshToken()
	for _, r := range [][3]string{{"GET", "/api/links", ""}, {"POST", "/api/links", `{"code":"ep3","target":"https://example.com"}`}, {"PATCH", "/api/links/1", `{"active":false}`}, {"GET", "/api/links/1/clicks", ""}} {
		if code, _ := stranger.do(r[0], r[1], r[2]); code != 401 {
			t.Errorf("%s %s without a login: %d, want 401", r[0], r[1], code)
		}
	}
}

// The calendar asks for one month.
func TestContentsOfAMonth(t *testing.T) {
	b := loggedIn(t)
	b.add("tanpa tanggal")
	for _, day := range []string{"2026-11-30", "2026-12-01", "2026-12-31", "2027-01-01"} {
		b.do("POST", "/api/contents", fmt.Sprintf(`{"title":%q,"kind":"reel","publish_on":%q}`, day, day))
	}
	list := func(query string) string {
		_, body := b.do("GET", "/api/contents?"+query, "")
		var got []models.Content
		if err := json.Unmarshal([]byte(body), &got); err != nil {
			t.Fatalf("%s: %s", query, body)
		}
		var titles []string
		for _, c := range got {
			titles = append(titles, c.Title)
		}
		return strings.Join(titles, " ")
	}
	if got := list("from=2026-12-01&to=2026-12-31"); got != "2026-12-01 2026-12-31" {
		t.Errorf("December: %q", got)
	}
	b.move(2, "siap", 0)
	if got := list("status=siap"); got != "2026-11-30" {
		t.Errorf("status=siap: %q", got)
	}
	for _, q := range []string{"from=desember", "status=selesai"} {
		if code, _ := b.do("GET", "/api/contents?"+q, ""); code != 422 {
			t.Errorf("%s: %d, want 422", q, code)
		}
	}
}
