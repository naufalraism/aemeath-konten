package models

import "time"

// Attachment is a picture or video that belongs to a content.
type Attachment struct {
	ID        uint   `gorm:"primaryKey" json:"id"`
	ContentID uint   `gorm:"not null;index" json:"content_id"`
	Name      string `gorm:"not null" json:"name"` // as the person named it
	// File is the name on disk, chosen by storage.Local. It stays private.
	File      string    `gorm:"not null" json:"-"`
	Size      int64     `gorm:"not null" json:"size"`
	Type      string    `gorm:"not null" json:"type"`
	CreatedAt time.Time `json:"created_at"`
}
