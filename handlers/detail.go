package handlers

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"mime"
	"mime/multipart"
	"net/http"
	"path/filepath"
	"strings"

	"gorm.io/gorm"

	"github.com/naufalraism/aemeath"
	"github.com/naufalraism/aemeath/db"
	"github.com/naufalraism/aemeath/storage"

	"github.com/naufalraism/aemeath-konten/models"
)

// MaxUploadBytes is the largest request with a file: the 50 MB of the
// maxsize tag below, and room for the rest of the form.
const MaxUploadBytes = 51 << 20

// ContentID is the input of a route about one content.
type ContentID struct {
	ID uint `path:"id"`
}

// ContentDetail is everything the detail page shows.
type ContentDetail struct {
	Content     models.Content      `json:"content"`
	Attachments []models.Attachment `json:"attachments"`
	Comments    []models.Comment    `json:"comments"`
}

// UpdateContentIn is the body of PATCH /api/contents/{id}. A key left out
// keeps its value.
type UpdateContentIn struct {
	ID      uint    `path:"id"`
	Title   *string `json:"title" validate:"min=1,max=120"`
	Caption *string `json:"caption" validate:"max=2200"` // Instagram's limit
	Kind    *string `json:"kind" validate:"oneof=story reel post"`
	// PublishOn: "" removes the date, because null means "left out".
	PublishOn *string `json:"publish_on" validate:"pattern=^([0-9]{4}-[0-9]{2}-[0-9]{2})?$"`
	PICID     *uint   `json:"pic_id"`
}

// AddAttachmentIn is the form of POST /api/contents/{id}/attachments.
type AddAttachmentIn struct {
	ID   uint                  `path:"id"`
	File *multipart.FileHeader `form:"file" accept:"image/png,image/jpeg,image/webp,video/mp4" maxsize:"50MB" validate:"required"`
}

// AddCommentIn is the body of POST /api/contents/{id}/comments.
type AddCommentIn struct {
	ID   uint   `path:"id"`
	Body string `json:"body" validate:"required,max=1000"`
}

var errNoContent = aemeath.NotFound("konten tidak ditemukan")

