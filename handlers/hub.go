package handlers

import (
	"sync"
	"time"

	"github.com/naufalraism/aemeath"
)

// Hub tells every open screen that something changed. It carries no data: a
// screen that hears "changed" asks the API again, so it can never show a
// half-applied update, and a slow screen only needs to remember one signal.
type Hub struct {
	mu      sync.Mutex
	screens map[chan struct{}]uint // the user watching each screen
}

// NewHub returns an empty Hub.
func NewHub() *Hub { return &Hub{screens: map[chan struct{}]uint{}} }

func (h *Hub) join(user uint) chan struct{} {
	ch := make(chan struct{}, 1)
	h.mu.Lock()
	h.screens[ch] = user
	h.mu.Unlock()
	return ch
}

func (h *Hub) leave(ch chan struct{}) {
	h.mu.Lock()
	delete(h.screens, ch)
	h.mu.Unlock()
}

// Disconnect ends every stream of a user, by closing its channel.
func (h *Hub) Disconnect(user uint) {
	h.mu.Lock()
	defer h.mu.Unlock()
	for ch, u := range h.screens {
		if u == user {
			delete(h.screens, ch)
			close(ch)
		}
	}
}

// Changed signals every screen. It never waits: a screen that has not taken
// its last signal yet will ask the API once, and see this change too.
func (h *Hub) Changed() {
	h.mu.Lock()
	defer h.mu.Unlock()
	for ch := range h.screens {
		select {
		case ch <- struct{}{}:
		default:
		}
	}
}

// keepAlive is how often a quiet stream gets a comment line, so that proxies
// do not close it.
const keepAlive = 25 * time.Second

// EventsHandler registers GET /api/events, the stream behind the live board.
// app.Handle takes no RequireAuth option, so the login is checked here.
func EventsHandler(app *aemeath.App, hub *Hub) {
	app.Handle("GET", "/api/events", func(c *aemeath.Ctx) error {
		user := UserID(c)
		if user == 0 {
			return aemeath.Unauthorized("silakan masuk lagi")
		}
		// Join before the first event: a change made in between is not lost.
		changed := hub.join(user)
		defer hub.leave(changed)
		sse, err := c.SSE()
		if err != nil {
			return err
		}
		// The first event also reaches a browser that reconnected, which then
		// catches up on whatever it missed.
		if err := sse.Send("changed", struct{}{}); err != nil {
			return nil
		}
		tick := time.NewTicker(keepAlive)
		defer tick.Stop()
		for {
			select {
			case <-c.Context().Done():
				return nil
			case _, ok := <-changed:
				if !ok {
					return nil // Disconnect
				}
				err = sse.Send("changed", struct{}{})
			case <-tick.C:
				err = sse.Comment("ping")
			}
			if err != nil {
				return nil // the browser is gone
			}
		}
	})
}
