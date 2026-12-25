package handlers

import (
	"errors"
	"log/slog"
	"net/http"
	"net/url"
	"strings"
	"time"

	"gorm.io/gorm"

	"github.com/naufalraism/aemeath"
	"github.com/naufalraism/aemeath/db"

	"github.com/naufalraism/aemeath-konten/models"
)

// Now is the clock. The tests replace it.
var Now = time.Now

// LinkOut is a short link with its number of clicks.
type LinkOut struct {
	models.Link
	Clicks     int64 `json:"clicks"`
	ClicksWeek int64 `json:"clicks_week"` // today and the 6 days before
}

// AddLinkIn is the body of POST /api/links.
type AddLinkIn struct {
	Code      string `json:"code" validate:"required,pattern=^[a-z0-9-]{3,32}$"`
	Target    string `json:"target" validate:"required,url,max=2000"`
	ContentID *uint  `json:"content_id"`
}

// UpdateLinkIn is the body of PATCH /api/links/{id}. The code never changes:
// it may already be in a published story.
type UpdateLinkIn struct {
	ID     uint    `path:"id"`
	Target *string `json:"target" validate:"url,max=2000"`
	Active *bool   `json:"active"`
}

// ClicksIn is the input of GET /api/links/{id}/clicks.
type ClicksIn struct {
	ID   uint `path:"id"`
	Days *int `query:"days" validate:"min=1,max=90"` // default 30
}

// DayClicks is the number of clicks on one day.
type DayClicks struct {
	Day    string `json:"day"`
	Clicks int64  `json:"clicks"`
}

