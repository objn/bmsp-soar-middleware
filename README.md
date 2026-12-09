# BMSP SOAR Middleware

ระบบรับ Webhook ด้วย Go Backend และ Vue 3 + Vite Frontend ตั้งค่า token, ปลายทาง, HTTP method และ JSON ที่ต้องการส่งต่อผ่านหน้าเว็บ พร้อม Login, User Management และ RBAC

## สิ่งที่ต้องเตรียม

- Git สำหรับดาวน์โหลดโปรเจกต์
- Docker และ Docker Compose v2 เช่น Docker Desktop
- PostgreSQL 13 ขึ้นไปที่เชื่อมต่อได้ (ทดสอบกับ PostgreSQL 16)
- พอร์ตว่างสำหรับ Backend และ Frontend ตัวอย่างในคู่มือนี้ใช้ `3443` และ `3444`

Docker Compose ของโปรเจกต์มีเฉพาะ Backend และ Frontend ต้องเตรียม PostgreSQL แยกไว้ก่อน ติดตั้งผ่าน Docker ไม่ต้องลง Go หรือ Node.js บนเครื่อง

## วิธีติดตั้ง

### 1. ดาวน์โหลดโปรเจกต์

```sh
git clone https://github.com/objn/bmsp-soar-middleware.git
cd bmsp-soar-middleware
```

โครงสร้างหลัก:

```text
bmsp-soar-middleware/
├── backend/              # Go API, init.sql และ Dockerfile
├── frontend/             # Vue, Vite, Nginx และ Dockerfile
├── docs/                 # คู่มือเพิ่มเติม
├── .env.example          # ตัวอย่างการตั้งค่า
└── docker-compose.yml    # Backend + Frontend
```

คำสั่ง Docker Compose ในคู่มือนี้ให้รันจากโฟลเดอร์หลักของโปรเจกต์

### 2. เตรียมฐานข้อมูล

ใช้ฐานข้อมูลและผู้ใช้ PostgreSQL ที่มีอยู่แล้ว หรือให้ผู้ดูแลฐานข้อมูลสร้างใหม่ ตัวอย่าง SQL ต่อไปนี้ให้รันด้วยบัญชีผู้ดูแล PostgreSQL และเปลี่ยนรหัสผ่านก่อนใช้:

```sql
CREATE ROLE bmsp_app LOGIN PASSWORD 'replace-with-your-database-password';
CREATE DATABASE bmsp_soar OWNER bmsp_app;
```

ผู้ใช้ฐานข้อมูลต้องเชื่อมต่อฐานข้อมูลได้และมีสิทธิ์สร้างตาราง/index ใน schema ที่ใช้งาน ตรวจให้เครื่องที่รัน Backend เชื่อมต่อ PostgreSQL ได้ด้วย

Backend จะรัน `backend/internal/platform/database/init.sql` ทุกครั้งก่อนเริ่ม HTTP server ภายใน transaction เพื่อสร้างตาราง/index ที่ยังไม่มี และเพิ่ม `customer_id` สำหรับระบบ Customer Management โดยย้ายข้อมูลเดิมเข้ากลุ่ม Default Customer และให้บัญชีแรกอยู่กลุ่ม BMSP Admin เพียงครั้งเดียว ไม่ต้องรัน SQL สร้างตารางเอง

### 3. สร้างและตั้งค่า .env

หากมี `.env` อยู่แล้ว ให้แก้ไฟล์เดิมและข้ามคำสั่งคัดลอก เพื่อรักษาค่าที่ใช้งานอยู่

PowerShell:

```powershell
if (!(Test-Path .env)) { Copy-Item .env.example .env }
```

Linux/macOS สำหรับติดตั้งใหม่:

```sh
cp .env.example .env
```

แก้ `.env` ที่โฟลเดอร์หลัก ตัวอย่างสำหรับเปิดเว็บบนเครื่องเดียวกับ Docker:

```env
APP_ENV=development
PORT=3443
FRONTEND_PORT=3444
DATABASE_URL=postgres://bmsp_app:replace-with-your-database-password@host.docker.internal:5432/bmsp_soar?sslmode=disable
VITE_API_BASE_URL=http://localhost:3443
FRONTEND_ORIGIN=http://localhost:3444
PREFIX_DOMAIN=
SETUP_SECRET=
```

