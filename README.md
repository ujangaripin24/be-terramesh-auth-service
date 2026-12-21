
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


---

### 1. DLT (Dead Letter Topic) — *Rak "Bon Bermasalah" di Samping Dapur*
* **Analogi restoran:** Pesanan #42 masuk: *"Bakso tanpa kuah tapi pakai es batu."* Koki sudah coba 3 kali, tetap aneh dan bikin kompor macet. Daripada pesanan #43, #44, #45 ikut tertahan, koki menaruh bon #42 ke **rak khusus "Perlu Dicek Manager"** (DLT), lalu lanjut masak bon #43. Setelah manajer memperbaiki resep/catatan, bon #42 baru dimasak ulang.
* **Di TerraMesh:** Event `user.activated` yang gagal berkali-kali karena *bug* query/data dipindah ke topic DLT agar antrean user lain tidak macet.

### 2. Dual-Write Problem — *Sudah Dicatat Lunas di Kasir, Tapi Bon Tidak Pernah Sampai ke Dapur*
* **Analogi restoran:** Pembeli sudah bayar dan struknya tercatat lunas di mesin kasir (`UPDATE users SET is_active = true`), tapi saat pelayan mau mengoper kertas bon ke dapur, kertasnya jatuh/terbakar (`publish` ke broker gagal). Pembeli merasa sudah sah, tapi dapur tidak pernah tahu ada pesanan.
* **Solusinya (Outbox):** Kasir menulis dulu ke **buku keluar harian di meja kasir** dalam transaksi yang sama, lalu ada kurir khusus yang memastikan semua catatan di buku itu terkirim ke dapur.

### 3. Head-of-Line Blocking & Hot Partition — *Satu Meja VIP Memborong 1 Jalur Kompor*
* **Analogi restoran:** Dapur punya 2 jalur kompor (partisi). Semua pesanan dari **keluarga besar `company_id` yang sama** diarahkan ke kompor #1. Tiba-tiba satu pesanan di kompor #1 butuh waktu lama karena bahan kurang; pesanan lain di kompor #1 ikut macet, padahal kompor #2 nganggur.
* **Di TerraMesh:** *Partition key* yang terlalu terpusat (atau satu *retry* panjang di partisi yang sama) menghambat event lain di partisi tersebut.

### 4. Consumer Rebalance Storm & Session Timeout — *Koki Sering Ganti Shift Dadakan, Dapur Jadi Kacau*
* **Analogi restoran:** Dapur punya 3 koki. Tiap beberapa menit ada yang pingsan/keluar masuk karena kelelahan (`max.poll.interval.ms` terlewat atau *container* OOM). Setiap kali pergantian shift, semua koki harus berhenti masak, duduk bareng membagi ulang bon dari awal (*rebalance*). Hasilnya masakan telat dan ada bon yang sempat dimasak ulang.

### 5. Schema Mismatch & Serialization Drift — *Format Bon Berubah Tanpa Kasih Tahu Dapur*
* **Analogi restoran:** Kemarin kasir nulis `pedas: level 3`. Hari ini kasir ganti format jadi `level_cabai: "EXTRA_HOT_MAX_99"`. Koki di dapur bingung membaca tulisan itu, jadi gagal menyiapkan makanan sampai menunya disamakan lagi.

### 6. Clock Skew, Out-of-Order Events & Missing Prerequisite — *Bon "Antar Minuman" Datang Sebelum Bon "Pesan Meja"*
* **Analogi restoran:** Jam dinding kasir dan dapur beda 5 menit (*clock skew*). Akibatnya, bon *"tambah sambal ke meja 7"* sampai ke dapur lebih dulu daripada bon *"buka meja 7"*. Dapur bingung: *"Meja 7 siapa?"* Lalu menolak/menunda memprosesnya.

### 7. Backpressure, Broker Retention & Disk/Memory Limit — *Kertas Bon Menumpuk Sampai Gudang Penuh*
* **Analogi restoran:** Saat *weekend* ramai, kasir mencetak 10.000 bon per jam, tapi dapur cuma sanggup masak 500 bon. Rak arsip penuh (`disk/memory limit`), dan aturan restoran bilang *"bon yang lebih dari 24 jam dibuang"* (`retention`). Kalau dapur telat bangun, bon lama bisa terhapus sebelum sempat dimasak.

### 8. Network Partition, ACL/Auth Expiry & Poison ACK — *Pintu Dapur Terkunci, Badge Expired, atau Coret "Selesai" Keburu*
* **Analogi restoran:**
  * **Network Partition:** Lorong antara kasir dan dapur terputus banjir/renovasi—bon tidak bisa lewat.
  * **ACL/Auth Expiry:** Kartu akses kurir *expired* atau izin masuk ke rak `user.events` dicabut, jadi ditolak satpam.
  * **Poison ACK:** Koki **mencoret bon sebagai "SUDAH SELESAI" sebelum benar-benar menaruh makanan ke nampan**, lalu listrik padam. Makanan tidak pernah terkirim, dan bon-nya sudah terlanjur dianggap beres (tidak masuk DLT).