// LinkHandler registers the short links: their API, and the public /r/{code}.
func LinkHandler(app *aemeath.App, hub *Hub) {
	// GET /api/links
	aemeath.GET(app, "/api/links", func(c *aemeath.Ctx, _ struct{}) ([]LinkOut, error) {
		links := []LinkOut{}
		week := Now().AddDate(0, 0, -6).Format(time.DateOnly)
		err := db.From(c).Model(&models.Link{}).
			Select("links.*, COUNT(clicks.id) AS clicks, COUNT(CASE WHEN clicks.day >= ? THEN 1 END) AS clicks_week", week).
			Joins("LEFT JOIN clicks ON clicks.link_id = links.id").
			Group("links.id").Order("links.id DESC").Scan(&links).Error
		return links, err
	}, aemeath.Summary("Every short link with its clicks"), aemeath.Tags("Links"), aemeath.RequireAuth())

	// POST /api/links
	aemeath.POST(app, "/api/links", func(c *aemeath.Ctx, in AddLinkIn) (models.Link, error) {
		if err := checkTarget(in.Target); err != nil {
			return models.Link{}, err
		}
		link := models.Link{Code: in.Code, Target: in.Target, ContentID: in.ContentID, Active: true}
		err := db.From(c).Transaction(func(tx *gorm.DB) error {
			if err := tx.Create(&link).Error; err != nil {
				return err
			}
			if in.ContentID != nil {
				return contentExists(tx, *in.ContentID)
			}
			return nil
		})
		if err != nil {
			// The unique index decides, also between two people at once.
			var taken int64
			if e := db.From(c).Model(&models.Link{}).Where("code = ?", in.Code).Count(&taken).Error; e == nil && taken > 0 {
				return models.Link{}, aemeath.Conflict("kode ini sudah dipakai")
			}
			return models.Link{}, err
		}
		hub.Changed()
		return link, nil
	}, aemeath.Summary("Make a short link"), aemeath.Tags("Links"), aemeath.RequireAuth(), aemeath.Status(201))

	// PATCH /api/links/{id}
	aemeath.PATCH(app, "/api/links/{id}", func(c *aemeath.Ctx, in UpdateLinkIn) (models.Link, error) {
		var link models.Link
		change := map[string]any{}
		if in.Target != nil {
			if err := checkTarget(*in.Target); err != nil {
				return link, err
			}
			change["target"] = *in.Target
		}
		if in.Active != nil {
			change["active"] = *in.Active
		}
		if len(change) > 0 {
			if err := db.From(c).Model(&models.Link{}).Where("id = ?", in.ID).Updates(change).Error; err != nil {
				return link, err
			}
		}
		err := db.From(c).First(&link, in.ID).Error
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return link, errNoLink
		}
		if err != nil {
			return link, err
		}
		hub.Changed()
		return link, nil
	}, aemeath.Summary("Change or switch off a short link"), aemeath.Tags("Links"), aemeath.RequireAuth())

	// GET /api/links/{id}/clicks
	aemeath.GET(app, "/api/links/{id}/clicks", func(c *aemeath.Ctx, in ClicksIn) ([]DayClicks, error) {
		days := 30
		if in.Days != nil {
			days = *in.Days
		}
		var exists int64
		if err := db.From(c).Model(&models.Link{}).Where("id = ?", in.ID).Count(&exists).Error; err != nil {
			return nil, err
		}
		if exists == 0 {
			return nil, errNoLink
		}
		first := Now().AddDate(0, 0, 1-days)
		var found []DayClicks
		err := db.From(c).Model(&models.Click{}).Select("day, COUNT(*) AS clicks").
			Where("link_id = ? AND day >= ?", in.ID, first.Format(time.DateOnly)).
			Group("day").Scan(&found).Error
		if err != nil {
			return nil, err
		}
		count := map[string]int64{}
		for _, d := range found {
			count[d.Day] = d.Clicks
		}
		// Every day is in the answer, also those without a click.
		out := make([]DayClicks, days)
		for i := range out {
			day := first.AddDate(0, 0, i).Format(time.DateOnly)
			out[i] = DayClicks{Day: day, Clicks: count[day]}
		}
		return out, nil
	}, aemeath.Summary("Clicks per day"), aemeath.Tags("Links"), aemeath.RequireAuth())

	// GET /r/{code}, for everyone
	app.Handle("GET", "/r/{code}", func(c *aemeath.Ctx) error {
		// Never kept by a browser or proxy: a kept answer would not be counted.
		c.W.Header().Set("Cache-Control", "no-store")
		var link models.Link
		err := db.From(c).Where("code = ? AND active", strings.ToLower(c.Param("code"))).First(&link).Error
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return c.Text(http.StatusNotFound, "Link ini tidak ada atau sudah tidak aktif.")
		}
		if err != nil {
			return err
		}
		if c.R.Method == http.MethodGet && !isBot(c.R.UserAgent()) {
			click := models.Click{LinkID: link.ID, Day: Now().Format(time.DateOnly), Referer: domain(c.R.Referer()), Device: device(c.R.UserAgent())}
			// The visitor goes on even when the click cannot be stored.
			if err := db.From(c).Create(&click).Error; err != nil {
				slog.Error("click not stored", "link", link.ID, "error", err)
			} else {
				hub.Changed()
			}
		}
		return c.Redirect(http.StatusFound, link.Target)
	})
}

var errNoLink = aemeath.NotFound("link tidak ditemukan")

// checkTarget allows https only; the url rule already refused anything that
// is not an http or https address.
func checkTarget(target string) error {
	if u, err := url.Parse(target); err != nil || !strings.EqualFold(u.Scheme, "https") {
		return aemeath.ValidationError(aemeath.FieldError{Field: "target", Rule: "https", Message: "must start with https://"})
	}
	return nil
}

// isBot recognises the programs that open a link to draw its preview or to
// index it. They are not visitors.
func isBot(agent string) bool {
	agent = strings.ToLower(agent)
	for _, s := range []string{"bot", "crawler", "spider", "facebookexternalhit", "whatsapp"} {
		if strings.Contains(agent, s) {
			return true
		}
	}
	return false
}

func device(agent string) string {
	for _, s := range []string{"Mobi", "Android", "iPhone", "iPad"} {
		if strings.Contains(agent, s) {
			return "mobile"
		}
	}
	return "desktop"
}

// domain keeps only the host of a referer, never the page.
func domain(referer string) string {
	u, err := url.Parse(referer)
	if err != nil || len(u.Hostname()) > 253 {
		return ""
	}
	return strings.ToLower(u.Hostname())
}
