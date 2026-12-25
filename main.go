package main

import (
	"log"
	"net/http"
	"os"
	"time"

	"cmp"
	"github.com/naufalraism/aemeath"
	"github.com/naufalraism/aemeath-konten/handlers"
	"github.com/naufalraism/aemeath-konten/models"
	"github.com/naufalraism/aemeath/csrf"
	"github.com/naufalraism/aemeath/db"
	"github.com/naufalraism/aemeath/db/sqlite"
	"github.com/naufalraism/aemeath/session"
)

func main() {
	database, err := sqlite.Open(cmp.Or(os.Getenv("DATABASE_PATH"), "app.db"))
	if err != nil {
		log.Fatal(err)
	}

	// go run . seed "Name" email@example.com
	if len(os.Args) > 1 && os.Args[1] == "seed" {
		if err := seed(database.DB, os.Args[2:]); err != nil {
			log.Fatal(err)
		}
		return
	}

	if err := models.Migrate(database.DB); err != nil {
		log.Fatal(err)
	}

	// COOKIE_INSECURE=1 (in .env) lets the login cookie travel over plain
	// http, which a browser needs on http://localhost or from another device
	// on the same Wi-Fi. Leave it out behind https.
	app, err := newApp(database, os.Getenv("COOKIE_INSECURE") == "1")
	if err != nil {
		log.Fatal(err)
	}

	port := os.Getenv("PORT")
	if port == "" {
		port = "3000"
	}
	log.Printf("server listening on http://localhost:%s (docs: /docs)", port)
	if err := app.Listen(":" + port); err != nil {
		log.Fatal(err)
	}
}

// webPages are the addresses of the React app's pages (web/src/App.tsx),
// except "/", which Static serves.
var webPages = []string{"/kalender", "/link", "/akun"}

// newApp builds the whole app on an open database. The tests use it too.
func newApp(database *db.Plugin, insecure bool) (*aemeath.App, error) {
	app := aemeath.New()

	// Behind a reverse proxy or load balancer (Docker, Nginx, most hosting
	// platforms), every request seems to come from the proxy. Put this first so
	// that logs and rate limits see the visitor's address instead:
	//
	//	app.Use(aemeath.RealIP(aemeath.PrivateNetworks()...))
	app.Use(
		aemeath.SecurityHeaders(),
		aemeath.RequestID(),
		aemeath.Logger(),
		aemeath.Recover(),
		aemeath.Gzip(),
	)

	// Login. Sessions live in memory: everyone logs in again after a restart,
	// which is fine on a laptop.
	app.Use(
		session.Middleware(session.Config{Store: session.NewMemoryStore(), TTL: 30 * 24 * time.Hour, Insecure: insecure}),
		csrf.Middleware(csrf.Config{}),
		handlers.CurrentUser,
	)

	// CORS is off: browsers only let pages from this server's origin read its
	// answers. The React app needs nothing more (in development, Vite
	// forwards its API calls to this server). If a frontend on another
	// origin calls this API, allow that origin only:
	//
	//	app.Use(aemeath.CORS(aemeath.CORSConfig{AllowOrigins: []string{"https://app.example.com"}}))

	// GET /healthz (liveness) and GET /readyz (readiness) for load balancers.
	app.EnableHealth()

	// On Kubernetes or behind a load balancer, keep serving for a few seconds
	// after the stop signal while /readyz already answers 503, so that no
	// request is refused during a deploy:
	//
	//	app.SetShutdownDelay(5 * time.Second)

	// "aemeath generate" registers what it creates right after these two
	// comments (plugins first, because handlers may need them). Move them
	// wherever you like, but keep the order: plugins, then handlers.
	// aemeath:plugins
	if err := app.RegisterPlugin(database); err != nil {
		return nil, err
	}
	// aemeath:handlers
	handlers.AuthHandler(app)
	hub := handlers.NewHub()
	handlers.ContentHandler(app, hub)
	handlers.EventsHandler(app, hub)

	// The React app in web/. Run "npm run build" there to fill web/dist; while
	// developing, use "npm run dev" in web/ instead (it proxies /api to this server).
	app.Static("/", "web/dist")

	// Static only serves files, so reloading the browser on /akun would answer
	// 404. The pages of the React app get its index.html instead, and the app
	// shows the right page from the address.
	for _, page := range webPages {
		app.Handle("GET", page, func(c *aemeath.Ctx) error {
			http.ServeFile(c.W, c.R, "web/dist/index.html")
			return nil
		})
	}

	// Interactive API docs at /docs. /client.ts, /schemas.ts (Zod) and /hooks.ts
	// (React Query) are generated from the same Go types.
	//
	// They are public: anyone can read your routes and their types. Before
	// production, decide whether that is fine. To show them only to admins,
	// register them on a group with your own check instead:
	//
	//	admin := app.Group("/admin", requireAdmin)
	//	admin.EnableDocs(aemeath.Info{...}) // /admin/docs
	//	admin.EnableClient()                // /admin/client.ts, ...
	//
	// https://naufalraism.github.io/aemeath/guide/auth#api-docs-in-production
	app.EnableDocs(aemeath.Info{Title: "Aemeath Konten", Version: "0.1.0"})
	app.EnableClient()

	return app, nil
}
