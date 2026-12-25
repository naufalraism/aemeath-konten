// Package reminder writes to the person who works on a content the day
// before it is due.
package reminder

import (
	"context"
	"errors"
	"fmt"
	"html"
	"log/slog"
	"strings"
	"time"

	"gorm.io/gorm"

	"github.com/naufalraism/aemeath-konten/models"
)

// Sender sends one HTML message. *mailer.Plugin is one.
type Sender interface {
	SendContext(ctx context.Context, to, subject, body string) error
}

// Job is a jobs.Job that runs every hour. It looks for contents in the Siap
// column that are planned for tomorrow, or for today when the app was off
// yesterday, and sends one message for each. A content moved to another day
// gets a new one for that day.
type Job struct {
	DB   *gorm.DB
	Mail Sender
	// URL is the address of the web app, for the link in the message.
	URL string
	Now func() time.Time
}

// Run sends what is due. One that fails does not stop the others; it is tried
// again, by the runner's retry and then an hour later.
func (j *Job) Run(ctx context.Context) error {
	today := j.Now().Format(time.DateOnly)
	tomorrow := j.Now().AddDate(0, 0, 1).Format(time.DateOnly)
	var due []models.Content
	err := j.DB.WithContext(ctx).
		Where("status = ? AND publish_on IN ? AND (reminded_for IS NULL OR reminded_for <> publish_on)", models.StatusReady, []string{today, tomorrow}).
		Order("publish_on, id").Find(&due).Error
	if err != nil {
		return err
	}
	var failed []error
	for _, c := range due {
		when := "besok"
		if *c.PublishOn == today {
			when = "hari ini"
		}
		if err := j.send(ctx, c, when); err != nil {
			failed = append(failed, fmt.Errorf("content %d: %w", c.ID, err))
			continue
		}
		// Written after the message went out: a crash in between sends it
		// twice, which is better than never.
		err := j.DB.WithContext(ctx).Model(&models.Content{}).Where("id = ?", c.ID).
			UpdateColumn("reminded_for", *c.PublishOn).Error
		if err != nil {
			failed = append(failed, err)
			continue
		}
		slog.Info("reminder sent", "content", c.ID, "publish_on", *c.PublishOn)
	}
	return errors.Join(failed...)
}

func (j *Job) send(ctx context.Context, c models.Content, when string) error {
	var user models.User
	if err := j.DB.WithContext(ctx).First(&user, c.PICID).Error; err != nil {
		return err
	}
	link := fmt.Sprintf("%s/konten/%d", strings.TrimRight(j.URL, "/"), c.ID)
	body := fmt.Sprintf(`<p>Halo %s,</p>
<p>Konten <strong>%s</strong> dijadwalkan tayang <strong>%s</strong> (%s).</p>
<p><a href="%s">Buka konten</a></p>`,
		html.EscapeString(user.Name), html.EscapeString(c.Title), when, *c.PublishOn, html.EscapeString(link))
	return j.Mail.SendContext(ctx, user.Email, fmt.Sprintf("Tayang %s: %s", when, c.Title), body)
}
