
---

### 1. Struktur Folder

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

### 2. Migraton

***Membuat migrasi baru***
```
migrate create -ext sql -dir migrations -seq <table-name>
```
***Mengecek ulang versi migrasi***
```
migrate --database "postgres://postgres:xxxx@0.0.0.0:9500 db_auth_terramesh?sslmode=disable" -path migrations version
```
***Meng-apply migrasi***
```
migrate --database "postgres://postgres:xxxx@0.0.0.0:9500 db_auth_terramesh?sslmode=disable" -path migrations up
```

### 3. Middleware guard shared for another service

***1. File `internal/shared/` yang Disalin***
Karena [middleware.shared.go](file:///home/pratiwi2401/Documents/Project%20App/Go%20Lang/be-terramesh-auth-service/internal/shared/middleware.shared.go) dan [jwt.shared.go](file:///home/pratiwi2401/Documents/Project%20App/Go%20Lang/be-terramesh-auth-service/internal/shared/jwt.shared.go) memanggil format error & JSON response dari package `shared` yang sama, salin 1 paket tipis ini:
- [middleware.shared.go](file:///home/pratiwi2401/Documents/Project%20App/Go%20Lang/be-terramesh-auth-service/internal/shared/middleware.shared.go)
- [jwt.shared.go](file:///home/pratiwi2401/Documents/Project%20App/Go%20Lang/be-terramesh-auth-service/internal/shared/jwt.shared.go) *(fungsi `Generate*` & `RefreshToken` di dalamnya boleh dihapus di service lain, atau dibiarkan saja juga tidak masalah)*
- [error.shared.go](file:///home/pratiwi2401/Documents/Project%20App/Go%20Lang/be-terramesh-auth-service/internal/shared/error.shared.go) & [response.shared.go](file:///home/pratiwi2401/Documents/Project%20App/Go%20Lang/be-terramesh-auth-service/internal/shared/response.shared.go) *(agar format response error `401` konsisten di semua microservice)*

### 2. Variabel `.env` yang Disalin ke Service Lain
- **`JWT_ACCESS_SECRET`** *(nilainya wajib sama persis dengan di `auth-service`; sedangkan **`JWT_REFRESH_SECRET` tidak perlu disalin** karena hak refresh hanya milik `auth-service`)*.
- **`DATA_CACHE_HOST`, `DATA_CACHE_PORT`, `DATA_CACHE_PASSWORD`** *(koneksi ke Redis yang sama untuk mengecek `auth:blacklist:<jti>` saat user sudah logout)*.

### 3. Penyesuaian Kecil di Service Tujuan (Misal `user-service`)
1. Buat implementasi kecil 1 fungsi `IsAccessTokenBlacklisted(ctx, jti)` ke Redis (`rdb.Exists(ctx, "auth:blacklist:"+jti)`) seperti di [session.repository.go](file:///home/pratiwi2401/Documents/Project%20App/Go%20Lang/be-terramesh-auth-service/internal/domain/repository/session.repository.go#L194-L207) untuk dimasukkan ke parameter `VerifyTokenMiddleware(accessSecret, blacklistChecker)`.
2. Di handler/usecase `user-service`, tinggal panggil:
   ```go
   userUUID := shared.GetUserIDFromContext(c)
   ```
   Lalu cocokkan `userUUID` tersebut ke tabel penampung user lokal milik `user-service` (hasil sinkronisasi dari Message Broker)!

Jadi alurnya sama persis seperti kemudahan yang biasa Anda pakai di Express.js, tapi tetap aman terhadap celah sisa waktu setelah logout.