| ตัวแปร | การใช้งาน |
| --- | --- |
| `APP_ENV` | ใช้ `development` สำหรับ HTTP บนเครื่องตัวเอง; `production` ใช้ cookie แบบ Secure และต้องเปิดเว็บ/API ผ่าน HTTPS |
| `PORT` | พอร์ต Backend ใช้ทั้ง listener และพอร์ตที่ Docker เปิดออกมา |
| `FRONTEND_PORT` | พอร์ตหน้าเว็บ ต้องไม่ซ้ำกับ Backend |
| `DATABASE_URL` | URL เชื่อมต่อ PostgreSQL เปลี่ยนบัญชี รหัสผ่าน host พอร์ต และชื่อฐานข้อมูลให้ตรงกับระบบ |
| `VITE_API_BASE_URL` | URL Backend ที่ browser เรียกได้ เช่น `http://localhost:3443` |
| `FRONTEND_ORIGIN` | Origin ของหน้าเว็บ เช่น `http://localhost:3444` ไม่มี path ใช้ตรวจคำขอ Login และ management API |
| `PREFIX_DOMAIN` | Base URL ที่แสดง/คัดลอกในหน้าสร้างหรือแก้ไข Webhook เช่น `https://example.com` หากว่างจะใช้ `VITE_API_BASE_URL` ซึ่งตัวอย่างนี้เป็น localhost |
| `SETUP_SECRET` | SECRET สำหรับเปิดหน้า Register ครั้งแรก ต้องมี 32–512 bytes ตั้งเป็นค่าสุ่มและเก็บไว้เฉพาะ backend |

ข้อควรตั้งค่าให้ตรงกับระบบ:

- ถ้า PostgreSQL อยู่บนเครื่อง host ของ Docker ให้ใช้ `host.docker.internal`; ถ้าอยู่คนละเครื่องให้ใช้ IP/hostname ของฐานข้อมูล หากรัน Go บนเครื่องโดยตรงให้ใช้ host ที่เครื่องนั้นเข้าถึงได้ เช่น `localhost`
- ถ้ารหัสผ่านฐานข้อมูลมีอักขระพิเศษ ให้ URL-encode ส่วนนั้นใน `DATABASE_URL`
- ถ้าเปิดเว็บผ่าน IP หรือโดเมนอื่น ให้เปลี่ยน `VITE_API_BASE_URL` และ `FRONTEND_ORIGIN` ให้เป็น URL ที่ browser ใช้งานจริง Frontend และ API ควรอยู่บน site เดียวกันเพื่อส่ง session cookie ได้
- หากใช้ `PREFIX_DOMAIN` โดเมนนั้นต้องส่งคำขอ `/webhook` มายัง Backend ได้ ค่านี้ใช้ประกอบ URL รับเข้าที่แสดงเท่านั้น หน้ายิงทดสอบยังใช้ `VITE_API_BASE_URL`

สร้าง SECRET แบบสุ่มด้วย PowerShell แล้วนำผลลัพธ์ไปใส่ `SETUP_SECRET`:

```powershell
$secretBytes = New-Object byte[] 32
$randomSource = [Security.Cryptography.RandomNumberGenerator]::Create()
$randomSource.GetBytes($secretBytes)
$randomSource.Dispose()
([BitConverter]::ToString($secretBytes)).Replace('-', '').ToLowerInvariant()
```

หรือใช้ OpenSSL บน Linux/macOS:

```sh
openssl rand -hex 32
```

อย่าใส่ `.env` ลง Git และอย่าเปลี่ยนชื่อ `SETUP_SECRET` ให้มี prefix `VITE_` เพราะเป็นค่าที่ต้องอยู่เฉพาะ backend

### 4. Build และเปิดระบบ

```sh
docker compose up --build -d --wait
docker compose ps
```

เมื่อทั้งสอง service เป็น `healthy` ให้เปิด:

| หน้า | URL ตามตัวอย่าง |
| --- | --- |
| เว็บ | http://localhost:3444 |
| Backend healthcheck | http://localhost:3443/health |
| ReDoc | http://localhost:3443/apidocs/ |

หากเริ่มไม่สำเร็จ ดู log:

```sh
docker compose logs --tail=100 api frontend
```

## การใช้งานเบื้องต้น

