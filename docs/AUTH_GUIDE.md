# Login, Profile และ RBAC

หน้าเว็บต้องเข้าสู่ระบบก่อน แสดง Login หากไม่มี session ที่ใช้งานได้ หากมี cookie แล้วจะโหลดข้อมูลผู้ใช้และเข้า workspace ทันที

## เริ่มใช้งานครั้งแรก

เมื่อยังไม่มีผู้ใช้ เว็บแสดง **Verify SECRET** ก่อน โดยกรอกค่าจาก `SETUP_SECRET` ใน root `.env` (32–512 bytes) ระบบตรวจ SECRET ที่ backend เมื่อถูกต้องจึงเปิดหน้า **Register** ให้กรอกชื่อ Email และ Password อย่างน้อย 12 ตัวอักษร (ไม่เกิน 72 UTF-8 bytes) กด **Register** เพื่อสร้าง Admin และเข้าสู่ระบบ

การยืนยัน SECRET ใช้ cookie `bmsp_register` แบบ HttpOnly ที่ลงลายเซ็นและหมดอายุใน 5 นาที รีเฟรชหน้าแล้วยังเข้า Register ได้ระหว่างที่ cookie ใช้งานได้ หากหมดอายุหรือเปลี่ยน SECRET ต้องยืนยันใหม่ backend ตรวจ cookie ซ้ำก่อนสร้างบัญชี จึงเรียก `/auth/setup` ข้ามขั้นตอนไม่ได้ เมื่อมีผู้ใช้แล้ว Register จะปิด บัญชีถัดไปสร้างผ่าน User Management ไม่มีรหัสผ่านเริ่มต้นที่ฝังในโค้ด

ตั้ง `SETUP_SECRET` เฉพาะ backend ไม่ใช้ prefix VITE_ และไม่ส่งค่าไปใน frontend bundle หากไม่ตั้งค่า การยืนยันเพื่อ Register จะถูกปฏิเสธ (503) บัญชีเดิมยัง Login ได้ตามปกติ

## สิทธิ์

| ความสามารถ | Admin | Developer | User | Visitor |
| --- | --- | --- | --- | --- |
| ดู Webhook/config/sample ภายใน Customer | ✓ | ✓ | ✓ | ✓ |
| สร้าง/แก้ไข Webhook | ✓ | ✓ | ✓ | — |
| ลบ Webhook | ✓ | ✓ | — | — |
| Preview/ทดสอบ/รอรับตัวอย่าง | ✓ | ✓ | ✓ | — |
| เข้า User Management / ดูผู้ใช้ใน Customer | ✓ | ✓ | — | — |
| สร้างผู้ใช้ | ทุก Role | Role User เท่านั้น | — | — |
| แก้ไข/ลบผู้ใช้ | ✓ | เฉพาะบัญชีที่ไม่ใช่ Admin | — | — |
| กำหนด/เปลี่ยน Role | ✓ | — | — | — |
| แก้ชื่อ/Password ผ่าน Profile ตัวเอง | ✓ | ✓ | ✓ | ✓ |

Developer เปลี่ยน Role ของใครไม่ได้ รวมตัวเอง และแก้ชื่อ Email Password หรือลบบัญชี Admin ไม่ได้ Admin จัดการผู้ใช้ภายใน Customer ของตัวเองได้ กลุ่มพิเศษ BMSP Admin เห็นทุก Customer ตาม Role แต่การเพิ่ม/ย้ายสมาชิกเข้ากลุ่มพิเศษต้องใช้สมาชิก BMSP Admin ที่มี Role Admin เท่านั้น ผู้ใช้ใหม่ที่ไม่ระบุ Customer จะอยู่กลุ่มของผู้สร้าง (ถ้าผู้สร้างเป็น BMSP Admin จะใช้ Default Customer หรือขอบเขต Customer ที่เลือก) ไม่มีใครดู Password หรือ password hash ผ่าน API ได้ ระบบป้องกันการลบตัวเองและการลบ/ลดสิทธิ์/ย้าย Admin คนสุดท้ายออกจากกลุ่ม BMSP Admin ดูรายละเอียด Customer และ Raw Files ใน README

