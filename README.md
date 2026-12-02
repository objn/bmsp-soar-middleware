# BMSP SOAR Middleware

Go REST API base project ใช้ chi พร้อม config และ PostgreSQL connection pool ผ่าน pgx (`database/sql`) สำหรับเพิ่ม module ภายหลัง

## เริ่มใช้งาน

ต้องมี Go 1.27 ขึ้นไปและ PostgreSQL ภายนอก หรือ Docker พร้อม Compose สำหรับรัน container

1. คัดลอก `.env.example` เป็น `.env` หากยังไม่มีไฟล์
2. กำหนด `PORT` และ `DATABASE_URL` ให้ตรงกับ environment
3. รัน API:

```sh
go mod download
go run ./cmd/api
```

แอปอ่าน `.env` จาก working directory อัตโนมัติ โดย environment variables ที่ตั้งไว้แล้วมีลำดับความสำคัญสูงกว่า

```env
APP_ENV=development
PORT=8080
DATABASE_URL=postgres://app:password@host.docker.internal:5432/bmsp_soar?sslmode=disable
```

รันตรงบนเครื่องใช้ hostname ของ DB ที่เข้าถึงได้ เช่น `localhost` ส่วน container ที่เชื่อม DB บน host ให้ใช้ `host.docker.internal` ถ้าเป็น DB remote ให้ใช้ hostname จริง ตั้งค่า SSL ตามฐานข้อมูลที่ใช้งาน

## Docker

```sh
docker compose up --build -d
docker compose logs -f api
docker compose down
```

Compose มีเฉพาะ service `api` อ่าน config จาก `.env` และ map port `${PORT}:${PORT}` ไม่มี database service ตัว image ใช้ multi-stage build รันด้วย non-root user และไม่บรรจุ `.env`

## Endpoints

| Method | Path | พฤติกรรม |
| --- | --- | --- |
| GET | `/health` | Liveness: `200` เมื่อ HTTP server ทำงาน ไม่เช็ค DB |

```sh
curl http://localhost:8080/health
```

เปลี่ยน `8080` ตาม `PORT` ที่ตั้งไว้ มีเฉพาะ `/health` สำหรับ Docker healthcheck ยังไม่มี business API หรือ migration แอปเตรียม database pool จาก `DATABASE_URL` โดยไม่ ping หรือแก้ schema ตอนเริ่ม

CORS เปิดทุก origin (`*`) ทุก requested method/header รวม `Authorization` และตอบ preflight `OPTIONS` ด้วย `204` ไม่เปิด cookie credentials แบบ cross-origin เพราะใช้ wildcard origin

Docker healthcheck ใช้ `/health` สำหรับ process liveness ไม่ตรวจการเชื่อมต่อ DB

## ตรวจสอบและ build

```sh
gofmt -w cmd internal
go mod tidy
go vet ./...
go test ./...
go build -o bin/api ./cmd/api
```

บน Windows ใช้ `go build -o bin/api.exe ./cmd/api` และ `./bin/api.exe`

รายละเอียดโครงสร้าง การจัดการ migration และเพิ่ม module: [Go Backend Guide](docs/GO_BACKEND_GUIDE.md)