ทุกหน้ามีปุ่มไอคอนดวงจันทร์/ดวงอาทิตย์สำหรับสลับ **Dark mode / Light mode** ที่มุมขวาบน รวม Login, Verify SECRET, Register และ Modal ต่าง ๆ ค่าเริ่มต้นเป็น Dark mode สลับโหมดแล้วสีค่อย ๆ เปลี่ยนใน 0.3 วินาที โดยเคารพการตั้งค่า Reduce Motion ของเครื่อง ระบบจำโหมดใน browser และใช้ต่อเมื่อรีเฟรช/เปิดแท็บใหม่ โหมดที่เลือกไม่เปลี่ยนข้อมูลในฟอร์มหรือ JSON ที่กำลังแก้ไข

### 1. Register และ Login

เมื่อระบบยังไม่มีผู้ใช้:

1. เปิดเว็บ จะเห็นหน้า **Verify SECRET**
2. กรอกค่า `SETUP_SECRET` จาก `.env` แล้วกด **ยืนยัน SECRET**
3. เมื่อผ่านการตรวจ จะเปิดหน้า **Register**
4. กรอกชื่อ Email และ Password พร้อมยืนยัน Password รหัสผ่านต้องมีอย่างน้อย 12 ตัวอักษรและไม่เกิน 72 UTF-8 bytes
5. กด **Register** ระบบสร้างบัญชี **Admin** และเข้าสู่ระบบให้

สิทธิ์เปิด Register หลังยืนยัน SECRET มีอายุ 5 นาที หากหมดอายุให้ยืนยันใหม่ เมื่อมีผู้ใช้แล้วระบบจะแสดง **Login** และปิดการ Register สาธารณะ ผู้ใช้คนถัดไปให้สร้างผ่าน User Management

ครั้งถัดไป Login ด้วย Email/Password หากมี session cookie ที่ยังใช้ได้จะเข้า workspace ได้ทันที Session มีอายุ 7 วัน กด **ออกจากระบบ** ที่ด้านล่าง sidebar เพื่อยกเลิก session

### 2. เมนูและสิทธิ์ผู้ใช้

| เมนู | การใช้งาน |
| --- | --- |
| **Webhook Create** | สร้าง Webhook หรือแก้ไขรายการที่เลือกจากตาราง |
| **Webhook Managment** | ดูรายการ ดูรายละเอียด คัดลอก token เปิดทดสอบ แก้ไข และลบตามสิทธิ์ |
| **Webhook Tester** | เลือก GET/POST ใส่ query parameters และ body เพื่อส่งคำขอทดสอบ |
| **User Management** | สร้าง/ดู/แก้ไข/ลบผู้ใช้ และจัดการ Role ตามสิทธิ์ |

ส่วน Backend Connection แสดงเฉพาะหน้า Webhook Tester

| Role | ดู Webhook | สร้าง/แก้ไข | ลบ | ทดสอบ | User Management |
| --- | --- | --- | --- | --- | --- |
| Admin | ✓ | ✓ | ✓ | ✓ | จัดการทุกบัญชีและ Role |
| Developer | ✓ | ✓ | ✓ | ✓ | ดูบัญชีใน Customer ของตัวเอง จัดการเฉพาะบัญชีที่ไม่ใช่ Admin และเปลี่ยน Role ไม่ได้ |
| User | ✓ | ✓ | — | ✓ | — |
| Visitor | ✓ | — | — | — | — |

Developer สร้างผู้ใช้ใหม่ได้เฉพาะ Role User และแก้ไข/ลบ/reset Password ของ Admin ไม่ได้ ระบบไม่อนุญาตให้ลบบัญชีตัวเองหรือลบ/ลดสิทธิ์ Admin คนสุดท้าย

หน้า **Session Management** มีปุ่ม **แก้ไข** สำหรับ Admin, Developer และ User เพื่อแก้ metadata JSON และอายุ Session (ไม่หมดอายุ, ใช้ครั้งเดียว, หมดตามเวลา หรือจำกัดจำนวนครั้ง) โดยคง UUID, Webhook และจำนวนครั้งที่ใช้ไปแล้วไว้ จำนวนครั้งที่กำหนดคือยอดรวมตลอดอายุ Session หากกำลังส่งข้อมูลอยู่ ให้รอส่งเสร็จแล้วบันทึกอีกครั้ง ส่วน Visitor ดูข้อมูลได้อย่างเดียว API ใช้ `PATCH /api/v1/webhook-sessions/{id}` และส่งเฉพาะ `metadatas` หรือส่ง `expiration_mode` พร้อมค่าที่จำเป็นเพื่อเปลี่ยนอายุ Session

