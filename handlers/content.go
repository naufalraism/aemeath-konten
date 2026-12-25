package handlers

import (
	"errors"
	"slices"
	"strings"
	"time"

	"gorm.io/gorm"

	"github.com/naufalraism/aemeath"
	"github.com/naufalraism/aemeath/db"

	"github.com/naufalraism/aemeath-konten/models"
)

// UserOut is a user as the others see them, for the "who works on it" list.
type UserOut struct {
	ID   uint   `json:"id"`
	Name string `json:"name"`
}

// CreateContentIn is the body of POST /api/contents.
type CreateContentIn struct {
	Title     string  `json:"title" validate:"required,max=120"`
	Kind      string  `json:"kind" validate:"required,oneof=story reel post"`
	PublishOn *string `json:"publish_on" validate:"pattern=^[0-9]{4}-[0-9]{2}-[0-9]{2}$"`
	// PICID is who works on it; left out, it is whoever adds the content.
	PICID *uint `json:"pic_id"`
}

// ListContentsIn filters GET /api/contents. The dates are inclusive, and
// leave out contents without a date.
type ListContentsIn struct {
	Status string `query:"status" validate:"oneof=ide draf siap tayang"`
	From   string `query:"from" validate:"pattern=^[0-9]{4}-[0-9]{2}-[0-9]{2}$"`
	To     string `query:"to" validate:"pattern=^[0-9]{4}-[0-9]{2}-[0-9]{2}$"`
}

// MoveContentIn is the body of PUT /api/contents/{id}/move.
type MoveContentIn struct {
	ID     uint   `path:"id"`
	Status string `json:"status" validate:"required,oneof=ide draf siap tayang"`
	// Position is the place in the new column, 0 at the top. A number past
	// the end means the end.
	Position *int `json:"position" validate:"required,min=0"`
}

// ContentHandler registers the board's API. Every write signals hub.
func ContentHandler(app *aemeath.App, hub *Hub) {
	if _, ok := aemeath.Lookup[*gorm.DB](app); !ok {
		panic("handlers.ContentHandler: register the database plugin before the handlers")
	}

	// GET /api/users
	aemeath.GET(app, "/api/users", func(c *aemeath.Ctx, _ struct{}) ([]UserOut, error) {
		users := []UserOut{}
		err := db.From(c).Model(&models.User{}).Order("name, id").Find(&users).Error
		return users, err
	}, aemeath.Summary("Everyone who can work on a content"), aemeath.Tags("Users"), aemeath.RequireAuth())

	// GET /api/contents
	aemeath.GET(app, "/api/contents", func(c *aemeath.Ctx, in ListContentsIn) ([]models.Content, error) {
		contents := []models.Content{}
		q := db.From(c)
		if in.Status != "" {
			q = q.Where("status = ?", in.Status)
		}
		if in.From != "" {
			q = q.Where("publish_on >= ?", in.From)
		}
		if in.To != "" {
			q = q.Where("publish_on <= ?", in.To)
		}
		err := q.Order("position, id").Find(&contents).Error
		return contents, err
	}, aemeath.Summary("The contents, in board order"), aemeath.Tags("Contents"), aemeath.RequireAuth())

	// POST /api/contents
	aemeath.POST(app, "/api/contents", func(c *aemeath.Ctx, in CreateContentIn) (models.Content, error) {
		content := models.Content{
			Title:     strings.TrimSpace(in.Title),
			Kind:      in.Kind,
			Status:    models.StatusIdea,
			PublishOn: in.PublishOn,
			PICID:     UserID(c),
		}
		if content.Title == "" { // only spaces
			return models.Content{}, aemeath.ValidationError(aemeath.FieldError{Field: "title", Rule: "required", Message: "is required"})
		}
		if in.PublishOn != nil {
			if err := checkDate(*in.PublishOn); err != nil {
				return models.Content{}, err
			}
		}
		if in.PICID != nil {
			content.PICID = *in.PICID
		}
		if err := checkUser(c, content.PICID); err != nil {
			return models.Content{}, err
		}
		err := db.From(c).Transaction(func(tx *gorm.DB) error {
			// The insert comes first and takes SQLite's write lock (see place).
			if err := tx.Create(&content).Error; err != nil {
				return err
			}
			return place(tx, &content, -1)
		})
		if err != nil {
			return models.Content{}, err
		}
		hub.Changed()
		return content, nil
	}, aemeath.Summary("Add an idea"), aemeath.Tags("Contents"), aemeath.RequireAuth(), aemeath.Status(201))

	// PUT /api/contents/{id}/move
	aemeath.PUT(app, "/api/contents/{id}/move", func(c *aemeath.Ctx, in MoveContentIn) (models.Content, error) {
		var content models.Content
		err := db.From(c).Transaction(func(tx *gorm.DB) error {
			res := tx.Model(&models.Content{}).Where("id = ?", in.ID).Update("status", in.Status)
			if res.Error != nil {
				return res.Error
			}
			if err := tx.First(&content, in.ID).Error; err != nil {
				return err
			}
			return place(tx, &content, *in.Position)
		})
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return models.Content{}, aemeath.NotFound("konten tidak ditemukan")
		}
		if err != nil {
			return models.Content{}, err
		}
		hub.Changed()
		return content, nil
	}, aemeath.Summary("Move a content on the board"), aemeath.Tags("Contents"), aemeath.RequireAuth())
}

// place puts content at position at in its column (-1 or past the end: last)
// and numbers the column 0, 1, 2, ... again.
//
// The caller must have written in tx already. SQLite refuses to turn a read
// into a write when someone else wrote in between, without waiting; a
// transaction that starts with a write waits for its turn instead. So two
// people can move cards at the same moment.
func place(tx *gorm.DB, content *models.Content, at int) error {
	var ids []uint
	err := tx.Model(&models.Content{}).
		Where("status = ? AND id <> ?", content.Status, content.ID).
		Order("position, id").Pluck("id", &ids).Error
	if err != nil {
		return err
	}
	if at < 0 || at > len(ids) {
		at = len(ids)
	}
	ids = slices.Insert(ids, at, content.ID)
	for i, id := range ids {
		// UpdateColumn leaves updated_at alone: the neighbours did not change.
		err := tx.Model(&models.Content{}).Where("id = ? AND position <> ?", id, i).UpdateColumn("position", i).Error
		if err != nil {
			return err
		}
	}
	content.Position = at
	return nil
}

// checkDate refuses a day that the pattern accepts but the calendar does not,
// such as 2026-02-30.
func checkDate(day string) error {
	if _, err := time.Parse(time.DateOnly, day); err != nil {
		return aemeath.ValidationError(aemeath.FieldError{Field: "publish_on", Rule: "date", Message: "must be a date that exists"})
	}
	return nil
}

// checkUser refuses a pic_id that is nobody.
func checkUser(c *aemeath.Ctx, id uint) error {
	var n int64
	if err := db.From(c).Model(&models.User{}).Where("id = ?", id).Count(&n).Error; err != nil {
		return err
	}
	if n == 0 {
		return aemeath.ValidationError(aemeath.FieldError{Field: "pic_id", Rule: "exists", Message: "is not a user"})
	}
	return nil
}