Sidebar แสดง **User Management** (`/#/users`) เฉพาะ Admin/Developer ชื่อผู้ใช้ด้านล่างเป็นปุ่มเปิด **Profile Modal** แสดง Email/Role แบบอ่านอย่างเดียวและแก้ชื่อ/Password ของตัวเอง การเปลี่ยน Password ผ่าน Profile ต้องยืนยัน Password ปัจจุบัน การแก้ Email และ Role ใช้ User Management ตามสิทธิ์

ผู้ใช้หนึ่งคนเข้าถึงได้หลาย Customer โดยมี Customer หลักหนึ่งกลุ่ม และรายการ `customer_ids` ที่รวม Customer หลัก Admin ใน BMSP Admin เป็นผู้กำหนดสิทธิ์เพิ่มเติมผ่าน checkbox ในฟอร์มผู้ใช้ สิทธิ์ Role ใช้ร่วมกันทุกกลุ่มที่ได้รับอนุญาต เมื่อเลือก Customer ใต้โลโก้ ตารางจะกรองตามกลุ่มนั้น การอ่านแบบไม่เลือกกลุ่มรวมเฉพาะกลุ่มที่ได้รับสิทธิ์ การถอนสิทธิ์มีผลกับ cookie เดิมทันทีในคำขอถัดไป ผู้จัดการที่เข้าถึงไม่ครบทุกกลุ่มของสมาชิกจะดูสมาชิกในกลุ่มที่แชร์กันได้ แต่แก้ไขหรือลบบัญชีนั้นไม่ได้

Raw Files API ภายนอก `/raw-files/{name}` ใช้ login session เดียวกันพร้อม header `auth` ที่เป็น hash ของไฟล์ และตรวจสิทธิ์ Customer/Role ทุกครั้ง GET ใช้สิทธิ์อ่าน ส่วน POST/PUT/PATCH ใช้สิทธิ์เขียนและ `X-CSRF-Protection: 1` Visitor จึงเขียนไม่ได้แม้ทราบ hash ผู้ใช้ที่ไม่มีสิทธิ์ Customer ของไฟล์จะได้ 403 แม้ hash ถูกต้อง ไม่มี/หมด session ได้ 401 โปรแกรมภายนอก Login แล้วเก็บ cookie จาก Set-Cookie เพื่อส่งพร้อม hash ได้ โดยไม่ต้องให้ JavaScript อ่าน HttpOnly cookie

Visitor มีปุ่มดูรายละเอียดในตาราง Webhook เพื่ออ่าน config และ sample ล่าสุด ไม่มีปุ่มสร้าง แก้ไข ลบ หรือทดสอบ สิทธิ์ถูกตรวจที่ backend ทุก request ไม่ได้อาศัยแค่ซ่อนปุ่ม

## Cookie/session

ใช้ opaque session cookie ชื่อ `bmsp_session` อายุ 7 วันแบบ HttpOnly และ SameSite=Lax เก็บเฉพาะ SHA-256 ของ session token ในฐานข้อมูล ไม่เก็บ token ใน localStorage และไม่ต้องตั้ง JWT secret เมื่อ APP_ENV=production cookie จะเป็น Secure ให้ใช้งานผ่าน HTTPS

Role อ่านจากตารางผู้ใช้ทุก request จึงมีผลกับ session เดิมทันที Logout เพิกถอน session ปัจจุบัน การเปลี่ยน Password เพิกถอน session ของบัญชีนั้นทั้งหมด ถ้าเปลี่ยน Password ของตัวเองจะออก cookie ใหม่ให้ browser ปัจจุบัน ส่วน Admin/Developer reset Password ของผู้อื่นจะทำให้ผู้นั้นต้อง Login ใหม่

## Origin และ CORS

กำหนด `FRONTEND_ORIGIN` เป็น origin ของเว็บ เช่น `http://localhost:3444` (ไม่มี path) หากไม่กำหนด backend ใช้ `http://localhost:<FRONTEND_PORT>` โดย fallback port 3444 รันจาก Docker ใช้ FRONTEND_PORT ใน root `.env` ถ้าเปิดเว็บผ่าน IP/โดเมนอื่นต้องตั้ง FRONTEND_ORIGIN ให้ตรง

