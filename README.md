# BMSP SOAR Middleware

Go Backend และ Vue 3 + Vite Frontend ธีมดำ/แดง พื้นหลังขาว ใช้ `.env` และ `docker-compose.yml` ร่วมกันที่ root ไม่มี database service ใน Compose

```text
bmsp-soar-middleware/
├── backend/                 # Go API และ Dockerfile
├── frontend/                # Vue, Vite, Nginx และ Dockerfile
├── docs/GO_BACKEND_GUIDE.md
├── .env                     # config จริง (ไม่ commit)
├── .env.example
└── docker-compose.yml
```

## Configuration

หากยังไม่มี `.env` ให้คัดลอก `.env.example` ที่ root เป็น `.env` แล้วตั้งค่า:

```env
APP_ENV=development
PORT=8080
DATABASE_URL=postgres://app:password@host.docker.internal:5432/bmsp_soar?sslmode=disable
FRONTEND_PORT=5173
VITE_API_BASE_URL=http://localhost:8080
```

| Variable | หน้าที่ |
| --- | --- |
| `APP_ENV` | environment ของ Backend, default `development` |
| `PORT` | port ของ Backend และ API port mapping |
| `DATABASE_URL` | PostgreSQL ภายนอก |
| `FRONTEND_PORT` | port ของ Vite dev/preview และ Nginx/Frontend port mapping |
| `VITE_API_BASE_URL` | URL ของ Backend ที่ browser เรียกได้ ต้องใช้ port ตรงกับ `PORT` |

port ทั้งสองต้องไม่ซ้ำกัน ค่า database และ port เดิมถูกเก็บไว้ใน `.env` ที่ย้ายมาจาก backend ส่วน frontend PORT เดิมเปลี่ยนชื่อเป็น `FRONTEND_PORT`

รัน Go บนเครื่องและ DB อยู่เครื่องเดียวกันใช้ `localhost`; ถ้า API อยู่ใน container และ DB อยู่บน host ใช้ `host.docker.internal` หากเป็น remote DB ให้ใช้ hostname และ SSL ตามระบบจริง หากเปิดหน้าเว็บจากเครื่องอื่นให้เปลี่ยน API URL จาก localhost เป็น hostname/IP ที่ browser เข้าถึงได้

`VITE_API_BASE_URL` เป็นข้อมูลสาธารณะที่ฝังใน frontend ตอน build ห้ามใส่ secrets ในค่า `VITE_` เปลี่ยน API URL แล้วต้อง build frontend ใหม่ Compose ส่ง `DATABASE_URL` ให้เฉพาะ service `api` ไม่ส่งให้ frontend

## Docker

รันจาก root:

```sh
docker compose up --build -d
docker compose logs -f
docker compose down
```

เปิด `http://localhost:5173` ตาม `FRONTEND_PORT` เพื่อเช็ค Backend และทดสอบ webhook GET/POST เริ่มหรือ build เฉพาะฝั่งได้ด้วย `docker compose up --build -d api` หรือ `docker compose up --build -d frontend`

Dockerfile ยังอยู่ในโฟลเดอร์ของแต่ละฝั่ง Go image รันด้วย non-root user ส่วน Vue ถูก build แล้วเสิร์ฟผ่าน Nginx แต่ละ container มี healthcheck Compose ไม่สร้าง DB หรือนำ migration ไปรันอัตโนมัติ

## Local development

ต้องมี Go 1.27+ และ Node.js 22.12+ (แนะนำ 24)

Terminal 1:

```sh
cd backend
go mod download
go run ./cmd/api
```

Terminal 2:

```sh
cd frontend
npm ci
npm run dev
```

ทั้งสองฝั่งอ่าน `.env` ที่ root อัตโนมัติ Backend รองรับการโหลดจาก working directory ของ root หรือ backend และ environment ที่ตั้งไว้แล้วมีความสำคัญสูงกว่า ส่วน Vite ใช้ `envDir` ชี้ root และอ่านเฉพาะ `FRONTEND_PORT` สำหรับพอร์ต จึงไม่ชนกับ `PORT` ของ Backend

## API

| Method | Path | Result |
| --- | --- | --- |
| GET | `/health` | `200 {"status":"ok"}` ใช้ Docker healthcheck ไม่ตรวจ DB |
| GET | `/webhook` | รับ query parameters ตอบ `200 {"status":"received"}` |
| POST | `/webhook` | รับ body ตอบ `200 {"status":"received"}` |

Webhook ตอบรับเท่านั้น ยังไม่บันทึก ประมวลผล ส่งต่อ หรือตรวจ signature POST รองรับทุก content type และ body ว่าง ขนาดสูงสุด 1 MiB (เกินตอบ `413`) Frontend ส่ง POST แบบ JSON และ GET แบบ query CORS เปิดทุก origin พร้อม preflight `OPTIONS` → `204`

## Swagger

เปิด `http://localhost:<PORT>/docs/` ที่พอร์ต Backend (ตาม `.env`) มีเอกสารและ **Try it out** สำหรับ `/health` และ `/webhook` GET/POST ส่วน OpenAPI JSON อยู่ที่ `/docs/openapi.json` เมื่อแก้ API ให้ปรับ `backend/internal/platform/apidocs/openapi.json` แล้ว rebuild Backend

## ตรวจสอบ

จาก `backend`:

```sh
go test ./...
go vet ./...
go build ./...
```

จาก `frontend`:

```sh
npm ci
npm run build
```

จาก root:

```sh
docker compose config --quiet
docker compose build
```

รายละเอียด: [Backend](backend/README.md), [Frontend](frontend/README.md), [Go Backend Guide](docs/GO_BACKEND_GUIDE.md)
