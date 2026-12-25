package models

import "gorm.io/gorm"

// Migrate creates or updates every table of the app. main.go runs it at
// startup, and "go run . seed" runs it before it writes an account.
func Migrate(database *gorm.DB) error {
	return database.AutoMigrate(&User{}, &Content{}, &Attachment{}, &Comment{}, &Link{}, &Click{})
}
