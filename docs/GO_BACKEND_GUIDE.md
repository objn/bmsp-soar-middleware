# Go Backend Project Guide

คู่มือนี้ตรงกับ base project `bmsp-soar-middleware` ใช้ chi, PostgreSQL และ `database/sql` ผ่าน pgx

## 1. โครงสร้างโปรเจกต์

```text
bmsp-soar-middleware/
├── cmd/api/main.go                 # ประกอบ dependencies และ graceful shutdown
├── internal/
│   ├── config/                     # โหลด .env และตรวจ PORT / DATABASE_URL
│   └── platform/
│   │   ├── database/               # PostgreSQL connection pool
│   │   ├── response/               # JSON response/error
│   │   └── router/                 # routes, CORS, request ID, logging, recovery
├── docs/GO_BACKEND_GUIDE.md
├── .env.example
├── .gitignore
├── .dockerignore
├── Dockerfile
├── docker-compose.yml
├── go.mod
├── go.sum
└── README.md
```

เมื่อเพิ่ม business API ให้แยก request flow เป็น HTTP → router/middleware → handler → service → repository → PostgreSQL

`internal` เก็บโค้ดเฉพาะแอป เพิ่ม module ตาม resource ที่ต้องใช้จริง เช่น `product` หรือ `order` ไม่จำเป็นต้องมี module ทุกตาราง

## 2. Setup และ configuration

ต้องมี Go 1.27 ขึ้นไปตาม `go.mod` และ PostgreSQL ภายนอก สำหรับ container ต้องมี Docker Engine/Desktop และ Compose

```sh
go version
go mod download
```

คัดลอก `.env.example` เป็น `.env` เฉพาะกรณียังไม่มีไฟล์:

```sh
cp .env.example .env
```

PowerShell ใช้ `Copy-Item .env.example .env` แทน แล้วแก้ค่า:

```env
APP_ENV=development
PORT=8080
DATABASE_URL=postgres://app:password@host.docker.internal:5432/bmsp_soar?sslmode=disable
```

| Variable | ข้อกำหนด |
| --- | --- |
| `APP_ENV` | optional, default `development`; ระบุ environment ใน log |
| `PORT` | required, เลข 1–65535; ใช้ HTTP listener และ Compose port mapping |
| `DATABASE_URL` | required, URL scheme `postgres` หรือ `postgresql` พร้อม hostname |

แอปอ่าน `.env` จาก working directory ผ่าน godotenv โดยไม่ทับ environment ที่ตั้งไว้แล้ว จึงใช้ได้ทั้ง `go run`, binary และ container ห้าม commit secret จริง `.env` ถูก exclude จาก Git และ Docker build context

รัน local ใช้ hostname ที่เครื่องเข้าถึงได้ เช่น `localhost` ส่วน container ที่เชื่อม DB บน host ใช้ `host.docker.internal` (Compose กำหนด host gateway ไว้แล้ว) ถ้าเป็น remote DB ใช้ hostname จริง และตั้ง SSL ตาม environment

## 3. รันใช้งาน

```sh
go run ./cmd/api
```

หรือ build:

```sh
go build -o bin/api ./cmd/api
./bin/api
```

Windows ใช้ `go build -o bin/api.exe ./cmd/api` และ `./bin/api.exe` โดยรันจาก project root เพื่อโหลด `.env`

### Docker Compose

```sh
docker compose up --build -d
docker compose logs -f api
docker compose down
```

Compose มี service `api` เท่านั้น ไม่มี database service อ่าน `.env` ผ่าน `env_file` และ publish `${PORT}:${PORT}` ต้องกำหนด `PORT` ก่อนรัน หาก export `PORT` ใน shell ค่านั้นจะใช้ทั้ง mapping และ container

Dockerfile ใช้ multi-stage build (`golang:1.27-alpine` → `alpine:3.23`), static Go binary, CA certificates และ non-root user ส่ง config ตอน runtime ไม่มี credential ฝังใน image

หากใช้ `docker run` โดยตรง ให้ส่ง `--env-file .env` และ `-p <PORT>:<PORT>` ตามค่าที่ตั้งไว้ เพิ่ม `--add-host host.docker.internal:host-gateway` หาก DB อยู่บน host

### Endpoints และ CORS

