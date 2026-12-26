package handlers

import (
	"errors"
	"strconv"
	"strings"
	"time"

	"gorm.io/gorm"

	"github.com/naufalraism/aemeath"
	"github.com/naufalraism/aemeath/csrf"
	"github.com/naufalraism/aemeath/db"
	"github.com/naufalraism/aemeath/session"

	"github.com/naufalraism/aemeath-konten/auth"
	"github.com/naufalraism/aemeath-konten/models"
)

// userKey is the session key that holds the id of the logged-in user.
const userKey = "user_id"

// CurrentUser marks a request as authenticated when its session holds a
// user, so that routes with aemeath.RequireAuth() let it through and the log
// says who sent it. It runs after session.Middleware.
func CurrentUser(next aemeath.HandlerFunc) aemeath.HandlerFunc {
	return func(c *aemeath.Ctx) error {
		if id := UserID(c); id > 0 {
			c.MarkAuthenticatedAs(strconv.FormatUint(uint64(id), 10))
		}
		return next(c)
	}
}

// RequireLogin refuses visitors, for routes that take no aemeath.RequireAuth()
// (the API docs).
func RequireLogin(next aemeath.HandlerFunc) aemeath.HandlerFunc {
	return func(c *aemeath.Ctx) error {
		if UserID(c) == 0 {
			return aemeath.Unauthorized("silakan masuk lagi")
		}
		return next(c)
	}
}

// UserID is the id of the logged-in user, 0 when nobody is.
func UserID(c *aemeath.Ctx) uint {
	if id := session.From(c).Int(userKey); id > 0 {
		return uint(id)
	}
	return 0
}

// CSRFOut carries the token the web app sends as X-CSRF-Token.
type CSRFOut struct {
	Token string `json:"token"`
}

// LoginIn is the body of POST /api/login.
type LoginIn struct {
	Email    string `json:"email" validate:"required,email,max=254"`
	Password string `json:"password" validate:"required,max=72"`
}

// ChangePasswordIn is the body of PUT /api/me/password.
type ChangePasswordIn struct {
	OldPassword string `json:"old_password" validate:"required,max=72"`
	NewPassword string `json:"new_password" validate:"required,min=8,max=72"`
}

// AuthHandler registers login, logout, the current user and the password
// change. It needs the database plugin, session.Middleware,
// csrf.Middleware and CurrentUser.
func AuthHandler(app *aemeath.App, hub *Hub) {
	if _, ok := aemeath.Lookup[*gorm.DB](app); !ok {
		panic("handlers.AuthHandler: register the database plugin before the handlers")
	}

	// GET /api/csrf
	aemeath.GET(app, "/api/csrf", func(c *aemeath.Ctx, _ struct{}) (CSRFOut, error) {
		return CSRFOut{Token: csrf.Token(c)}, nil
	}, aemeath.Summary("The CSRF token for this session"), aemeath.Tags("Auth"))

	// POST /api/login, at most 5 attempts a minute from one address.
	login := app.Group("/api/login", aemeath.RateLimiter(5, time.Minute))
	aemeath.POST(login, "/", func(c *aemeath.Ctx, in LoginIn) (models.User, error) {
		var user models.User
		err := db.From(c).Where("email = ?", strings.ToLower(strings.TrimSpace(in.Email))).First(&user).Error
		if errors.Is(err, gorm.ErrRecordNotFound) {
			auth.CheckMissing(in.Password)
			return models.User{}, aemeath.Unauthorized("email atau password salah")
		}
		if err != nil {
			return models.User{}, err
		}
		ok, err := auth.Check(user.PasswordHash, in.Password)
		if err != nil {
			return models.User{}, err
		}
		if !ok {
			return models.User{}, aemeath.Unauthorized("email atau password salah")
		}
		// Login gives the session a new id, then sets the user.
		if err := session.From(c).Login(c.Context(), userKey, user.ID); err != nil {
			return models.User{}, err
		}
		c.MarkAuthenticatedAs(strconv.FormatUint(uint64(user.ID), 10)) // for the log line of the login itself
		return user, nil
	}, aemeath.Summary("Log in"), aemeath.Tags("Auth"))

	// POST /api/logout
	aemeath.POST(app, "/api/logout", func(c *aemeath.Ctx, _ struct{}) (struct{}, error) {
		session.From(c).Destroy()
		return struct{}{}, nil
	}, aemeath.Summary("Log out"), aemeath.Tags("Auth"), aemeath.Status(204))

	// GET /api/me
	aemeath.GET(app, "/api/me", func(c *aemeath.Ctx, _ struct{}) (models.User, error) {
		return currentUser(c)
	}, aemeath.Summary("The logged-in user"), aemeath.Tags("Auth"), aemeath.RequireAuth())

	// PUT /api/me/password
	aemeath.PUT(app, "/api/me/password", func(c *aemeath.Ctx, in ChangePasswordIn) (struct{}, error) {
		user, err := currentUser(c)
		if err != nil {
			return struct{}{}, err
		}
		ok, err := auth.Check(user.PasswordHash, in.OldPassword)
		if err != nil {
			return struct{}{}, err
		}
		if !ok {
			return struct{}{}, aemeath.UnprocessableEntity("password lama salah")
		}
		hash, err := auth.Hash(in.NewPassword)
		if err != nil {
			return struct{}{}, err
		}
		if err := db.From(c).Model(&user).Update("password_hash", hash).Error; err != nil {
			return struct{}{}, err
		}
		// Someone who knew the old password may be logged in: only this
		// device stays, with a new session id.
		if err := session.From(c).LogoutOthers(c.Context()); err != nil {
			return struct{}{}, err
		}
		// An open stream was checked when it started, so end those too. The
		// browser reconnects by itself, and only this device is let in.
		hub.Disconnect(user.ID)
		return struct{}{}, nil
	}, aemeath.Summary("Change my password"), aemeath.Tags("Auth"), aemeath.RequireAuth(), aemeath.Status(204))
}

// currentUser loads the logged-in user. An account deleted while its session
// lived ends the session.
func currentUser(c *aemeath.Ctx) (models.User, error) {
	var user models.User
	err := db.From(c).First(&user, UserID(c)).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		session.From(c).Destroy()
		return models.User{}, aemeath.Unauthorized("silakan masuk lagi")
	}
	return user, err
}