### 3. สร้าง Webhook

1. เข้า **Webhook Create** หรือกด **สร้าง Webhook** จากหน้า Webhook Managment
2. กด **สร้าง Token** ระบบแสดง token และ URL รับเข้าให้ทันที ยังไม่บันทึกรายการในฐานข้อมูล
3. กรอกชื่อและคำอธิบาย
4. หากต้องการดูข้อมูลขาเข้าก่อน ให้เลือก Method ขาเข้า **GET** หรือ **POST** แล้วกด **ทดสอบรับค่า**
5. ส่งข้อมูลเข้า URL ที่แสดง หรือกด **เปิดหน้ายิงทดสอบ** เพื่อเปิดแท็บใหม่พร้อม token/method
6. กำหนด **Destination URL**, **Method ขาออก** และรูปแบบ **Body ขาออก**
7. กด **บันทึก** ต้องมีชื่อและ Destination URL เสมอ Token หลังบันทึกเป็นค่าเดิม

จะข้ามขั้นตอนทดสอบรับค่าแล้วตั้งค่าปลายทางเพื่อบันทึกเลยก็ได้

**ทดสอบรับค่า** จะรอคำขอถัดไปตาม method ที่เลือกไม่เกิน 5 นาที รับเป็นตัวอย่างโดยไม่ส่งต่อปลายทาง หลังรับหนึ่งครั้งจะหยุดรออัตโนมัติ คำขอถัดไปใช้ config ตามปกติ หากส่ง method ไม่ตรงจะตอบ 405 และรอต่อ

### 4. กำหนด JSON ขาออก

เลือกได้สองรูปแบบ:

- **ส่ง body ที่ได้รับตามเดิม**: ส่ง payload เดิมไปปลายทาง
- **กำหนด JSON ขาออก / Map fields**: เขียน JSON template ใน editor ฝั่งขวา โดยดูตัวแปร ชนิด และค่าขาเข้าจากแถบซ้าย

ตัวอย่างข้อมูลขาเข้า:

```json
{"event":"alert","count":5,"severity":"critical"}
```

ตัวอย่าง JSON ขาออก:

```json
{
  "title": "Event {{body.event}}",
  "count": "{{body.count}}",
  "payload": "{{body}}"
}
```

`{{body.count}}` แบบเต็มค่าจะคงชนิดข้อมูลเดิม จึงได้ number `5` ส่วน `{{body}}` ใช้แทน body ทั้งหมด ชื่อ field ที่มีช่องว่าง/array มี reference ให้คัดลอกจากแถบซ้าย เช่น `{{body#/data/0/Incident ID}}`

Dropdown **Copy from** ค้นหา Webhook ที่บันทึกไว้แล้วคัดลอก JSON template มาใช้ได้ เมื่อแก้ JSON เองจะเปลี่ยนเป็น **Custom** รายการที่ส่ง body เดิมไม่มี template ให้คัดลอก

JSON ขาออกรองรับ comment แบบ JSONC โดยต้องใส่เครื่องหมายคำพูดครอบ placeholder ตามเดิม:

```jsonc
{
  // ส่ง IP ทั้งหมดเป็น array
  "blockip": "{{body.ip}}",
  /* ใส่หมายเหตุหลายบรรทัดได้ */
  "event": "{{body.event}}"
}
```

Comment มีสีแยกใน editor เก็บไว้เมื่อบันทึก/เปิดแก้ไข/Copy from และตัดออกก่อน Preview หรือส่งปลายทาง ค่าข้อความอย่าง `https://example.com` ไม่ถูกตัด รองรับเฉพาะ JSON ขาออก ส่วน trailing comma และ key ที่ไม่มีเครื่องหมายคำพูดยังใช้ไม่ได้

กด **ดูตัวอย่าง JSON ขาออก (ไม่ส่งจริง)** เพื่อตรวจผลก่อนบันทึก หากกำหนดเงื่อนไขก่อนส่งต่อ ทุกเงื่อนไขต้องตรงกันจึงส่ง หากเว้นว่างจะส่งทุก payload

### 5. ส่งข้อมูลและอ่านผลตอบกลับ

ระบบภายนอกเรียก `/webhook?token=...` ได้โดยไม่ต้อง Login ใช้ token ของ Webhook นั้น