// DetailHandler registers one content's API: its fields, attachments and
// comments. Attachments are stored in files and only served to people who
// are logged in.
func DetailHandler(app *aemeath.App, hub *Hub, files *storage.Local) {
	// GET /api/contents/{id}
	aemeath.GET(app, "/api/contents/{id}", func(c *aemeath.Ctx, in ContentID) (ContentDetail, error) {
		out := ContentDetail{Attachments: []models.Attachment{}, Comments: []models.Comment{}}
		err := db.From(c).First(&out.Content, in.ID).Error
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return out, errNoContent
		}
		if err != nil {
			return out, err
		}
		if err := db.From(c).Where("content_id = ?", in.ID).Order("id").Find(&out.Attachments).Error; err != nil {
			return out, err
		}
		err = db.From(c).Where("content_id = ?", in.ID).Order("id").Find(&out.Comments).Error
		return out, err
	}, aemeath.Summary("One content with its attachments and comments"), aemeath.Tags("Contents"), aemeath.RequireAuth())

	// PATCH /api/contents/{id}
	aemeath.PATCH(app, "/api/contents/{id}", func(c *aemeath.Ctx, in UpdateContentIn) (models.Content, error) {
		var content models.Content
		change := map[string]any{}
		if in.Title != nil {
			title := strings.TrimSpace(*in.Title)
			if title == "" {
				return content, aemeath.ValidationError(aemeath.FieldError{Field: "title", Rule: "required", Message: "is required"})
			}
			change["title"] = title
		}
		if in.Caption != nil {
			change["caption"] = *in.Caption
		}
		if in.Kind != nil {
			change["kind"] = *in.Kind
		}
		if in.PublishOn != nil {
			change["publish_on"] = nil
			if *in.PublishOn != "" {
				if err := checkDate(*in.PublishOn); err != nil {
					return content, err
				}
				change["publish_on"] = *in.PublishOn
			}
		}
		if in.PICID != nil {
			if err := checkUser(c, *in.PICID); err != nil {
				return content, err
			}
			change["pic_id"] = *in.PICID
		}
		if len(change) > 0 {
			if err := db.From(c).Model(&models.Content{}).Where("id = ?", in.ID).Updates(change).Error; err != nil {
				return content, err
			}
		}
		err := db.From(c).First(&content, in.ID).Error
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return content, errNoContent
		}
		if err != nil {
			return content, err
		}
		hub.Changed()
		return content, nil
	}, aemeath.Summary("Change a content"), aemeath.Tags("Contents"), aemeath.RequireAuth())

	// DELETE /api/contents/{id}
	aemeath.DELETE(app, "/api/contents/{id}", func(c *aemeath.Ctx, in ContentID) (struct{}, error) {
		var gone []models.Attachment
		err := db.From(c).Transaction(func(tx *gorm.DB) error {
			res := tx.Delete(&models.Content{}, in.ID)
			if res.Error != nil {
				return res.Error
			}
			if res.RowsAffected == 0 {
				return errNoContent
			}
			if err := tx.Where("content_id = ?", in.ID).Delete(&models.Comment{}).Error; err != nil {
				return err
			}
			// A link lives on without its content: people may still click it.
			if err := tx.Model(&models.Link{}).Where("content_id = ?", in.ID).Update("content_id", nil).Error; err != nil {
				return err
			}
			if err := tx.Where("content_id = ?", in.ID).Find(&gone).Error; err != nil {
				return err
			}
			return tx.Where("content_id = ?", in.ID).Delete(&models.Attachment{}).Error
		})
		if err != nil {
			return struct{}{}, err
		}
		for _, a := range gone {
			removeFile(files, a.File)
		}
		hub.Changed()
		return struct{}{}, nil
	}, aemeath.Summary("Delete a content with its attachments and comments"), aemeath.Tags("Contents"), aemeath.RequireAuth(), aemeath.Status(204))

	// POST /api/contents/{id}/attachments
	aemeath.POST(app, "/api/contents/{id}/attachments", func(c *aemeath.Ctx, in AddAttachmentIn) (models.Attachment, error) {
		src, err := in.File.Open()
		if err != nil {
			return models.Attachment{}, err
		}
		defer func() { _ = src.Close() }()
		kind, err := fileType(src)
		if err != nil {
			return models.Attachment{}, err
		}
		stored, err := files.Save(c.Context(), in.File.Filename, src)
		if err != nil {
			return models.Attachment{}, err
		}
		attachment := models.Attachment{ContentID: in.ID, Name: filepath.Base(in.File.Filename), File: stored, Size: in.File.Size, Type: kind}
		err = db.From(c).Transaction(func(tx *gorm.DB) error {
			if err := tx.Create(&attachment).Error; err != nil {
				return err
			}
			return contentExists(tx, in.ID)
		})
		if err != nil {
			removeFile(files, stored)
			return models.Attachment{}, err
		}
		hub.Changed()
		return attachment, nil
	}, aemeath.Summary("Attach a picture or video"), aemeath.Tags("Attachments"), aemeath.RequireAuth(), aemeath.Status(201))

	// GET /api/attachments/{id}/file
	aemeath.GET(app, "/api/attachments/{id}/file", func(c *aemeath.Ctx, in ContentID) (aemeath.Handled, error) {
		var a models.Attachment
		err := db.From(c).First(&a, in.ID).Error
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return aemeath.Handled{}, aemeath.NotFound("lampiran tidak ditemukan")
		}
		if err != nil {
			return aemeath.Handled{}, err
		}
		h := c.W.Header()
		h.Set("Content-Type", a.Type) // as detected when it was stored
		h.Set("Content-Disposition", mime.FormatMediaType("inline", map[string]string{"filename": a.Name}))
		h.Set("Cache-Control", "private, max-age=86400")
		return aemeath.Handled{}, c.File(filepath.Join(files.UploadDir, a.File))
	}, aemeath.Summary("The attached file itself"), aemeath.Tags("Attachments"), aemeath.RequireAuth())

	// DELETE /api/attachments/{id}
	aemeath.DELETE(app, "/api/attachments/{id}", func(c *aemeath.Ctx, in ContentID) (struct{}, error) {
		var a models.Attachment
		err := db.From(c).First(&a, in.ID).Error
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return struct{}{}, aemeath.NotFound("lampiran tidak ditemukan")
		}
		if err != nil {
			return struct{}{}, err
		}
		if err := db.From(c).Delete(&a).Error; err != nil {
			return struct{}{}, err
		}
		removeFile(files, a.File)
		hub.Changed()
		return struct{}{}, nil
	}, aemeath.Summary("Delete an attachment"), aemeath.Tags("Attachments"), aemeath.RequireAuth(), aemeath.Status(204))

	// POST /api/contents/{id}/comments
	aemeath.POST(app, "/api/contents/{id}/comments", func(c *aemeath.Ctx, in AddCommentIn) (models.Comment, error) {
		comment := models.Comment{ContentID: in.ID, UserID: UserID(c), Body: strings.TrimSpace(in.Body)}
		if comment.Body == "" {
			return comment, aemeath.ValidationError(aemeath.FieldError{Field: "body", Rule: "required", Message: "is required"})
		}
		err := db.From(c).Transaction(func(tx *gorm.DB) error {
			if err := tx.Create(&comment).Error; err != nil {
				return err
			}
			return contentExists(tx, in.ID)
		})
		if err != nil {
			return models.Comment{}, err
		}
		hub.Changed()
		return comment, nil
	}, aemeath.Summary("Comment on a content"), aemeath.Tags("Contents"), aemeath.RequireAuth(), aemeath.Status(201))
}

// contentExists is asked after a write in tx, so nobody can delete the
// content in between; its error undoes that write.
func contentExists(tx *gorm.DB, id uint) error {
	var n int64
	if err := tx.Model(&models.Content{}).Where("id = ?", id).Count(&n).Error; err != nil {
		return err
	}
	if n == 0 {
		return errNoContent
	}
	return nil
}

// fileType reads the type from the file's first bytes, the way the accept tag
// checked it, and goes back to the start.
func fileType(f multipart.File) (string, error) {
	head := make([]byte, 512)
	n, err := io.ReadFull(f, head)
	if err != nil && !errors.Is(err, io.ErrUnexpectedEOF) {
		return "", err
	}
	if _, err := f.Seek(0, io.SeekStart); err != nil {
		return "", err
	}
	return http.DetectContentType(head[:n]), nil
}

// removeFile deletes a stored file after its row is gone. A failure leaves an
// unused file behind, which is logged and harms nobody.
func removeFile(files *storage.Local, name string) {
	if err := files.Delete(context.Background(), name); err != nil {
		slog.Warn("attachment file not deleted", "file", name, "error", err)
	}
}
