package models

import "time"

// Link is a short address: /r/<code> sends the visitor on to Target.
type Link struct {
	ID     uint   `gorm:"primaryKey" json:"id"`
	Code   string `gorm:"uniqueIndex;not null" json:"code"`
	Target string `gorm:"not null" json:"target"`
	// ContentID is the content that carries the link, if any.
	ContentID *uint     `gorm:"index" json:"content_id"`
	Active    bool      `gorm:"not null" json:"active"`
	CreatedAt time.Time `json:"created_at"`
}

// Click is one visit to a Link. It holds nothing that points to a person:
// no IP address, and only the domain the visitor came from.
type Click struct {
	ID     uint `gorm:"primaryKey"`
	LinkID uint `gorm:"not null;index:idx_click_link_day"`
	// Day is the server's date, "2026-12-31", which the charts count by.
	Day       string `gorm:"size:10;not null;index:idx_click_link_day"`
	Referer   string `gorm:"not null"`
	Device    string `gorm:"not null"` // mobile or desktop
	CreatedAt time.Time
}