ระบบแยกผลตอบกลับด้วย `Accept`:

- เปิดลิงก์ผ่าน Browser (`Accept` เลือก HTML) → ส่งข้อมูลก่อน แล้ว redirect `303` ไปหน้าผลลัพธ์โดยไม่ต้อง Login แสดงผลการส่งพร้อม Customer, Request ID, Decision และ IP ที่ได้รับ
- เรียกผ่าน API ด้วย `Accept: application/json`, `*/*` หรือไม่ส่ง `Accept` → ได้ JSON ตามเดิม หากเลือก HTML และ JSON เท่ากันอย่างชัดเจนจะได้ JSON

หน้าผลลัพธ์อยู่ที่ `/webhook/results/<UUID>` อ่านได้ 24 ชั่วโมง รีเฟรชได้โดยไม่ส่งซ้ำ ผลยังอยู่หลัง Backend restart ส่วนการเปิดลิงก์ `/webhook?token=...` เดิมซ้ำเป็นการส่งใหม่ หากผลไม่สำเร็จหรือยังยืนยันไม่ได้ให้ติดต่อผู้ดูแลก่อนส่งซ้ำ เมื่อ deploy ใต้ `/mid/api/` ระบบคง prefix นี้ใน redirect ให้อัตโนมัติ

Backend สร้างตาราง `bmsp_middleware_webhook_results` เพิ่มผ่าน init เดิมโดยไม่แก้ไขตารางหรือ Webhook ที่บันทึกอยู่ ดูรายละเอียดใน [Webhook Guide](docs/WEBHOOK_GUIDE.md)

ตัวอย่าง GET ด้วย PowerShell (เปลี่ยน `<TOKEN>`):

```powershell
Invoke-RestMethod -Uri 'http://localhost:3443/webhook?token=<TOKEN>&event=alert&severity=critical'
```

GET จะนำ query parameters นอกจาก `token` มาเป็น body JSON โดยค่าแต่ละ parameter เป็น string หากชื่อซ้ำจะรวมค่าเป็น array

ตัวอย่าง POST ด้วย PowerShell:

```powershell
$payload = @{ event = 'alert'; severity = 'critical'; count = 5 } | ConvertTo-Json
Invoke-RestMethod -Uri 'http://localhost:3443/webhook?token=<TOKEN>' -Method Post -ContentType 'application/json' -Body $payload
```

POST รับ payload จาก HTTP body ขนาดสูงสุด 1 MiB หากตั้ง PREFIX_DOMAIN และเชื่อมโดเมนเรียบร้อย ให้ใช้ URL รับเข้าที่คัดลอกจากหน้า Create/Edit แทน localhost ได้

| Status ในผลตอบกลับ | ความหมาย |
| --- | --- |
| `captured` | รับเป็นตัวอย่างตามการทดสอบรับค่า ไม่ส่งปลายทาง |
| `forwarded` | ส่งต่อและปลายทางตอบสำเร็จ |
| `skipped` | เงื่อนไขไม่ตรง จึงไม่ส่งต่อ |

หากต้องการรับตัวอย่างโดยไม่ส่งต่อ ให้กด **ทดสอบรับค่า** ก่อนส่งคำขอ ส่วน Preview JSON ขาออกไม่ส่ง HTTP ไปปลายทาง

### 6. แก้ไข/ลบ Webhook และ Profile

- หน้า **Webhook Managment** กด **แก้ไข** เพื่อเปิดหน้า Create พร้อมข้อมูล/token เดิม และป้าย **กำลังแก้ไข**
- กด **ดู** เพื่ออ่าน config และ sample ล่าสุดได้ทุก Role
- Admin/Developer กด **ลบ** แล้วกดปุ่มแดง **ยืนยันลบ** อีกครั้งเพื่อลบรายการ
- เข้า **User Management → สร้างผู้ใช้** เพื่อเพิ่มบัญชี กำหนด Role ได้เฉพาะ Admin
- กดชื่อผู้ใช้ด้านล่าง sidebar เพื่อเปิด **Profile** แสดง Email/Role และแก้ชื่อ/Password ของตัวเองได้ การเปลี่ยน Password ต้องกรอก Password ปัจจุบัน
- เปลี่ยน Password แล้ว session เดิมของบัญชีนั้นจะถูกยกเลิก โดย browser ปัจจุบันได้รับ session ใหม่หากเปลี่ยนของตัวเอง

