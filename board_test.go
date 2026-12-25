package main

import (
	"bufio"
	"encoding/json"
	"fmt"
	"net/http"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/naufalraism/aemeath-konten/models"
)

// login returns a new browser that is logged in as email.
func login(t *testing.T, base, email, password string) *browser {
	t.Helper()
	b := newBrowser(t, base)
	b.refreshToken()
	if code, body := b.do("POST", "/api/login", fmt.Sprintf(`{"email":%q,"password":%q}`, email, password)); code != 200 {
		t.Fatalf("login %s: %d %s", email, code, body)
	}
	b.refreshToken()
	return b
}

func (b *browser) add(title string) models.Content {
	b.t.Helper()
	code, body := b.do("POST", "/api/contents", fmt.Sprintf(`{"title":%q,"kind":"reel"}`, title))
	if code != 201 {
		b.t.Fatalf("add %s: %d %s", title, code, body)
	}
	var c models.Content
	if err := json.Unmarshal([]byte(body), &c); err != nil {
		b.t.Fatal(err)
	}
	return c
}

// column lists the titles of one column from top to bottom.
func (b *browser) column(status string) string {
	b.t.Helper()
	code, body := b.do("GET", "/api/contents", "")
	if code != 200 {
		b.t.Fatalf("GET /api/contents: %d %s", code, body)
	}
	var all []models.Content
	if err := json.Unmarshal([]byte(body), &all); err != nil {
		b.t.Fatal(err)
	}
	var titles []string
	for _, c := range all {
		if c.Status == status {
			titles = append(titles, c.Title)
		}
	}
	return strings.Join(titles, " ")
}

func (b *browser) move(id uint, status string, position int) (int, string) {
	b.t.Helper()
	return b.do("PUT", fmt.Sprintf("/api/contents/%d/move", id), fmt.Sprintf(`{"status":%q,"position":%d}`, status, position))
}

func TestBoardNeedsLogin(t *testing.T) {
	b, _ := newServer(t)
	b.refreshToken()
	for _, r := range [][3]string{
		{"GET", "/api/users", ""},
		{"GET", "/api/contents", ""},
		{"GET", "/api/events", ""},
		{"POST", "/api/contents", `{"title":"A","kind":"reel"}`},
		{"PUT", "/api/contents/1/move", `{"status":"draf","position":0}`},
	} {
		if code, _ := b.do(r[0], r[1], r[2]); code != 401 {
			t.Errorf("%s %s without a login: %d, want 401", r[0], r[1], code)
		}
	}
}

func TestAddContent(t *testing.T) {
	srv, addUser := newServer(t)
	addUser("Naufal", "naufal@example.com", "rahasia-sekali")
	addUser("Teman", "teman@example.com", "rahasia-sekali")
	b := login(t, srv.base, "naufal@example.com", "rahasia-sekali")

	if code, body := b.do("GET", "/api/users", ""); code != 200 || body != `[{"id":1,"name":"Naufal"},{"id":2,"name":"Teman"}]` {
		t.Errorf("GET /api/users: %d %s", code, body)
	}
	if code, body := b.do("GET", "/api/contents", ""); code != 200 || body != "[]" {
		t.Errorf("empty board: %d %s, want []", code, body)
	}

	c := b.add("  Episode 1  ")
	if c.Title != "Episode 1" || c.Status != "ide" || c.PICID != 1 || c.PublishOn != nil || c.Position != 0 {
		t.Errorf("added: %+v", c)
	}
	code, body := b.do("POST", "/api/contents", `{"title":"Episode 2","kind":"story","publish_on":"2026-12-31","pic_id":2}`)
	if code != 201 || !strings.Contains(body, `"publish_on":"2026-12-31"`) || !strings.Contains(body, `"pic_id":2`) || !strings.Contains(body, `"position":1`) {
		t.Errorf("add with a date and a person: %d %s", code, body)
	}

	for _, bad := range []struct{ body, field, rule string }{
		{`{"title":"","kind":"reel"}`, "title", "required"},
		{`{"title":"   ","kind":"reel"}`, "title", "required"},
		{`{"title":"` + strings.Repeat("a", 121) + `","kind":"reel"}`, "title", "max"},
		{`{"title":"A","kind":"foto"}`, "kind", "oneof"},
		{`{"title":"A","kind":"reel","publish_on":"31-12-2026"}`, "publish_on", "pattern"},
		{`{"title":"A","kind":"reel","publish_on":"2026-02-30"}`, "publish_on", "date"},
		{`{"title":"A","kind":"reel","pic_id":99}`, "pic_id", "exists"},
	} {
		code, body := b.do("POST", "/api/contents", bad.body)
		if code != 422 || !strings.Contains(body, `"field":"`+bad.field+`","rule":"`+bad.rule+`"`) {
			t.Errorf("%.60s: %d %s, want 422 %s/%s", bad.body, code, body, bad.field, bad.rule)
		}
	}
	if got := b.column("ide"); got != "Episode 1 Episode 2" {
		t.Errorf("after the refused ones: %q", got)
	}
}

