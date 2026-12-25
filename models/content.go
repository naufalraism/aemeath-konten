package models

import "time"

// The columns of the board, in order. A content moves from one to the next.
const (
	StatusIdea      = "ide"
	StatusDraft     = "draf"
	StatusReady     = "siap"
	StatusPublished = "tayang"
)

// Content is one Instagram post, reel or story, from idea to published.
type Content struct {
	ID      uint   `gorm:"primaryKey" json:"id"`
	Title   string `gorm:"not null" json:"title"`
	Caption string `gorm:"not null;default:''" json:"caption"`
	Kind    string `gorm:"not null" json:"kind"`
	Status  string `gorm:"not null;index" json:"status"`
	// PublishOn is a day ("2026-12-31") without a time zone, so everyone
	// sees the same date. Nil means not planned yet.
	PublishOn *string `gorm:"size:10;index" json:"publish_on"`
	// PICID is the user who works on it.
	PICID uint `gorm:"column:pic_id;not null;index" json:"pic_id"`
	// Position orders the cards within one column, from 0 at the top.
	Position int `gorm:"not null" json:"position"`
	// RemindedFor is the publish_on its reminder was sent for (see reminder).
	RemindedFor *string   `gorm:"size:10" json:"-"`
	CreatedAt   time.Time `json:"created_at"`
	UpdatedAt   time.Time `json:"updated_at"`
}