## ดูแลระบบและอัปเดต

```sh
# ดูสถานะ
docker compose ps

# ดู log ต่อเนื่อง
docker compose logs -f api frontend

# Build และเปิดเวอร์ชันใหม่หลังอัปเดตโค้ด
docker compose up --build -d --wait

# หยุด service
docker compose stop

# หยุดและถอด container ของโปรเจกต์
docker compose down
```

ฐานข้อมูลอยู่ภายนอก Compose การหยุด/ถอด container ของโปรเจกต์ไม่ลบฐานข้อมูลนั้น

เปลี่ยน `VITE_API_BASE_URL` หรือ `PREFIX_DOMAIN` แล้วให้ build frontend ใหม่:

```sh
docker compose up --build -d frontend
```

เปลี่ยนค่าฝั่ง backend ใน `.env` เช่น `SETUP_SECRET`, `FRONTEND_ORIGIN` หรือ `DATABASE_URL` ให้สร้าง container ใหม่เพื่อรับค่า:

```sh
docker compose up -d --force-recreate api
```

## แก้ปัญหาเบื้องต้น

| อาการ | ตรวจสอบ |
| --- | --- |
| Backend ไม่เริ่ม / database initialization failed | DATABASE_URL, การเชื่อมต่อ DB และสิทธิ์สร้างตาราง/index ดู log ของ api |
| Register แจ้ง SETUP_SECRET ไม่ได้ตั้งค่า | กำหนดค่าสุ่ม 32–512 bytes ใน `.env` แล้ว recreate api |
| SECRET ถูกต้องแต่ Register หมดอายุ | ยืนยัน SECRET ใหม่ สิทธิ์เข้า Register มีอายุ 5 นาที |
| Login/บันทึกข้อมูลตอบ origin not permitted | ตั้ง FRONTEND_ORIGIN ให้ตรง origin ที่เปิดเว็บจริง แล้ว recreate api |
| เปลี่ยน URL ใน env แล้วหน้ายังใช้ค่าเก่า | Rebuild frontend และรีเฟรช browser |
| พอร์ตถูกใช้งาน | เปลี่ยน PORT/FRONTEND_PORT รวมถึง VITE_API_BASE_URL/FRONTEND_ORIGIN ให้ตรงกัน |
| ส่ง Webhook ตอบ 401 | ตรวจ token ที่ส่งใน query และรายการที่บันทึกไว้ |
| ส่ง Webhook ตอบ 422 | ตรวจ JSON template และ reference ว่ามี field นั้นใน body ขาเข้าจริง |
| ส่ง Webhook ตอบ 502 | ตรวจ Destination URL, method และผลตอบกลับจากระบบปลายทาง |

## Customer Management และ Raw Files

แต่ละบัญชีมี Customer หลักและกำหนด Customer ที่เข้าถึงได้เพิ่มเติมได้มากกว่า 1 กลุ่ม โดยใช้ Role เดียวกันทุกกลุ่ม ทั้ง Webhook, การทดสอบ/รับ sample, Metadata, Session, Raw Files และ User Management ตรวจขอบเขตจาก API ทุกคำขอ จึงไม่สามารถอ่านหรือแก้ข้อมูลกลุ่มที่ไม่ได้รับสิทธิ์ด้วยการส่ง ID โดยตรง

กลุ่มพิเศษ **BMSP Admin** เห็นทุก Customer ตามสิทธิ์ Role บัญชีแรกที่ Register จะได้กลุ่มนี้ สมาชิกใหม่ไม่ได้สิทธิ์กลุ่มพิเศษอัตโนมัติ เฉพาะผู้ที่อยู่ BMSP Admin และมี Role Admin จึงเพิ่ม/ย้ายสมาชิกเข้ากลุ่มพิเศษ หรือย้ายผู้ใช้ระหว่าง Customer ได้ ระบบป้องกันการลบตัวเองและการลบ/ลด Role/ย้าย Admin คนสุดท้ายออกจากกลุ่มพิเศษ

สำหรับระบบเดิม migration จะให้บัญชีแรกตาม `created_at,id` อยู่ BMSP Admin และให้บัญชีอื่นกับข้อมูลเดิมอยู่ **Default Customer** การรันซ้ำจะไม่เปลี่ยนสมาชิกที่จัดไว้แล้ว ตาราง Customer ที่ยังมีผู้ใช้หรือข้อมูลอยู่จะลบไม่ได้

