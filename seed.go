package main

import (
	"crypto/rand"
	"errors"
	"fmt"
	"net/mail"
	"strings"

	"gorm.io/gorm"

	"github.com/naufalraism/aemeath-konten/auth"
	"github.com/naufalraism/aemeath-konten/models"
)

// seed makes an account, or gives an existing one a new password:
//
//	go run . seed "Naufal" naufal@example.com
//
// It prints a new random password once. Change it on the Akun page after
// the first login. Running it again for the same email is the way to reset a
// forgotten password.
func seed(database *gorm.DB, args []string) error {
	if len(args) != 2 {
		return errors.New(`usage: go run . seed "Name" email@example.com`)
	}
	name := strings.TrimSpace(args[0])
	addr, err := mail.ParseAddress(strings.TrimSpace(args[1]))
	if name == "" || err != nil || addr.Name != "" {
		return errors.New(`usage: go run . seed "Name" email@example.com`)
	}
	email := strings.ToLower(addr.Address)

	if err := models.Migrate(database); err != nil {
		return err
	}
	password := rand.Text() // 26 random characters, about 130 bits
	hash, err := auth.Hash(password)
	if err != nil {
		return err
	}

	var user models.User
	err = database.Where("email = ?", email).First(&user).Error
	switch {
	case errors.Is(err, gorm.ErrRecordNotFound):
		user = models.User{Name: name, Email: email, PasswordHash: hash}
		if err := database.Create(&user).Error; err != nil {
			return err
		}
		fmt.Printf("Account created: %s <%s>\n", name, email)
	case err != nil:
		return err
	default:
		if err := database.Model(&user).Updates(models.User{Name: name, PasswordHash: hash}).Error; err != nil {
			return err
		}
		fmt.Printf("New password for %s <%s>\n", name, email)
		// Sessions live in the memory of the server, another process.
		fmt.Println("If the server is running, restart it now: that logs out every device.")
	}
	fmt.Printf("Password: %s\n(shown once; change it on the Akun page after logging in)\n", password)
	return nil
}
