
---

### 1. Struktur Folder yang Direkomendasikan

```text
be-terramesh-auth-service/
├── cmd/
│   └── server/              # atau langsung main.go jika hanya 1 binary
│       └── main.go          # entrypoint: load config, init DB, wire dependencies, start Gin
├── internal/
│   ├── config/              # konfigurasi env (DB, JWT, port, dsb.)
│   ├── database/            # koneksi DB, connection pool, health check, runner migrasi (opsional)
│   ├── domain/              # (atau modul fitur, misal auth/, token/)
│   │   ├── entity/          # struct domain murni (tanpa tag JSON/DB jika ingin bersih, atau model inti)
│   │   ├── repository/      # interface & implementasi query DB
│   │   ├── usecase/         # logika bisnis inti
│   │   └── delivery/        # atau handler/ & router/ (HTTP Gin handler, DTO request/response, route)
│   └── shared/              # utilitas internal service: middleware (JWT/tenant), response, validator, error
├── migrations/              # file migrasi SQL terisolasi milik service ini (*.up.sql / *.down.sql)
├── .env                     # lokal saja (wajib masuk .gitignore)
├── .env.example             # template variabel env tanpa nilai rahasia
├── .gitignore
├── Dockerfile
├── go.mod
├── go.sum
└── README.md

```

---

### 2. Perbedaan Tegas `internal/`, `domain/`, dan `shared/`

* **`internal/` (Batas Kapsulasi Go):**
Menjadi rumah bagi seluruh kode privat *service* ini (`config`, `database`, `domain`, `shared`). Tidak ada *package* di luar modul ini yang bisa mengimpornya.
* **`domain/` (Logika & Struktur Bisnis Service):**
Berisi entitas, aturan bisnis (`usecase`), akses data (`repository`), dan lapisan HTTP Gin (`handler`/`router`). Jika suatu saat satu *service* punya lebih dari satu domain (misalnya di `be-terramesh-gis-service` ada `project`, `vector_feature`, dan `raster_layer`), struktur per domain ini mudah diduplikasi per modul.
* **`shared/` (Utilitas Lintas Modul *di Dalam Service yang Sama*):**
Cocok untuk hal-hal teknis yang dipakai bersama antar-*domain* di repo ini: *middleware* autentikasi & ekstraksi `company_id`, format standar JSON *response*, *error helper*, atau *custom validator*. **Bukan** tempat menaruh logika bisnis lintas *service*.

---

### 3. Catatan Penting untuk Konsistensi Antar-Repo

1. **Samakan Pola di 3 Service Backend:**
Gunakan pola yang sama di `be-terramesh-auth-service`, `be-terramesh-user-service`, dan `be-terramesh-gis-service` agar saat berpindah antar-repo, kamu tidak perlu menebak-nebak letak *config*, *middleware*, atau *migrations*.
2. **Jangan Campur `migrations/` ke dalam Binary Jika Tidak Perlu:**
Menaruh `migrations/` di *root* membuat proses migrasi via CLI (`golang-migrate` / `goose`) atau *init container* / *step CI/CD* sangat jelas dan terpisah dari kode Go.
3. **Pisahkan `handler` dan `router` (Opsional tapi Bersih):**
Memecah *handler* (parsing body, validasi, panggil `usecase`, tulis JSON response) dan *router* (daftarkan *path* HTTP & *middleware*) menjaga kode tetap mudah dibaca saat *endpoint* mulai bertambah.

Struktur ini sudah sangat solid untuk dijadikan standar resmi seluruh *service* backend **TerraMesh**.