หน้า Customer Management ใช้สร้าง/แก้ชื่อ/ลบกลุ่มและจัดการสมาชิก ส่วน User Management อยู่ท้ายเมนู ในฟอร์มสร้าง/แก้ไขผู้ใช้ Admin ใน BMSP Admin เลือก **Customer หลัก** และติ๊ก **Customer ที่เข้าถึงได้** ได้หลายกลุ่ม โดย Customer หลักจะรวมอยู่เสมอ บัญชีเดิมยังเข้าถึงกลุ่มเดิมได้โดยไม่ต้องตั้งใหม่ การถอนสิทธิ์มีผลกับ session เดิมในคำขอถัดไป

ผู้ใช้ที่เข้าถึงหลายกลุ่มและสมาชิก BMSP Admin มีตัวเลือก Customer ใต้โลโก้: เลือกดูรวมทุกกลุ่มที่เข้าถึงได้ หรือเลือกกลุ่มก่อนสร้างข้อมูลให้กลุ่มนั้น API ใช้ `X-Customer-ID: <uuid>` ได้เฉพาะกลุ่มที่บัญชีได้รับสิทธิ์ หากไม่ส่ง header จะอ่านรวมกลุ่มที่เข้าถึงได้และสร้างข้อมูลใน Customer หลัก สมาชิก BMSP Admin เห็นทุกกลุ่มตาม Role การเพิ่มกลุ่มปกติในรายการสิทธิ์ไม่ทำให้ผู้ใช้ได้สิทธิ์ BMSP Admin

API สร้าง/แก้ไขผู้ใช้รองรับ `customer_ids: ["<customer-uuid>", "<another-uuid>"]` เพื่อแทนรายการสิทธิ์ทั้งหมด (สูงสุด 100 กลุ่ม รวม Customer หลัก) หากไม่ส่ง field นี้จะคงสิทธิ์เพิ่มเติมเดิม หากส่ง `[]` จะเหลือเพียง Customer หลัก Admin ทั่วไปแก้ไขตัวตนหรือสิทธิ์ Role ของสมาชิกได้ต่อเมื่อเข้าถึงครบทุกกลุ่มของสมาชิกคนนั้น เพื่อป้องกันการควบคุมบัญชีที่มีสิทธิ์ข้ามกลุ่มที่ตนไม่ได้รับอนุญาต

Raw Files รองรับข้อความ UTF-8 ขนาดไม่เกิน **1 MiB ต่อไฟล์** สร้าง/อ่าน/แก้ไข/ลบจากตาราง อัปโหลดข้อความเข้าตัวแก้ไข หรือเขียนผ่าน API แต่ละไฟล์มี token สุ่มที่สร้างด้วย SHA-256 (64 ตัวอักษร hex) และชื่อไฟล์ไม่ซ้ำภายใน Customer เดียวกัน token คงเดิมเมื่อแก้เนื้อหาหรือชื่อไฟล์

หน้าเว็บไม่ต้องเลือก method: กด **เพิ่มไฟล์** เพื่อสร้างใหม่ ระบบจะสร้าง hash มาแสดงทันทีและใช้ค่าเดิมเมื่อบันทึกจริง หากชื่อซ้ำใน Customer ที่กำลังสร้าง ระบบจะเปิด modal ให้ยืนยันก่อนเขียนทับ กด **เปิด / แก้ไข** เพื่อโหลดเนื้อหาเดิม แก้ไขแล้วกด **บันทึกไฟล์** เพื่อแทนที่เนื้อหา โดย URL และ hash ที่ต้องส่งใน header `auth` อยู่ใต้ช่องชื่อไฟล์ ส่วน PATCH สำหรับเพิ่มต่อท้ายใช้ผ่าน API เท่านั้น การเขียนทับไฟล์เดิมคง hash เดิมไว้

