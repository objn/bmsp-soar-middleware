# Go Backend Project Guide

คู่มือนี้ตรงกับ base project `bmsp-soar-middleware` ใช้ chi, PostgreSQL และ `database/sql` ผ่าน pgx

## 1. โครงสร้างโปรเจกต์

```text
backend/
├── cmd/api/main.go                 # ประกอบ dependencies และ graceful shutdown
├── internal/
│   ├── config/                     # โหลด .env และตรวจ PORT / DATABASE_URL
│   ├── platform/
│   │   ├── database/               # PostgreSQL connection pool
│   │   ├── apidocs/                # OpenAPI spec และ ReDoc ที่ embed ใน binary
│   │   ├── response/               # JSON response/error
│   │   └── router/                 # routes, CORS, request ID, logging, recovery
│   └── modules/webhook/handler.go   # รับ GET/POST webhook
├── .dockerignore
├── Dockerfile
├── go.mod
├── go.sum
└── README.md
```

เมื่อเพิ่ม business API ให้แยก request flow เป็น HTTP → router/middleware → handler → service → repository → PostgreSQL

`internal` เก็บโค้ดเฉพาะแอป เพิ่ม module ตาม resource ที่ต้องใช้จริง เช่น `product` หรือ `order` ไม่จำเป็นต้องมี module ทุกตาราง

## 2. Setup และ configuration

คำสั่ง Go ในคู่มือนี้ให้รันจากโฟลเดอร์ `backend` (ใช้ `cd backend` ก่อน) ส่วนคำสั่ง Docker Compose ให้รันจาก root ของ repository ส่วน Frontend แยกอยู่ใน `frontend` ดู [คู่มือ Frontend](../frontend/README.md) และ [README หลัก](../README.md) แต่ละฝั่งมี Dockerfile ของตัวเอง ส่วน `.env`, `.env.example` และ `docker-compose.yml` ใช้ร่วมกันที่ root

ต้องมี Go 1.27 ขึ้นไปตาม `go.mod` และ PostgreSQL ภายนอก สำหรับ container ต้องมี Docker Engine/Desktop และ Compose

```sh
go version
go mod download
```

คัดลอก `.env.example` ที่ root เป็น `.env` เฉพาะกรณียังไม่มีไฟล์ โดยรันจาก backend:

```sh
cp ../.env.example ../.env
```

PowerShell ใช้ `Copy-Item ../.env.example ../.env` แทน แล้วแก้ค่า:

```env
APP_ENV=development
PORT=8080
DATABASE_URL=postgres://app:password@host.docker.internal:5432/bmsp_soar?sslmode=disable
FRONTEND_PORT=5173
VITE_API_BASE_URL=http://localhost:8080
```

| Variable | ข้อกำหนด |
| --- | --- |
| `APP_ENV` | optional, default `development`; ระบุ environment ใน log |
| `PORT` | required, เลข 1–65535; ใช้ HTTP listener และ Compose port mapping |
| `DATABASE_URL` | required, URL scheme `postgres` หรือ `postgresql` พร้อม hostname |

แอปอ่าน `.env` ที่ root ผ่าน godotenv โดยค้นจาก working directory และ fallback ไป parent เมื่อรันจาก backend โดยไม่ทับ environment ที่ตั้งไว้แล้ว จึงใช้ได้ทั้ง `go run`, binary และ container ห้าม commit secret จริง `.env` ถูก exclude จาก Git และ Docker build context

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

Windows ใช้ `go build -o bin/api.exe ./cmd/api` และ `./bin/api.exe` โดยรันจากโฟลเดอร์ `backend` เพื่อโหลด `.env`

### Docker Compose

```sh
docker compose up --build -d
docker compose logs -f api
docker compose down
```

Compose รวม `api` และ `frontend` ไม่มี database service อ่าน `.env` ที่ root อัตโนมัติ Backend ใช้ `PORT` และ frontend ใช้ `FRONTEND_PORT` ทั้ง listener และ port mapping ส่ง database credentials ให้ API เท่านั้น ต้องกำหนด port ทั้งสองไม่ซ้ำกัน

