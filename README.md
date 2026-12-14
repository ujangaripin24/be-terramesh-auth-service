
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