| API | การทำงาน |
| --- | --- |
| `GET /api/v1/raw-files` | รายการไฟล์ตามสิทธิ์ Customer |
| `POST /api/v1/raw-files/token` | สร้าง hash เตรียมไว้ก่อน โดยยังไม่สร้างไฟล์ ส่งค่าที่ได้เป็น `token` ตอนสร้างไฟล์เพื่อใช้ hash เดียวกัน |
| `POST /api/v1/raw-files` | สร้างไฟล์ด้วย JSON `{ "name": "events.txt", "content": "hello" }` |
| `GET /api/v1/raw-files/{id}` | อ่านรายละเอียด เนื้อหา และ token |
| `POST` / `PUT /api/v1/raw-files/{id}` | แทนที่เนื้อหาด้วย JSON `{ "content": "new text" }` ใส่ `name` เพื่อเปลี่ยนชื่อได้ |
| `PATCH /api/v1/raw-files/{id}` | เพิ่ม `content` ต่อท้ายแบบ atomic |
| `DELETE /api/v1/raw-files/{id}` | ลบไฟล์และยกเลิกการใช้ token ของไฟล์นั้น |
| `GET /raw-files/{name}` | อ่านเนื้อหาดิบด้วย session cookie + header `auth` และสิทธิ์อ่าน Customer ของไฟล์ |
| `POST` / `PUT /raw-files/{name}` | แทนที่เนื้อหาดิบด้วย session cookie + header `auth` และสิทธิ์เขียน Customer ของไฟล์ |
| `PATCH /raw-files/{name}` | เพิ่มเนื้อหาดิบต่อท้าย โดยใช้เงื่อนไขสิทธิ์เดียวกับ POST/PUT |

ทั้งเส้นทาง `/api/v1` และ Raw Files API ภายนอกต้อง Login ก่อน แล้วส่ง session cookie ที่ยังใช้ได้ ส่วน Raw Files ภายนอกต้องแนบ **ชื่อไฟล์ตรงตัวพิมพ์เล็ก–ใหญ่และ hash ของไฟล์นั้น** ผ่าน header `auth` เพิ่มด้วย ระบบตรวจ Customer และ Role จากฐานข้อมูลทุกคำขอ ผู้ใช้ A มี hash ของ B ก็เข้าไม่ได้หากไม่มีสิทธิ์ B; Visitor อ่านได้เฉพาะ Customer ที่ได้รับสิทธิ์ แต่เขียนไม่ได้แม้ hash ถูกต้อง POST/PUT/PATCH ต้องส่ง `X-CSRF-Protection: 1` ทั้งจาก browser และโปรแกรมภายนอก โปรแกรมที่ไม่มี Origin ใช้งานได้ตามปกติ หากมี Origin ต้องเป็น origin ที่ระบบอนุญาต

การถอนสิทธิ์ Customer, เปลี่ยน Role, logout หรือ session หมดอายุมีผลกับ API ภายนอกเช่นเดียวกับ management API ค่า hash เพียงอย่างเดียวไม่ใช่สิทธิ์เข้าไฟล์อีกต่อไป PATCH ไม่เติมบรรทัดใหม่ให้อัตโนมัติ หากต้องการให้ส่ง `\n` มาในเนื้อหาเอง

```sh
curl -c bmsp-cookies.txt -H 'Content-Type: application/json' -H 'X-CSRF-Protection: 1' \
  -d '{"email":"user@example.com","password":"<password>"}' 'https://your-api/api/v1/auth/login'
curl -b bmsp-cookies.txt -H 'auth: <file-token>' 'https://your-api/raw-files/events.txt'
curl -b bmsp-cookies.txt -X PUT -H 'auth: <file-token>' -H 'X-CSRF-Protection: 1' \
  --data-binary @events.txt 'https://your-api/raw-files/events.txt'
curl -b bmsp-cookies.txt -X PATCH -H 'auth: <file-token>' -H 'X-CSRF-Protection: 1' \
  --data-binary @more-events.txt 'https://your-api/raw-files/events.txt'
```

ชื่อไฟล์ที่มีช่องว่างหรืออักขระพิเศษต้อง URL encode ข้อมูลไฟล์เก็บในฐานข้อมูล การ restart API ไม่ทำให้ไฟล์หาย การทดสอบ Webhook จาก browser ที่มี login cookie จะตรวจ Role/Customer เพิ่มจาก token ส่วนระบบภายนอกที่ไม่มี cookie ใช้ webhook token ตามเดิม

## คู่มือเพิ่มเติม

- [Login, Register, Profile และ RBAC](docs/AUTH_GUIDE.md)
- [Webhook, Mapping และ API](docs/WEBHOOK_GUIDE.md)
- [คู่มือ Go Backend](docs/GO_BACKEND_GUIDE.md)
- [Deploy ใต้ /mid/ ด้วย Nginx](docs/DEPLOY_SUBPATH.md)
