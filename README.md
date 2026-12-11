# Aemeath Konten

Perencana konten Instagram dan shortlink untuk dua orang. Built with [Aemeath](https://github.com/naufalraism/aemeath).

## Pertama kali

```bash
cp .env.example .env                              # COOKIE_INSECURE=1 untuk http://localhost
go run . seed "Naufal" naufal@example.com         # membuat akun dan mencetak password sekali
```

Jalankan `seed` lagi dengan email yang sama untuk memberi akun itu password baru (lupa password). Ganti password di halaman Akun setelah masuk.

## Run it

```bash
aemeath dev --ts-out web/src/api        # the API with hot reload (http://localhost:3000)
go test ./...      # run the tests
```

The React app lives in `web/`. In a second terminal:

```bash
cd web
npm install
npm run dev        # http://localhost:5173, proxies /api to the Go server
```

`aemeath dev --ts-out web/src/api` rewrites the typed client, the Zod schemas and the React Query hooks in `web/src/api/` every time the Go code changes, so the frontend always matches the API.

For production, `npm run build` in `web/` fills `web/dist`, which the Go server serves at `/`.

## Add more

```bash
aemeath generate api Product --db   # CRUD handlers + tests, registered in main.go for you
aemeath generate job SendEmail                      # a background job with a retrying runner
aemeath generate docker                             # Dockerfile + docker-compose.yml
aemeath ts --out web/src/api                        # TypeScript client, Zod schemas, React Query hooks
```

The database is SQLite: the file `app.db` (ignored by git), or the path in `DATABASE_PATH`. In Docker it is `/app/data/app.db`, in a volume that outlives the container. Each generated resource creates its own table when the server starts.

