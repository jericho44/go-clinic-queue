# Clinic Queue API

REST API sederhana untuk mengelola sistem antrian harian di lingkungan klinik multi-poli. Dibangun dengan Go dan PostgreSQL, API ini memungkinkan klinik untuk mendaftarkan pasien, memberikan nomor antrian, dan mengelola proses pemanggilan antrian setiap hari.

## Fitur

- Daftarkan pasien baru dan berikan nomor antrian per klinik per hari
- Panggil pasien berikutnya dalam antrian
- Lihat daftar antrian hari ini untuk klinik tertentu, dengan filter status opsional
- Dokumentasi API dengan OpenAPI/Swagger
- Sudah ter-dockerisasi untuk kemudahan deployment

## Dokumentasi API

Dokumentasi interaktif tersedia di Swagger UI:  
`http://localhost:8080/swagger/index.html`

## Cara Memulai

### Prasyarat

- [Go 1.23+](https://golang.org/dl/)
- [Docker](https://www.docker.com/) dan [Docker Compose](https://docs.docker.com/compose/) (disarankan)
- [PostgreSQL](https://www.postgresql.org/) (jika tidak menggunakan Docker)

### Variabel Lingkungan

Salin `.env.example` menjadi `.env` dan isi konfigurasi Anda:

```env
PORT=8080
DB_HOST=localhost
DB_PORT=5432
DB_USER=postgres
DB_PASSWORD=yourpassword
DB_NAME=clinic_queue
```

### Menjalankan dengan Docker Compose

Perintah ini akan membangun aplikasi dan menjalankannya sesuai konfigurasi di `.env`:

```sh
docker compose up --build
```

untuk mematikan docker

```sh
docker compose down -v
```

Jika ingin menjalankan database PostgreSQL di Docker, lihat [`docker-compose.yml.bak`](docker-compose.yml.bak).

### Menjalankan Secara Lokal (tanpa Docker)

1. Pastikan PostgreSQL sudah berjalan dan database sudah dibuat.
2. Jalankan migrasi (otomatis saat aplikasi dijalankan).
3. Mulai server:

```sh
cd app
go run main.go migrate.go queue.go
```

## Generate Doc Swagger

```sh
swag init --output docs --generalInfo main.go --dir .
```

## Skema Database

Lihat [`db/init.sql`](db/init.sql) untuk skema.

- `patients`: Menyimpan data pasien.
- `queue_tickets`: Menyimpan tiket antrian per klinik per hari.

## Endpoint API

Semua endpoint diawali dengan `/api`.

### Ambil Antrian

- **POST** `/api/queue/take`
- Contoh request body:
  ```json
  {
    "clinic": "umum",
    "name": "John Doe",
    "phone": "08123456789"
  }
  ```
- Respon: Informasi tiket antrian

### Panggil Berikutnya

- **POST** `/api/queue/next`
- Contoh request body:
  ```json
  {
    "clinic": "umum"
  }
  ```
- Respon: Informasi tiket antrian berikutnya

### Daftar Antrian

- **GET** `/api/queue/list?clinic=umum&status=waiting`
- Query params:
  - `clinic` (wajib): Nama klinik
  - `status` (opsional): waiting, called, done, cancelled
- Respon: Daftar tiket antrian

### Health Check

- **GET** `/api/health`
- Respon: `OK`

## Pengembangan

- Tipe dan handler API ada di [`app/main.go`](app/main.go)
- Logika database ada di [`app/queue.go`](app/queue.go)
- Migrasi ada di [`app/migrate.go`](app/migrate.go)
- Dokumentasi Swagger di [`app/docs/`](app/docs/)

## Lisensi

MIT License

---

_Dibangun dengan Go, PostgreSQL, dan Docker._