Dockerfile ใช้ multi-stage build (`golang:1.27-alpine` → `alpine:3.23`), static Go binary, CA certificates และ non-root user ส่ง config ตอน runtime ไม่มี credential ฝังใน image

หากใช้ `docker run` โดยตรง ให้ส่ง `--env-file ../.env` และ `-p <PORT>:<PORT>` ตามค่าที่ตั้งไว้ เพิ่ม `--add-host host.docker.internal:host-gateway` หาก DB อยู่บน host

### Endpoints และ CORS

| Method | Path | Result |
| --- | --- | --- |
| GET | `/health` | `200 {"status":"ok"}` ไม่ตรวจ DB |
| GET | `/webhook` | รับ webhook ผ่าน query parameters ตอบ `200 {"status":"forwarded"}` |
| POST | `/webhook` | รับ webhook ผ่าน body ตอบ `200 {"status":"forwarded"}` |
| OPTIONS | ทุก path | `204` สำหรับ CORS preflight |
| GET | `/apidocs/` | ReDoc API reference พร้อม schema และตัวอย่าง request/response |
| GET | `/apidocs/openapi.json` | OpenAPI 3.0.3 specification |

```sh
curl http://localhost:8080/health
curl "http://localhost:8080/webhook?token=<TOKEN>&event=test"
curl -X POST "http://localhost:8080/webhook?token=<TOKEN>" -H 'Content-Type: application/json' -d '{"event":"test"}'
```

เปลี่ยน `8080` ตาม `PORT` Error ใช้รูปแบบ `{"error":"message"}` route ที่ไม่มีตอบ `404` และ method ที่ไม่รองรับตอบ `405`

CORS สะท้อน Origin เพื่อรองรับ cookie credentials และอนุญาตทุก requested method/header ใน preflight ส่วน account/management API ตรวจ Origin ให้ตรง FRONTEND_ORIGIN หรือ origin ของ backend และต้องส่ง X-CSRF-Protection: 1 สำหรับคำขอแก้ไขข้อมูล ดู [Login/RBAC Guide](AUTH_GUIDE.md) ส่วน /webhook ยังเปิดรับทุก Origin

`GET /health` ใช้สำหรับ Docker healthcheck ส่วน webhook GET/POST ต้องส่ง token ผ่าน query แล้วตรวจ token ใน PostgreSQL ก่อนส่งต่อ ดู [Webhook Guide](WEBHOOK_GUIDE.md) สำหรับตัวอย่าง query/body, token lifecycle, init และ API จัดการปลายทาง

GET ส่ง query ที่ไม่ใช่ token เป็น JSON (ค่าเดี่ยวเป็น string, ค่าซ้ำเป็น array) ส่วน POST ส่ง raw body/Content-Type เดิม ทั้งสองวิธีใช้ URL และ method ปลายทางตาม config ของ token ตอบ 200 forwarded เมื่อปลายทางตอบ 2xx เท่านั้น

## 4. Database และ init

Backend ตรวจ DB ทุกครั้งก่อนเริ่ม HTTP server โดยใช้ PostgreSQL 13+ ตารางใช้ prefix bmsp_middleware_ และ ID เป็น UUID ใช้ `backend/internal/platform/database/init.sql` ไฟล์เดียว มี CREATE TABLE IF NOT EXISTS ไม่มี ALTER หรือคำสั่งลบข้อมูล ทำใน transaction พร้อม advisory lock รันซ้ำ UUID/config/sample คงเดิม ไม่สร้าง database ใหม่ ต้องมีสิทธิ์ CREATE ตาราง คำสั่ง go run ./cmd/migrate ใช้ init เองได้ ไม่มีการแปลง schema รุ่นเก่าอัตโนมัติ

ดู [Webhook Guide](WEBHOOK_GUIDE.md) สำหรับ flow สร้าง key ก่อน, รับ sample และ map body

Management API ใช้ session cookie และ RBAC ดู [Login/RBAC Guide](AUTH_GUIDE.md) สำหรับ Admin/Developer/User/Visitor, Profile และ FRONTEND_ORIGIN Startup ใช้ init.sql ไฟล์เดียวสร้าง users/sessions เพิ่ม โดยรักษา Webhook เดิม