Frontend ส่ง `credentials: include` และ header `X-CSRF-Protection: 1` สำหรับการแก้ไขข้อมูล API บัญชีและ management อนุญาต Origin ของ frontend ที่กำหนดหรือ origin ของ backend เอง คำขอจากโปรแกรมที่ไม่มี Origin ยังต้องใช้ cookie และ header ตามปกติ CORS รองรับ credentials ด้วยการสะท้อน Origin เอกสาร API อยู่ที่ ReDoc `/apidocs/` สำหรับอ่าน schema และตัวอย่าง ส่วนการทดลองส่งคำขอใช้ Webhook Tester, curl หรือ API client และส่ง CSRF header เองเมื่อแก้ไขข้อมูล

Frontend และ API ควรอยู่บน site เดียวกัน (เช่น hostname เดียวกันต่าง port) เพื่อให้ SameSite=Lax ส่ง cookie ได้ ทั้งสองฝั่งใช้ HTTPS ใน production

## API

| Method | Path | สิทธิ์ |
| --- | --- | --- |
| GET | `/api/v1/auth/status` | สาธารณะ; แจ้ง setup_required |
| POST | `/api/v1/auth/setup/verify` | ตรวจ `{"secret":"..."}` และออก cookie สำหรับ Register อายุ 5 นาที |
| POST | `/api/v1/auth/setup` | ต้องมี cookie จาก SECRET ที่ตรวจผ่านและยังไม่มีผู้ใช้ |
| POST | `/api/v1/auth/login` | Email/Password; คืนข้อมูลผู้ใช้และ cookie |
| GET | `/api/v1/auth/me` | ผู้ใช้ที่ Login; คืนข้อมูลตัวเอง |
| PATCH | `/api/v1/auth/profile` | ผู้ใช้ที่ Login; เปลี่ยนชื่อ/Password ของตัวเอง |
| POST | `/api/v1/auth/logout` | ผู้ใช้ที่ Login; เพิกถอน cookie ปัจจุบัน |
| GET/POST | `/api/v1/users` | Admin/Developer ตามข้อจำกัดข้างต้น |
| PATCH/DELETE | `/api/v1/users/{id}` | Admin/Developer ตามข้อจำกัดข้างต้น |

ตัวอย่าง Login ด้วย client ที่เก็บ cookie (เปลี่ยนค่า Email/Password เป็นบัญชีของคุณ):

```sh
curl -c cookies.txt -X POST http://localhost:3443/api/v1/auth/login \
  -H 'Content-Type: application/json' -H 'X-CSRF-Protection: 1' \
  -d '{"email":"you@example.com","password":"your-password"}'
curl -b cookies.txt http://localhost:3443/api/v1/auth/me
```

Login/setup จำกัด 10 attempts ต่อ IP ต่อหนึ่งนาที ตอบ 429 พร้อม Retry-After เมื่อเกิน Error หลัก: 401 ไม่มี/หมด session หรือ Login ไม่ผ่าน, 403 ไม่มีสิทธิ์/Origin/CSRF, 409 Email ซ้ำหรือข้อจำกัด Admin คนสุดท้าย

`/health`, `/apidocs/` และ `/webhook?token=...` ยังเป็น public ระบบภายนอกส่ง webhook ผ่าน token เดิมได้ ไม่ต้อง Login Token ของ webhook เป็นสิทธิ์รับ/ส่งข้อมูลของ integration ซึ่งแยกจาก Role ของบัญชีบนเว็บ การซ่อนปุ่มทดสอบของ Visitor ไม่ได้ยกเลิก token สำหรับระบบภายนอก

## Database และการตรวจสอบ

ใช้ init.sql ไฟล์เดียว เพิ่มตาราง UUID `bmsp_middleware_users` และ `bmsp_middleware_sessions` ผ่าน CREATE TABLE IF NOT EXISTS ไม่แก้ไขหรือลบ Webhook เดิม Password เก็บเป็น bcrypt hash

ทดสอบ integration บนฐานข้อมูลแยกด้วย `DATABASE_TEST_URL` แล้วรัน `go test ./...` จาก backend ครอบคลุม RBAC, Developer/Admin restrictions, Profile, Password/session revocation, CSRF และการสร้าง Admin คนแรกพร้อมกัน Frontend ใช้ `npm test` และ `npm run build`