| Method | Path | Result |
| --- | --- | --- |
| GET | `/health` | `200 {"status":"ok"}` ไม่ตรวจ DB |
| OPTIONS | ทุก path | `204` สำหรับ CORS preflight |

```sh
curl http://localhost:8080/health
```

เปลี่ยน `8080` ตาม `PORT` Error ใช้รูปแบบ `{"error":"message"}` route ที่ไม่มีตอบ `404` และ method ที่ไม่รองรับตอบ `405`

CORS อนุญาตทุก origin (`Access-Control-Allow-Origin: *`) ทุก method/header ที่ร้องขอ รวม `Authorization` โดยสะท้อน requested method/header ใน preflight ไม่เปิด cookie credentials แบบ cross-origin เพราะใช้ wildcard origin

มีเฉพาะ `GET /health` สำหรับ Docker healthcheck ยังไม่มี business API แอปเตรียม database pool จาก `DATABASE_URL` โดยไม่ ping หรือแก้ schema ตอนเริ่ม `/health` ตรวจเฉพาะ HTTP server ไม่ตรวจ DB

## 4. Database และ migrations

เชื่อมต่อ PostgreSQL ตาม DATABASE_URL ใน .env โดย base นี้ยังไม่มี schema, migration หรือ seed ข้อมูล เมื่อเพิ่ม API ที่ใช้ DB ให้สร้าง migration ตาม schema จริงและใช้ migration tool ของทีม ไม่มีการรัน migration อัตโนมัติ

## 5. เพิ่ม API ตาม resource/table

ตัวอย่างเพิ่ม `product`:

1. เพิ่ม `migrations/000001_create_products.up.sql` และ `.down.sql` ตาม schema จริง
2. สร้าง `internal/modules/product/model.go` สำหรับ entity และ request/response DTO
3. เพิ่ม `repository.go` รับ `*sql.DB` ใช้ `QueryRowContext`/`ExecContext` พร้อม SQL placeholders `$1`, `$2` ห้ามต่อ input ลง query
4. เพิ่ม `service.go` รับ repository interface เพื่อ validate input และทดสอบโดยไม่ต้องเชื่อม DB
5. เพิ่ม `handler.go` parse path parameter ด้วย `chi.URLParam`, ตั้ง context timeout, เรียก service แล้วตอบผ่าน `response.JSON`/`response.Error`
6. ประกอบ `repository → service → handler` ใน `cmd/api/main.go` ส่ง handler เข้า router และลงทะเบียน route ภายใต้ `/api/v1`
7. เพิ่ม tests สำหรับ validation, not found, database error และ response ที่จำเป็น พร้อมปรับเอกสาร

เมื่อเพิ่ม module ให้แปลง `sql.ErrNoRows` เป็น domain not-found error และแยก DB failure เป็น `500` อย่าตอบทุก error เป็น `404` หรือส่ง SQL/connection string ให้ client

สำหรับ list endpoint ให้พิจารณา pagination/filter/sorting ข้อมูลจำกัดสิทธิ์ให้เพิ่ม authorization/ownership ตามระบบ หาก use case ทำงานหลายตารางให้ service ประสาน repository และ transaction เมื่อจำเป็น

## 6. Maintenance และตรวจสอบ

```sh
gofmt -w cmd internal
go mod tidy
go vet ./...
go test ./...
go build ./...
docker compose config --quiet
```

Router test ครอบคลุมเฉพาะ `/health` ที่ Docker healthcheck ใช้ และ config tests ตรวจการโหลด/validate environment โดยไม่ใช้ credential จริงหรือแก้ข้อมูลใน DB การตรวจ container runtime ต้องมี Docker daemon ทำงาน ยังไม่มี endpoint ตรวจ DB

ระบบตั้ง HTTP timeouts, PostgreSQL connection pool และ graceful shutdown เมื่อได้รับ interrupt/SIGTERM: HTTP shutdown สูงสุด 10 วินาที ขณะที่ Compose ให้เวลา stop 15 วินาที Logs เป็น JSON พร้อม request ID โดยไม่ log raw driver errors ซึ่งอาจมี secret

ก่อนเปลี่ยน schema ให้ทดสอบ migration กับ development DB ตรวจ API/data compatibility และจัดลำดับ deployment ให้ schema พร้อมก่อนเปิดโค้ดใหม่ ดูแล dependencies, connection pool, error rate และสำรอง/ทดสอบ restore database ตามขั้นตอนของทีม
