package reminder

import (
	"context"
	"errors"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/naufalraism/aemeath/db/sqlite"

	"github.com/naufalraism/aemeath-konten/models"
)

type outbox struct {
	sent []string // "to | subject"
	body string
	fail string // a subject that cannot be sent
}

func (o *outbox) SendContext(_ context.Context, to, subject, body string) error {
	if o.fail != "" && strings.Contains(subject, o.fail) {
		return errors.New("no server")
	}
	o.sent = append(o.sent, to+" | "+subject)
	o.body = body
	return nil
}

func TestReminders(t *testing.T) {
	database, err := sqlite.Open(filepath.Join(t.TempDir(), "test.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = database.Close() })
	if err := models.Migrate(database.DB); err != nil {
		t.Fatal(err)
	}
	now := time.Date(2026, 12, 30, 9, 0, 0, 0, time.Local)
	if err := database.DB.Create(&models.User{Name: "Ani & Budi", Email: "a@example.com", PasswordHash: "x"}).Error; err != nil {
		t.Fatal(err)
	}
	add := func(title, status, day string) {
		c := models.Content{Title: title, Kind: "reel", Status: status, PICID: 1}
		if day != "" {
			c.PublishOn = &day
		}
		if err := database.DB.Create(&c).Error; err != nil {
			t.Fatal(err)
		}
	}
	add("satu", "siap", "2026-12-31")
	add("<b>dua</b>", "siap", "2026-12-30")
	add("lusa", "siap", "2027-01-01")
	add("kemarin", "siap", "2026-12-29")
	add("masih draf", "draf", "2026-12-31")
	add("tanpa tanggal", "siap", "")

	box := &outbox{fail: "dua"}
	job := &Job{DB: database.DB, Mail: box, URL: "http://localhost:5173/", Now: func() time.Time { return now }}
	run := func(wantErr bool, want ...string) {
		t.Helper()
		box.sent = nil
		if err := job.Run(t.Context()); (err != nil) != wantErr {
			t.Fatalf("Run: %v", err)
		}
		if got := strings.Join(box.sent, "\n"); got != strings.Join(want, "\n") {
			t.Fatalf("sent:\n%s\nwant:\n%s", got, strings.Join(want, "\n"))
		}
	}
	// The first one fails: the other still goes out, and only the failed one
	// is tried again.
	run(true, "a@example.com | Tayang besok: satu")
	box.fail = ""
	run(false, "a@example.com | Tayang hari ini: <b>dua</b>")
	if !strings.Contains(box.body, "Ani &amp; Budi") || strings.Contains(box.body, "<b>") || !strings.Contains(box.body, `href="http://localhost:5173/konten/2"`) {
		t.Errorf("body: %s", box.body)
	}
	run(false) // each one once

	// Moved to another day: a new reminder for that day.
	database.DB.Model(&models.Content{}).Where("id = 1").Update("publish_on", "2027-01-01")
	run(false)
	now = now.AddDate(0, 0, 1)
	run(false, "a@example.com | Tayang besok: satu", "a@example.com | Tayang besok: lusa")
}
