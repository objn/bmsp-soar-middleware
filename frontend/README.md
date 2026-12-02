# Frontend

Vue 3 + Vite console ธีมดำ/แดง พื้นหลังขาว รองรับมือถือ ใช้ตรวจ `/health` และส่ง webhook GET/POST ไปยัง Go Backend

## Configuration

ใช้ `.env` ร่วมกับ Backend ที่ root ของ repository ดู [.env.example](../.env.example) ค่าที่เกี่ยวกับ frontend:

```env
FRONTEND_PORT=5173
VITE_API_BASE_URL=http://localhost:8080
```

เปลี่ยน API URL ให้ตรงกับ `PORT` ของ Backend ใช้ URL ที่ browser เข้าถึงได้ ถ้า deploy แยกเครื่องใช้ hostname จริง และใช้ HTTPS เมื่อหน้าเว็บเสิร์ฟผ่าน HTTPS

Vite ใช้ `envDir` ชี้ root และใช้ `FRONTEND_PORT` สำหรับ dev/preview ส่วน Compose ส่งค่านี้ให้ Nginx เป็นตัวแปร `PORT` ภายใน container ไม่ใช้ `PORT` ของ Backend

`VITE_API_BASE_URL` ถูกฝังตอน build และมองเห็นได้จาก browser ห้ามใส่ secret ใน `VITE_` เปลี่ยน URL แล้ว restart Vite หรือ rebuild frontend image ไม่มีการส่ง database credentials ให้ frontend container/build

## Local

ต้องมี Node.js 22.12+ (แนะนำ 24) รันจาก `frontend`:

```sh
npm ci
npm run dev
```

เปิด `http://localhost:5173` ตาม `FRONTEND_PORT` และรัน Backend แยก terminal

```sh
npm run build
npm run preview
```

## Docker

รันจาก root:

```sh
docker compose up --build -d
docker compose logs -f frontend
docker compose down
```

Compose รวมสอง service Dockerfile ของ frontend อยู่ใน `frontend` build Vue ด้วย Node.js แล้วเสิร์ฟ `dist` ผ่าน Nginx พร้อม SPA fallback และ healthcheck `/` ส่วน build argument อ่าน `VITE_API_BASE_URL` จาก root `.env` map port `${FRONTEND_PORT}:${FRONTEND_PORT}`

## แก้ไขหน้าเว็บ

- `src/App.vue`: layout, ตรวจ Backend, ส่ง webhook และแสดง response
- `src/style.css`: theme และ responsive layout
- `vite.config.js`: Vue plugin, root envDir และ FRONTEND_PORT
- `nginx/default.conf.template`: Nginx listener และ SPA fallback

หน้า console ไม่เก็บ payload/response ถาวร Webhook ตอบรับเท่านั้น POST ใน console ตรวจ JSON ก่อนส่ง Backend จำกัด POST body ที่ 1 MiB
