# Deploy ที่ https://soc.bmsp.tech/mid/

Frontend ใช้ Vite `base: './'` เพื่อให้โหลด JS/CSS จาก `/mid/assets/...` โดย root `/` ยังใช้งานได้ตามเดิม แอปใช้ hash routes เช่น `/mid/#/webhooks`

## 1. ตั้ง .env บนเซิร์ฟเวอร์

```env
APP_ENV=production
PORT=3443
FRONTEND_PORT=3444
FRONTEND_ORIGIN=https://soc.bmsp.tech
VITE_API_BASE_URL=https://soc.bmsp.tech/mid/api
PREFIX_DOMAIN=https://soc.bmsp.tech/mid/api
```

ใช้ DATABASE_URL และ SETUP_SECRET เดิมของเซิร์ฟเวอร์ FRONTEND_ORIGIN เป็น origin เท่านั้น ไม่มี `/mid/` ส่วน VITE_API_BASE_URL และ PREFIX_DOMAIN มี path ได้

## 2. แก้ Nginx

นำ location blocks ใน [nginx-mid.conf](nginx-mid.conf) ไปแทน location `/mid/` และ `/mid/api/` เดิม ภายใน HTTPS `server {}` ที่มี `server_name soc.bmsp.tech` เก็บ location ของ dashboard, Auto Report และ Certbot ที่มีอยู่ไว้ตามเดิม

เพิ่ม location `/mid/apidocs` และ `/mid/apidocs/` ในไฟล์เดียวกันด้วย เพื่อส่งหน้า ReDoc, JavaScript และ OpenAPI ไป Backend `/apidocs/` โดยตรง หากมีเพียง `/mid/` เส้นทางนี้จะถูกส่งไป Frontend และ `try_files` จะตอบหน้าแอปแทนเอกสาร API

`proxy_cookie_path / /mid/api/;` ทำให้ browser ส่ง cookie ของ session และการยืนยัน SECRET ผ่าน prefix ได้ หากไม่มีบรรทัดนี้ cookie สำหรับ Register ที่มี path `/api/v1/auth` จะไม่ถูกส่งเข้า `/mid/api/api/v1/auth/setup`

## 3. Build และเปิด container ใหม่

จาก root repository บนเซิร์ฟเวอร์ที่มีโค้ดเวอร์ชันนี้:

```sh
docker compose up --build -d --wait
sudo nginx -t
sudo systemctl reload nginx
```

ถ้าใช้ Nginx ใน container ให้ใช้วิธีตรวจ config/reload ของ container นั้นแทน systemctl แล้วรีเฟรช browser ด้วย Ctrl+F5

## Path ที่ใช้งาน

| URL ภายนอก | ปลายทางใน container |
| --- | --- |
| `/mid/` | Frontend `/` |
| `/mid/assets/...` | Frontend `/assets/...` |
| `/mid/api/health` | Backend `/health` |
| `/mid/api/api/v1/auth/status` | Backend `/api/v1/auth/status` |
| `/mid/api/webhook?token=...` | Backend `/webhook?token=...` |
| `/mid/apidocs/` | Backend `/apidocs/` (URL สำหรับเปิด ReDoc) |
| `/mid/apidocs/openapi.json` | Backend `/apidocs/openapi.json` |
| `/mid/api/apidocs/` | Backend `/apidocs/` |

`/mid/api/api/v1/...` เป็น path ที่ถูกต้องกับ config นี้: `/mid/api` คือ prefix ของ proxy ส่วน `/api/v1` คือ path จริงของ Go API ไม่ต้องตัด `/api` ออกจากโค้ด frontend

## ตรวจสอบหลัง deploy

```sh
curl -I https://soc.bmsp.tech/mid/
curl https://soc.bmsp.tech/mid/api/health
curl https://soc.bmsp.tech/mid/api/api/v1/auth/status
curl -I https://soc.bmsp.tech/mid/apidocs/
curl -I https://soc.bmsp.tech/mid/apidocs/redoc.standalone.js
curl https://soc.bmsp.tech/mid/apidocs/openapi.json
```

หน้าเอกสารต้องตอบ HTML ของ ReDoc, ไฟล์ JavaScript ต้องตอบชนิด JavaScript และ `openapi.json` ต้องตอบ JSON ไม่ใช่ HTML ของหน้าแอป หากยังไม่มีเมนู Raw Files / Customer Management ให้ตรวจว่าเซิร์ฟเวอร์ได้รับ commit ใหม่และ rebuild ทั้ง `api` กับ `frontend` แล้ว การแก้ไฟล์หรือ commit บนเครื่องพัฒนาเพียงอย่างเดียวยังไม่เปลี่ยน container ที่กำลังรันบนเซิร์ฟเวอร์

เปิด DevTools → Network ตรวจว่าไฟล์ assets มาจาก `/mid/assets/` และตอบเป็น JavaScript/CSS ไม่ใช่ HTML ของ dashboard ไม่ควรมี request ไป `http://localhost:3443` หรือ HTTP IP เมื่อหน้าเว็บเปิดผ่าน HTTPS

หากเคยทดสอบ Login บนโดเมนนี้ก่อนแก้ path ให้ล้างเฉพาะ cookie `bmsp_session` และ `bmsp_register` ของแอปแล้ว Login ใหม่ เพื่อหลีกเลี่ยง cookie ชื่อเดียวกันจาก path เก่า

อ้างอิง: [Vite relative base](https://vite.dev/guide/build.html#relative-base), [Nginx proxy_cookie_path](https://nginx.org/en/docs/http/ngx_http_proxy_module.html#proxy_cookie_path)