func TestMoveContent(t *testing.T) {
	srv, addUser := newServer(t)
	addUser("Naufal", "naufal@example.com", "rahasia-sekali")
	b := login(t, srv.base, "naufal@example.com", "rahasia-sekali")
	ids := map[string]uint{}
	for _, title := range []string{"A", "B", "C", "D"} {
		ids[title] = b.add(title).ID
	}

	for _, step := range []struct {
		card, status string
		position     int
		ide, draf    string
	}{
		{"C", "ide", 0, "C A B D", ""},   // up
		{"C", "ide", 2, "A B C D", ""},   // down
		{"D", "ide", 3, "A B C D", ""},   // nowhere
		{"B", "draf", 0, "A C D", "B"},   // to an empty column
		{"D", "draf", 0, "A C", "D B"},   // to the top
		{"A", "draf", 1, "C", "D A B"},   // to the middle
		{"C", "draf", 99, "", "D A B C"}, // past the end
		{"A", "ide", 0, "A", "D B C"},    // back
	} {
		code, body := b.move(ids[step.card], step.status, step.position)
		if code != 200 {
			t.Fatalf("move %s: %d %s", step.card, code, body)
		}
		if ide, draf := b.column("ide"), b.column("draf"); ide != step.ide || draf != step.draf {
			t.Fatalf("%s to %s %d: ide %q draf %q, want %q %q", step.card, step.status, step.position, ide, draf, step.ide, step.draf)
		}
	}

	if code, _ := b.move(999, "draf", 0); code != 404 {
		t.Errorf("no such content: %d, want 404", code)
	}
	if code, body := b.move(ids["A"], "selesai", 0); code != 422 || !strings.Contains(body, `"rule":"oneof"`) {
		t.Errorf("no such column: %d %s", code, body)
	}
	if code, body := b.move(ids["A"], "draf", -1); code != 422 || !strings.Contains(body, `"rule":"min"`) {
		t.Errorf("position -1: %d %s", code, body)
	}
	if code, body := b.do("PUT", fmt.Sprintf("/api/contents/%d/move", ids["A"]), `{"status":"draf"}`); code != 422 || !strings.Contains(body, `"field":"position"`) {
		t.Errorf("no position: %d %s", code, body)
	}
}

// Two people move cards at the same moment: every move succeeds, no card is
// lost, and no two cards share a place.
func TestTwoPeopleMoveAtOnce(t *testing.T) {
	srv, addUser := newServer(t)
	addUser("Naufal", "naufal@example.com", "rahasia-sekali")
	addUser("Teman", "teman@example.com", "rahasia-sekali")
	people := []*browser{
		login(t, srv.base, "naufal@example.com", "rahasia-sekali"),
		login(t, srv.base, "teman@example.com", "rahasia-sekali"),
	}
	var ids []uint
	for i := range 10 {
		ids = append(ids, people[0].add(fmt.Sprint("K", i)).ID)
	}
	columns := []string{"ide", "draf", "siap", "tayang"}
	var wg sync.WaitGroup
	for p, b := range people {
		for worker := range 4 {
			wg.Go(func() {
				for i := range 15 {
					n := p*7 + worker*3 + i
					if code, body := b.move(ids[n%len(ids)], columns[n%4], n%3); code != 200 {
						t.Errorf("move: %d %s", code, body)
					}
				}
			})
		}
	}
	wg.Wait()

	_, body := people[0].do("GET", "/api/contents", "")
	var all []models.Content
	if err := json.Unmarshal([]byte(body), &all); err != nil || len(all) != 10 {
		t.Fatalf("%d contents after the moves (%v), want 10", len(all), err)
	}
	for _, status := range columns {
		var positions []int
		for _, c := range all {
			if c.Status == status {
				positions = append(positions, c.Position)
			}
		}
		// A column that a card left may have a gap; two cards never share a place.
		if !slices.IsSorted(positions) || len(slices.Compact(slices.Clone(positions))) != len(positions) {
			t.Errorf("column %s has positions %v", status, positions)
		}
	}
}

// A change by one person reaches the other's open screen.
func TestEventsReachTheOtherScreen(t *testing.T) {
	srv, addUser := newServer(t)
	addUser("Naufal", "naufal@example.com", "rahasia-sekali")
	addUser("Teman", "teman@example.com", "rahasia-sekali")
	naufal := login(t, srv.base, "naufal@example.com", "rahasia-sekali")
	teman := login(t, srv.base, "teman@example.com", "rahasia-sekali")

	req, _ := http.NewRequestWithContext(t.Context(), "GET", srv.base+"/api/events", nil)
	res, err := teman.client.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer res.Body.Close()
	if ct := res.Header.Get("Content-Type"); res.StatusCode != 200 || ct != "text/event-stream" {
		t.Fatalf("GET /api/events: %d %s", res.StatusCode, ct)
	}
	events := make(chan string, 16)
	go func() {
		for sc := bufio.NewScanner(res.Body); sc.Scan(); {
			if name, ok := strings.CutPrefix(sc.Text(), "event: "); ok {
				events <- name
			}
		}
	}()
	wait := func(why string) {
		t.Helper()
		select {
		case name := <-events:
			if name != "changed" {
				t.Fatalf("%s: event %q", why, name)
			}
		case <-time.After(5 * time.Second):
			t.Fatalf("%s: no event", why)
		}
	}
	wait("on connect")
	id := naufal.add("A").ID
	wait("after an add")
	naufal.move(id, "draf", 0)
	wait("after a move")

	// A refused move changes nothing and signals nothing.
	naufal.move(999, "draf", 0)
	select {
	case name := <-events:
		t.Errorf("event %q after a refused move", name)
	case <-time.After(200 * time.Millisecond):
	}
}