## 5. เพิ่ม API ตาม resource/table

ตัวอย่างเพิ่ม `product`:

1. เพิ่ม `migrations/000001_create_products.up.sql` และ `.down.sql` ตาม schema จริง
2. สร้าง `internal/modules/product/model.go` สำหรับ entity และ request/response DTO
3. เพิ่ม `repository.go` รับ `*sql.DB` ใช้ `QueryRowContext`/`ExecContext` พร้อม SQL placeholders `$1`, `$2` ห้ามต่อ input ลง query
4. เพิ่ม `service.go` รับ repository interface เพื่อ validate input และทดสอบโดยไม่ต้องเชื่อม DB
5. เพิ่ม `handler.go` parse path parameter ด้วย `chi.URLParam`, ตั้ง context timeout, เรียก service แล้วตอบผ่าน `response.JSON`/`response.Error`
6. ประกอบ `repository → service → handler` ใน `cmd/api/main.go` (ภายใน `backend`) ส่ง handler เข้า router และลงทะเบียน route ภายใต้ `/api/v1`
7. ปรับ `backend/internal/platform/apidocs/openapi.json` (path จาก root) ให้ตรงกับ method/path/request/response แล้ว rebuild Backend เปิด `/apidocs/` เพื่ออ่านเอกสาร ReDoc ใช้ Webhook Tester หรือ API client สำหรับส่งคำขอทดสอบ โดย spec และ UI assets ถูก embed ใน binary
8. เพิ่ม tests สำหรับ validation, not found, database error และ response ที่จำเป็น พร้อมปรับเอกสาร

เมื่อเพิ่ม module ให้แปลง `sql.ErrNoRows` เป็น domain not-found error และแยก DB failure เป็น `500` อย่าตอบทุก error เป็น `404` หรือส่ง SQL/connection string ให้ client

สำหรับ list endpoint ให้พิจารณา pagination/filter/sorting ข้อมูลจำกัดสิทธิ์ให้เพิ่ม authorization/ownership ตามระบบ หาก use case ทำงานหลายตารางให้ service ประสาน repository และ transaction เมื่อจำเป็น

## 6. Maintenance และตรวจสอบ

```sh
gofmt -w cmd internal
go mod tidy
go vet ./...
go test ./...
go build ./...
```

ตรวจ Compose จาก root:

```sh
docker compose config --quiet
```

Router test ครอบคลุมเฉพาะ `/health` ที่ Docker healthcheck ใช้ และ config tests ตรวจการโหลด/validate environment โดยไม่ใช้ credential จริงหรือแก้ข้อมูลใน DB การตรวจ container runtime ต้องมี Docker daemon ทำงาน ยังไม่มี endpoint ตรวจ DB

ระบบตั้ง HTTP timeouts, PostgreSQL connection pool และ graceful shutdown เมื่อได้รับ interrupt/SIGTERM: HTTP shutdown สูงสุด 10 วินาที ขณะที่ Compose ให้เวลา stop 15 วินาที Logs เป็น JSON พร้อม request ID โดยไม่ log raw driver errors ซึ่งอาจมี secret

ก่อนเปลี่ยน schema ให้ทดสอบ migration กับ development DB ตรวจ API/data compatibility และจัดลำดับ deployment ให้ schema พร้อมก่อนเปิดโค้ดใหม่ ดูแล dependencies, connection pool, error rate และสำรอง/ทดสอบ restore database ตามขั้นตอนของทีม

Config ต่อ token รองรับ description, URL, method (GET/POST/PUT/PATCH/DELETE), original body/JSON template และเงื่อนไข field เท่ากับค่าแบบ AND ตั้งได้จากหน้าเว็บ Startup เรียก init อัตโนมัติโดยไม่แก้ไขข้อมูลเดิม API คืน id เป็น UUID string และ path {id} ใช้ UUID ดูรายละเอียดใน [Webhook Guide](WEBHOOK_GUIDE.md)
