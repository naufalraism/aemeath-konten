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

## Dipakai berdua dari Wi-Fi yang berbeda

[Tailscale](https://tailscale.com) membuat jaringan pribadi antara laptop ini dan perangkat temanmu. Aplikasinya tidak terbuka untuk internet. Laptop harus menyala, dan `/r/...` juga hanya bisa dibuka lewat jaringan itu.

**Sekali saja, di laptop ini:** pasang Tailscale dari https://tailscale.com/download, lalu masuk.

**Setiap kali mau dipakai**, di folder proyek (hentikan dulu `aemeath dev`):

```bash
cd web
npm install
npm run build        # mengisi web/dist
cd ..
aemeath dev          # biarkan jalan
```

Di terminal kedua:

```bash
tailscale serve 3000   # biarkan jalan; Ctrl+C untuk berhenti
```

Perintah itu mencetak alamat `https://<nama-laptop>.<jaringan>.ts.net`. Pertama kali, ia bisa meminta kamu membuka sebuah halaman untuk mengaktifkan HTTPS. Isi alamat itu di `.env` sebagai `APP_URL`, supaya link di email pengingat bisa dibuka dari HP.

**Mengundang teman:** buka https://login.tailscale.com/admin/machines, klik menu `...` di laptop ini, pilih **Share**, lalu kirim link undangannya langsung ke temanmu. Temanmu memasang Tailscale, masuk dengan akunnya sendiri, menerima undangan, lalu membuka alamat tadi. Ia hanya bisa menjangkau laptop ini, bukan perangkatmu yang lain. Pakai link itu seperti password: jangan ditaruh di grup.

Kalau kalian berdua selalu memakai alamat `https` itu, hapus `COOKIE_INSECURE=1` dari `.env`.

Buat akunnya dengan `go run . seed "Nama" email@example.com`, dan minta ia mengganti password di halaman Akun.

## Keamanan

- **Ganti password** mengeluarkan semua perangkat lain dari akun itu. `seed` untuk akun yang sudah ada tidak bisa melakukannya selama server jalan: nyalakan ulang servernya.
- **Log** menyebut siapa (`user`, nomor akun), kapan dan dari mana (`remote`) untuk setiap permintaan.
- **`/docs`** dan `/openapi.json` hanya bisa dibuka setelah masuk.

## Add more

```bash
aemeath generate api Product --db   # CRUD handlers + tests, registered in main.go for you
aemeath generate job SendEmail                      # a background job with a retrying runner
aemeath generate docker                             # Dockerfile + docker-compose.yml
aemeath ts --out web/src/api                        # TypeScript client, Zod schemas, React Query hooks
```

The database is SQLite: the file `app.db` (ignored by git), or the path in `DATABASE_PATH`. In Docker it is `/app/data/app.db`, in a volume that outlives the container. Each generated resource creates its own table when the server starts.

