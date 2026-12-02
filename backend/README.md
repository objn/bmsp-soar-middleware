# Backend

Go 1.27 API ใช้ chi และ PostgreSQL ผ่าน pgx (`database/sql`) อ่าน config จาก `.env` ที่ root ของ repository โดย environment ที่ตั้งไว้แล้วมีความสำคัญสูงกว่า

กำหนด `PORT` (1–65535) และ `DATABASE_URL` (PostgreSQL URL) ส่วน `APP_ENV` default เป็น `development` ดู [ตัวอย่าง config](../.env.example)

รันจากโฟลเดอร์ `backend`:

```sh
go mod download
go run ./cmd/api
```

แอปหา `.env` จาก working directory และ fallback ไป parent เพื่อรองรับการรันจากโฟลเดอร์ backend

## Docker

รันจาก root:

```sh
docker compose up --build -d
docker compose logs -f api
docker compose down
```

Compose รวม API และ frontend ไม่มี DB service ส่งเฉพาะ `APP_ENV`, `PORT`, `DATABASE_URL` ให้ API map `${PORT}:${PORT}` และใช้ `/health` เป็น healthcheck Dockerfile อยู่ใน `backend` และรัน binary ด้วย non-root user

## API

| Method | Path | Result |
| --- | --- | --- |
| GET | `/health` | `200 {"status":"ok"}` ไม่ตรวจ DB |
| GET | `/webhook` | `200 {"status":"received"}` |
| POST | `/webhook` | `200 {"status":"received"}` |

Webhook handler อยู่ที่ `internal/modules/webhook/handler.go` ลงทะเบียนใน `internal/platform/router/router.go` POST รับทุก content type และ body ว่าง จำกัด 1 MiB (เกินตอบ `413`, อ่านไม่ได้ตอบ `400`) GET รับ query ปัจจุบันตอบรับเท่านั้น ไม่บันทึก ประมวลผล หรือ verify signature

CORS เปิดทุก origin พร้อม preflight `OPTIONS` → `204` path ที่ไม่มีตอบ `404` method ที่ไม่รองรับตอบ `405` ไม่มีการรัน migration หรือแก้ schema อัตโนมัติ database pool ยังไม่เชื่อมต่อจริงจนกว่าจะ query/ping

## Swagger

เปิด `http://localhost:<PORT>/docs/` เพื่อดูเอกสารและใช้ **Try it out** เรียก `/health` และ `/webhook` ทั้ง GET/POST ได้ Spec อยู่ที่ `/docs/openapi.json` ใช้ origin/port ของ API ที่เปิดอยู่ จึงไม่ต้องกำหนด host เพิ่ม

แก้เอกสาร API ที่ `internal/platform/apidocs/openapi.json` เมื่อเพิ่มหรือแก้ route แล้ว build/restart Backend ใหม่ ใช้ OpenAPI 3.0.3 แบบเขียน spec โดยตรง ไม่มีขั้นตอน generate ด้วย swag CLI ตัว spec และ Swagger UI assets ถูก embed ใน Go binary ใช้งานได้ทั้ง local/Docker โดยไม่ต้อง mount ไฟล์หรือโหลด UI จาก CDN

## ตรวจสอบ

รันจาก `backend`:

```sh
gofmt -w cmd internal
go test ./...
go vet ./...
go build -o bin/api ./cmd/api
```

Windows build เป็น `bin/api.exe` แล้วรัน `./bin/api.exe` จาก backend เพื่อโหลด `.env` ที่ parent

[คู่มือเพิ่ม API และดูแล Backend](../docs/GO_BACKEND_GUIDE.md)
