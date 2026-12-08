# Webhook Guide

## Key เลือก route

Key ใหม่เป็น hex สุ่ม 32 ตัวอักษร ใช้ `/webhook?token=<KEY>` เพื่อเลือกว่าให้ทำงานตาม config ไหน ดูและคัดลอกซ้ำได้จากเว็บ เก็บค่าตรง ๆ ไม่ใช่ระบบ authentication และไม่ต้องตั้ง encryption key

ค่าที่เก็บไว้เดิมใช้เป็น token ได้โดยตรงและแสดงทันที ไม่ต้องยิง webhook หรือกรอกซ้ำ ระบบยังรองรับลิงก์เดิมของผู้ส่งเพื่อให้ใช้งานต่อได้

## เตรียม token และทดสอบรับค่าก่อนบันทึก

Frontend สร้าง token 32 ตัวและ URL เมื่อกดสร้าง Token กดทดสอบรับค่าเพื่อ POST /api/v1/webhook-capture?token=... พร้อม query method=GET หรือ method=POST แล้วรอคำขอ method นั้นที่ /webhook?token=... ผล body แสดงเป็น JSON สำหรับ map ได้ก่อนบันทึก ไม่มีการสร้าง route หรือส่งต่อระหว่างทดสอบนี้

ฟอร์มปลายทางแสดงตลอด และปุ่มบันทึกต้องตรวจชื่อกับ Destination URL เสมอ จะข้ามการทดสอบรับค่าแล้วบันทึกเลยได้

## รับข้อมูล

### หน้าผลลัพธ์สำหรับลูกค้า

ใช้ลิงก์รับ Webhook เดิมได้ ระบบเลือกการตอบกลับจาก `Accept` โดยไม่ใช้ User-Agent:

- `text/html` ที่มีความสำคัญสูงกว่า JSON (เช่นเปิดลิงก์ใน Browser) ประมวลผลคำขอก่อน แล้วตอบ `303 See Other` ไปหน้า `/webhook/results/<UUID>` ที่เปิดได้โดยไม่ต้อง Login
- `application/json`, `*/*` หรือไม่มี `Accept` ยังตอบ JSON เดิม หากระบุ HTML และ JSON ด้วยความสำคัญเท่ากันอย่างชัดเจนจะเลือก JSON
- หน้าแสดงผลแยกสถานะ `forwarded`, `captured`, `skipped`, `failed` และ `pending` โดย `pending` หมายถึงยังยืนยันผลไม่ได้

หน้าแสดง Customer, Request ID, Decision, IP จากข้อมูลขาเข้า และเวลารับคำขอ ไม่แสดง token หรือการตั้งค่าปลายทาง รายการ IP แสดงสูงสุด 100 รายการพร้อมจำนวนที่เหลือ ข้อมูลข้อความที่แสดงจำกัดความยาว

หน้าผลลัพธ์อ่านได้ 24 ชั่วโมง เก็บในฐานข้อมูลจึงยังเปิดได้หลัง Backend restart การรีเฟรช/เปิดหน้าผลลัพธ์ซ้ำไม่ส่ง Webhook ซ้ำ แต่การเปิด **ลิงก์รับ Webhook เดิม** อีกครั้งจะเป็นคำขอใหม่และอาจส่งซ้ำได้ หากส่งไม่สำเร็จหรือยังยืนยันผลไม่ได้ ให้ติดต่อผู้ดูแลก่อนส่งคำขอเดิมอีกครั้ง

เมื่ออยู่หลัง reverse proxy เช่น `/mid/api/` ค่า `Location` ใช้ relative URL จึงพาไป `/mid/api/webhook/results/<UUID>` ผ่าน location เดิมได้ ไม่ต้องเพิ่ม Nginx location หน้าเว็บนี้มีธีมมืดเป็นค่าเริ่มต้นและปุ่มสลับธีม

หาก token/ข้อมูลไม่ถูกต้อง หรือฐานข้อมูลไม่พร้อมก่อนเริ่มประมวลผล Browser จะเห็นหน้าแจ้งข้อผิดพลาดโดยตรงและยังไม่มีการส่งต่อ หากบันทึกผลหลังประมวลผลไม่ได้ หน้าผลลัพธ์จะคงสถานะ `pending` แทนการแจ้งว่าสำเร็จ

### Payload ขาเข้า

```http
GET /webhook?token=<KEY>&event=alert&severity=critical
```

GET แปลง query ที่ไม่ใช่ token เป็น JSON ค่าเดี่ยวเป็น string ค่าซ้ำเป็น array ตำแหน่ง token ใน query ไม่สำคัญ

```sh
curl -X POST 'http://localhost:8080/webhook?token=<KEY>' \
  -H 'Content-Type: application/json' \
  -d '{"event":"alert","data":[{"Incident ID":"123"}]}'
```

POST ใช้ HTTP body และ Content-Type เดิม รับได้ทุก content type รวม body ว่าง ขนาดสูงสุด 1 MiB รายการที่บันทึกแล้วเก็บ sample ล่าสุดต่อ key ไม่เก็บ history ส่วนการทดสอบก่อนบันทึกพัก sample ใน memory แล้วเก็บต่อเมื่อบันทึก route

- `captured`: รับคำขอถัดไปเป็นตัวอย่างตามปุ่มทดสอบรับค่า ไม่ติดต่อปลายทาง
- `forwarded`: ส่งต่อและปลายทางตอบ 2xx
- `skipped`: เงื่อนไขไม่ตรง ไม่ส่งต่อ

## Map และ Preview

JSON editor ขาออกรองรับ `// comment` และ `/* comment */` แบบ JSONC แยกสี comment และตรวจ syntax โดยไม่ลบ `//` หรือ `/*...*/` ที่อยู่ใน string เช่น URL Comment เก็บกลับมาเมื่อเปิดแก้ไขและ Copy from แต่ไม่อยู่ใน Preview/payload ที่ส่งจริง ยังต้องใช้ double quotes และห้าม trailing comma

API รับ `body_template_source` เป็น string (ไม่เกิน 32 KiB UTF-8) เมื่อ body_mode=template หากส่ง field นี้ backend จะ parse JSONC เป็น body_template ที่ใช้จริงและตรวจ rules ตามปกติ JSON ที่ได้หลังตัด comment/whitespace ใช้ขนาดไม่เกิน 8 KiB ตามเดิม HTTP request ที่ห่อ field นี้ยังเป็น JSON มาตรฐาน

URL รับเข้าที่แสดงและคัดลอกในหน้าสร้าง/แก้ไขประกอบจาก root `.env` ค่า PREFIX_DOMAIN + `/webhook?token=...` หากไม่ได้ตั้งค่าใช้ VITE_API_BASE_URL ส่วน API จัดการและหน้ายิงทดสอบยังใช้ VITE_API_BASE_URL ตามเดิม

หน้าเว็บแบ่งเป็น Webhook Create (`/#/create`) สำหรับสร้าง/แก้ไข, Webhook Managment (`/#/webhooks`) สำหรับตาราง CRUD และ Webhook Tester (`/#/test`) สำหรับยิงทดสอบ ปุ่มสร้างในตารางเปิดฟอร์มใหม่ ปุ่มแก้ไขเปิดฟอร์ม Create พร้อม config/token เดิมและสถานะกำลังแก้ไข บันทึกด้วย PATCH ตาม ID เดิม รายการไม่ได้อยู่ใน sidebar

หน้าแก้ไข key แสดง body ล่าสุด กดรอรับตัวอย่างเพื่อรอคำขอใหม่ หรือวาง sample เองได้

เขียนโครง JSON ขาออก เช่น:

```json
{"title":"Customer email","data":[{"Incident ID":""}]}
```

แถบซ้ายของ editor แสดงตัวแปรพร้อมชนิดและค่าตามลำดับ JSON เช่น `body.event`, `body.data.0.id` หรือ `body#/data/0/Incident ID` สำหรับชื่อมีช่องว่าง คลิก reference เพื่อคัดลอก placeholder แล้วเขียนลงใน JSON ขาออกฝั่งขวาเอง ไม่มีตัวเลือกจับคู่ field แบบเดิม:

```json
{"title":"Customer email","data":[{"Incident ID":"{{body#/data/0/Incident ID}}"}]}
```

Editor แยกสี syntax JSON และ placeholder `{{body...}}` พร้อมเลขบรรทัดและตรวจ syntax กด Preview เพื่อดูค่าที่ได้จริง ใช้ config ที่ยังไม่บันทึกได้และไม่ส่ง HTTP ออก เมื่อถูกต้องแล้วกดบันทึก

Dropdown **Copy from** ที่หัว JSON ขาออกมีช่องค้นหา Webhook ที่บันทึกไว้ เลือกแล้วแทน JSON ขาออกด้วย template ของรายการนั้นและแสดงชื่อที่เลือก หากแก้ JSON ใน editor เองจะแสดง **Custom** การคัดลอกไม่เปลี่ยน token หรือ config ปลายทาง และไม่แก้ไข Webhook ต้นฉบับ รายการที่ใช้ original body ไม่มี JSON template จึงเลือกคัดลอกไม่ได้

รองรับ reference แบบเดิม `{{body.event}}` และ JSON pointer `{{body#/path}}` สำหรับชื่อมีช่องว่าง/array ใช้ `~1` แทน slash และ `~0` แทน tilde ตัวช่วยในเว็บจัดการให้ ค่า placeholder เดี่ยวคงชนิดข้อมูลเดิม ถ้าผสมในข้อความใช้ได้เฉพาะ scalar Field ที่ไม่มีตอบ 422 โดยไม่ส่งต่อ

## ปลายทางและ rules

กำหนด description, destination_url (ต้องมีตอนบันทึก), destination_method (GET/POST/PUT/PATCH/DELETE), body_mode (original/template), body_template และ conditions แบบ AND

เงื่อนไขใช้ `{"field":"severity","equals":"critical"}` หลายข้อได้สูงสุด 20 ข้อ เทียบชนิด JSON ด้วย GET query เป็น string ดังนั้น `5` ใน query ตรงกับ equals string "5" ไม่ใช่ number 5

ปลายทาง GET แปลง payload JSON object เป็น query ไม่ส่ง HTTP body ส่วน method อื่นส่งใน body รอปลายทางสูงสุด 8 วินาที ไม่ follow redirect ไม่มี retry/queue

## Database / startup

Backend เรียก `backend/internal/platform/database/init.sql` ไฟล์เดียวทุกครั้งก่อนเปิด HTTP server ภายใน transaction พร้อม advisory lock ใช้ CREATE TABLE/INDEX IF NOT EXISTS รองรับฐานข้อมูลว่างตั้งแต่ครั้งแรก ไม่ ALTER ตารางหรือแก้ไขข้อมูลเดิม

Webhook `id` และ sample `endpoint_id` เป็น UUID v4 ใหม่สร้างด้วย gen_random_uuid() API คืน id เป็น string รูปแบบ UUID และ `{id}` ใน API ต้องเป็น UUID ฐานข้อมูลที่ใช้อยู่ย้ายเป็น UUID แล้ว init ไม่แปลง schema รุ่นเก่า รันซ้ำคง UUID/token/config/sample เดิม หาก init ผิดพลาดจะ rollback ทั้งหมด

ตารางที่ใช้:

- `bmsp_middleware_webhook_endpoints`: key และ config
- `bmsp_middleware_webhook_samples`: sample ล่าสุดต่อ key ลบตามเมื่อ key ถูกลบ
- `bmsp_middleware_webhook_templates`: ต้นฉบับ JSONC พร้อม comment/format อ้างอิง endpoint UUID และลบตามเมื่อผู้ใช้ลบ Webhook สร้างด้วย init.sql โดยไม่ ALTER ตารางเดิม
- `bmsp_middleware_webhook_results`: ผลคำขอสำหรับ Browser ใช้ UUID สุ่ม เก็บเฉพาะสถานะและรายละเอียดที่แสดง อ่านได้ 24 ชั่วโมง เก็บโดยไม่ผูกกับบัญชี Login และทยอยลบผลหมดอายุเมื่อมีคำขอ HTML ใหม่ สร้างด้วย init.sql โดยไม่แก้ตารางเดิม
- `bmsp_middleware_users` และ `bmsp_middleware_sessions`: บัญชีและ session สำหรับ Login/RBAC

Database ตาม DATABASE_URL ต้องมีอยู่และให้สิทธิ์ CREATE/ALTER ไม่สร้าง database container เพิ่ม คำสั่ง init ด้วยตนเองยังใช้ `go run ./cmd/migrate` จาก backend ได้

## API

Management API ต้องใช้ session cookie ตาม [Login/RBAC Guide](AUTH_GUIDE.md) ทุก Role อ่าน config/sample ได้ Admin/Developer/User สร้าง แก้ไข และทดสอบได้ เฉพาะ Admin/Developer ลบได้ ส่วน `/webhook?token=...` รับข้อมูลจากระบบภายนอกด้วย token เดิมโดยไม่ต้อง Login

| Method | Path | ใช้ทำอะไร |
| --- | --- | --- |
| GET/POST | `/api/v1/webhook-endpoints` | รายการ/สร้าง key |
| PATCH/DELETE | `/api/v1/webhook-endpoints/{id}` | บันทึก config/ลบ key |
| GET | `/api/v1/webhook-endpoints/{id}/sample` | sample ล่าสุด (404 ถ้ายังไม่มี) |
| POST | `/api/v1/webhook-endpoints/{id}/preview` | preview body/URL โดยไม่ส่งจริง |

Preview รับ sample_body string, content_type และ fields ของ config ขาออก Returns status ready/skipped, method, url, body และ content_type

ReDoc `/apidocs/` แสดง request/response ทั้งหมด Error หลัก: 400 input ไม่ถูกต้อง, 401 ไม่พบ key, 413 body เกิน 1 MiB, 422 map ไม่สำเร็จ, 502 ปลายทางล้มเหลว, 503 DB ใช้งานไม่ได้ระหว่างรัน

## Receive-test API

POST /api/v1/webhook-capture?token=... เริ่มรอได้ก่อนบันทึก, GET path เดียวกันอ่าน listening/sample, DELETE หยุดรอ Session อยู่ใน memory สูงสุด 5 นาที รองรับพร้อมกัน 16 token เก็บคำขอถัดไปหนึ่งครั้งและไม่ส่งต่อ คำขอหลังจากนั้นใช้ config ปกติ หากยังไม่ได้บันทึกจะไม่พบ route

POST /api/v1/webhook-preview ใช้ preview ขาออกก่อนบันทึกได้ ไม่ต้องมี endpoint ID และไม่ส่ง HTTP ไปปลายทาง

UI เรียงสร้าง Token → ตั้งชื่อ → method/ทดสอบรับค่า → ปลายทาง/method/body → บันทึก API รับค่า method ไม่ตรงกับ session ที่กำลังรอจะตอบ 405 โดยไม่ forward และไม่หยุด listener

สร้าง Token แล้วหน้าไม่เลื่อนหรือ focus ช่องถัดไปอัตโนมัติ ปุ่มเปิดหน้ายิงทดสอบเปิดแท็บใหม่พร้อม token/method และหน้าตั้งค่าเดิมรอรับค่าต่อ ปุ่มลบกดครั้งแรกเปลี่ยนเป็นปุ่มแดงยืนยันลบขนาดเดิม กดอีกครั้งจึงลบจริง
# Webhook Session และ Metadata

แม่แบบ metadata เป็นรายการกลาง เลือกจากหน้าตั้งค่า Webhook ว่า Webhook นี้ใช้แม่แบบใด Session Management แสดงเฉพาะ Session จริง ส่วน Tester ใช้แม่แบบของ Webhook เป็นค่าเริ่มต้นและค้นหาแม่แบบอื่นเพื่อทดสอบได้

Session สำหรับ webhook แยกจาก session ที่ใช้ Login แต่ละ UUID เก็บ metadata จริงและอ้างอิง token แบบ soft relation (SHA-256 ของตัวอ้างอิง token ที่เก็บไว้ ซึ่งคงที่แม้ระบบจำค่า token รุ่นเก่าเพิ่มเติม) ไม่มี database FK หรือ cascade แม่แบบเป็นเพียงตัวอย่าง ไม่บังคับโครงสร้างของข้อมูลจริง และไม่เติมค่าให้ webhook อัตโนมัติ

## ลงทะเบียนจากระบบภายนอก

เรียก `POST /webhook/sessions?token=<TOKEN>` ด้วย `Content-Type: application/json` โดย token ต้องเป็น webhook ที่บันทึกแล้ว ไม่ต้อง Login:

```json
{"metadatas":{"customer":"Acme","ticket_id":123,"tags":["production"]}}
```

ระบบตอบ `201` พร้อม `session` UUID, `token_key`, `metadatas` และ `created_at` เก็บ UUID ไปใช้ตามอายุและจำนวนครั้งที่กำหนดได้ หากไม่กำหนดจะไม่มีหมดอายุ metadata ต้องเป็น JSON object ไม่เกิน 64 KiB รองรับ nested object และ array

จากนั้นส่ง `GET /webhook?token=<TOKEN>&session=<UUID>&event=alert` หรือ `POST /webhook?token=<TOKEN>&session=<UUID>` พร้อม Body ปกติ สามารถไม่ใส่ `session` ได้ สำหรับ GET ระบบไม่นำ `token` และ `session` ไปปะปนกับ Body ส่วน POST ไม่เปลี่ยน Body ที่รับมา

ส่ง session ว่าง/ผิดรูปแบบ/ซ้ำตอบ `400`; UUID ที่ไม่พบ ถูกลบ หรือเป็นของ token อื่นตอบ `404` โดยไม่ส่งต่อ Token ผิดตอบ `401` การเปลี่ยน token ไม่ย้าย session เก่าไป token ใหม่ ส่วนแม่แบบที่ Webhook เลือกไว้ยังคงเดิม

## ใช้กับ JSON ขาออก

```json
{
  "event": "{{body.event}}",
  "customer": "{{metadatas.customer}}",
  "ticket": "{{metadatas.ticket_id}}",
  "metadata": "{{metadatas}}",
  "message": "Customer {{metadatas.customer}}"
}
```

Placeholder ทั้งค่าคงชนิดข้อมูลเดิม รองรับ JSON Pointer เช่น `{{metadatas#/a~1b/field with space}}` ถ้าไม่ส่ง session จะมี `metadatas` เป็น `{}` field metadata ที่ไม่มีเป็น `null` เมื่อแทนทั้งค่า หรือข้อความว่างเมื่อแทรกใน string ส่วน field `body` ที่ขาดยังตอบ `422` ตามเดิม โหมดส่ง Body เดิมไม่เติม metadata เข้า Body; เงื่อนไขก่อนส่งต่อยังตรวจ Body เดิม

## ใช้ผ่านหน้าเว็บ

- **Metadata Templates** (`#/metadata-templates`) เป็นหน้าสร้าง/ค้นหาตามชื่อ/แก้ไข/ลบแม่แบบกลาง ใช้ร่วมกันได้หลาย Webhook ลบแม่แบบแล้ว session จริงยังใช้ได้
- **Session Management** (`#/sessions`) เป็นตาราง session ที่ Register แล้ว ค้นหาได้จาก token/ชื่อ Webhook และ UUID ดู metadata คัดลอก UUID หรือลบโดยยืนยันครั้งที่สอง ไม่มีการสร้าง session ลอยจากหน้านี้
- **Webhook Tester** เลือกไม่ใช้ session, ค้นหา Session ที่ Register แล้วด้วย token/UUID หรือเลือก Metadata Template โดยพิมพ์ค้นหาจากชื่อเพื่อ Register session ใหม่ ข้อมูลเริ่มต้นใช้แม่แบบของ Webhook ได้ เมื่อเลือก Session เดิม Tester จะตั้ง token เจ้าของให้อัตโนมัติและตรวจความสัมพันธ์กับ API อีกครั้งก่อนส่ง แล้วใช้ UUID นั้นยิงทดสอบ กดสร้างใหม่เมื่ออยากเปลี่ยน metadata จริง
- หาก token ยังไม่บันทึก ให้เปิด **ทดสอบรับค่า** ก่อน ผู้ Login ที่มีสิทธิ์ `test` ลงทะเบียนผ่าน `POST /api/v1/webhook-sessions` ด้วย `{"token":"...","metadatas":{}}` ได้เฉพาะ draft ที่กำลังรอรับค่า Public API ไม่รับ draft
- หน้าตั้งค่า JSON ขาออกแสดง `body` และ `metadatas` ในตัวแปรขาเข้า คัดลอก reference ได้ ส่วน **Attach metadata** อยู่ใต้ Body ขาออก มีแท็บ **Metadata** สำหรับเลือก template และแท็บ **Session** สำหรับเลือกชื่อ Webhook/token ก่อน แล้วเลือก Session ที่ Register กับ token นั้น ข้อมูลที่เลือกใช้เป็นตัวอย่างในตัวแปรและ Preview เท่านั้น ไม่หักจำนวนครั้งและไม่เปลี่ยน metadata จริงของ Session ส่วน snapshot ที่รับล่าสุดยังดูย้อนหลังได้
- Sample เก็บ Body พร้อม UUID และ metadata snapshot ใน transaction เดียว คำขอถัดไปที่ไม่มี session จะล้าง context เก่า การลบ session ไม่ลบ snapshot ที่รับไว้แล้ว

## Management API และสิทธิ์

| API | สิทธิ์ |
| --- | --- |
| `GET /api/v1/session-templates` | read |
| `POST /api/v1/session-templates` | write |
| `PATCH /api/v1/session-templates/{id}` | write |
| `DELETE /api/v1/session-templates/{id}` | delete |
| `GET /api/v1/webhook-sessions?token=...` | read |
| `GET /api/v1/webhook-sessions/{id}` | read |
| `POST /api/v1/webhook-sessions` | test |
| `DELETE /api/v1/webhook-sessions/{id}` | delete |

สร้าง/แก้แม่แบบส่ง `{"name":"Customer context","metadatas":{}}` โดยไม่ส่ง token; เมื่อสร้าง/แก้ Webhook ส่ง `metadata_template_id` เป็น UUID ของแม่แบบ หรือ `""` เพื่อไม่ใช้แม่แบบ การ PATCH ที่ไม่ส่ง field นี้จะคงค่าเดิมไว้ ใช้ Login cookie และ CSRF/origin protection เดิม รายการแม่แบบแสดงทั้งหมด ส่วน session จริงยังมีตัวกรอง token ใน API ได้ การลบ webhook ไม่ลบแม่แบบหรือ session ตามไปด้วย Backend เพิ่มตารางที่ขาดผ่าน initialization เดิมเมื่อเริ่มระบบ ไม่ต้องแก้ข้อมูลเก่า

แม่แบบเดิมทั้งหมดคงอยู่เป็นรายการกลางหลังอัปเกรด แต่ยังไม่มีแม่แบบที่เลือกให้ Webhook โดยอัตโนมัติ ให้เข้าไปเลือกและบันทึกจากหน้าตั้งค่า Webhook ก่อนใช้งาน แม้สอง Webhook ใช้แม่แบบเดียวกัน UUID ที่ register กับ token หนึ่งจะใช้กับอีก token ไม่ได้ และข้อมูลจริงไม่ถูกเติมจากแม่แบบ

การ Register session ทั้งจากหน้าเว็บและ API ต้องระบุ token เสมอ; token ว่างหรือไม่ถูกต้องจะไม่สร้าง UUID ส่วนการทดสอบก่อนบันทึก Webhook ใช้ได้เฉพาะ token ที่เปิดรอรับค่าอยู่และมีสิทธิ์ทดสอบตามเดิม

## Session Register และอายุ Session

Webhook Tester มีสองแท็บ: **Webhook** ใช้ทดสอบการรับและส่งต่อแบบเดิม ส่วน **Session Register** ทดสอบ POST JSON ไปที่ `/webhook/sessions?token=...` และแสดง UUID ที่ลงทะเบียนสำเร็จ สามารถกดนำ UUID ไปใช้ในแท็บ Webhook ได้ การ Register ต้องมี token ของ Webhook ที่บันทึกแล้ว และไม่ส่งข้อมูลไปยัง destination

กำหนด policy ร่วมกับ `metadatas` ได้ทั้ง public Register API และ protected API สำหรับผู้มีสิทธิ์ทดสอบ:

| expiration_mode | ความหมาย | field เพิ่มเติม |
| --- | --- | --- |
| `unlimited` | ไม่มีหมดอายุ (ค่าเริ่มต้น) | ไม่มี |
| `single_use` | ส่งต่อสำเร็จได้ครั้งเดียว | ไม่มี |
| `expires_at` | หมดตามเวลา | `expires_at` เป็น RFC3339 ในอนาคต |
| `max_uses` | หมดตามจำนวนครั้งที่ส่งต่อสำเร็จ | `max_uses` จำนวนเต็ม 1–1,000,000,000 |

ตัวอย่าง JSON สำหรับส่งต่อสำเร็จได้ 3 ครั้ง:

```json
{"metadatas":{"customer":"Acme"},"expiration_mode":"max_uses","max_uses":3}
```

ตัวนับ `use_count` เพิ่มเฉพาะเมื่อ destination ตอบ **HTTP 2xx** เท่านั้น การส่งล้มเหลว เงื่อนไขไม่ตรง การรับเป็นตัวอย่าง Capture และการ Preview/อ่านข้อมูลไม่หักจำนวนครั้ง ระบบจองสิทธิ์ชั่วคราวเพื่อป้องกันการส่งพร้อมกันเกินจำนวน หากสิทธิ์ที่เหลือถูกจองอยู่จะตอบ `409` และให้ลองใหม่หลังคำขอก่อนหน้าจบ การจองที่ค้างจาก process ล้มเหลวจะกู้คืนได้หลัง 1 นาที

Session ที่หมดอายุหรือใช้ครบแล้วตอบ `410` โดยไม่ส่งต่อ แต่ยังดูและลบได้ใน Session Management ซึ่งแสดง `expiration_mode`, `expires_at`, `max_uses`, `use_count` และ `status` (active/expired/exhausted) ตัวเลือก Session ใน Tester ปิดการเลือก UUID ที่หมดอายุหรือใช้ครบแล้ว

อัปเกรดโดยเพิ่มตาราง policy และ reservation ผ่าน initialization เดิม ไม่เปลี่ยนวันหมดอายุหรือจำนวนครั้งของ session เก่า: รายการเดิมคงเป็น unlimited และไม่ถูกลบอัตโนมัติ การนับส่งต่อสำเร็จยังตรวจ token เจ้าของทุกครั้งและใช้ข้าม token ไม่ได้

## Rule Builder

ตั้ง Rule ใต้ Attach metadata และเหนือ JSON ขาออก โดยเลือกตัวแปรจากฝั่งซ้าย แล้วประกอบเงื่อนไขฝั่งขวาได้โดยไม่ต้องเขียนโค้ด เลือกตัวแปร body, metadatas หรือ item สำหรับสมาชิก array และเลือกค่าคงที่ชนิด string, number, boolean, null, array หรือ object ได้

- Pass: เก็บคำขอหรือสมาชิกที่เงื่อนไขตรง
- Block: ตัดคำขอหรือสมาชิกที่เงื่อนไขตรง
- AND: ต้องตรงทุกข้อ / OR: ตรงอย่างน้อยหนึ่งข้อ ซ้อนกลุ่มได้ 4 ชั้น
- รองรับ equal / not equal, in / not in, contains, เปรียบเทียบตัวเลข, overlaps, all in, exists / missing และ empty
- ค่าคนละชนิดไม่เท่ากัน เช่น number 1 ไม่เท่ากับ string "1" การใช้ operator ผิดชนิดจะได้ HTTP 422
- field ที่ไม่มีค่าถูกประเมินเป็น [] ส่วน exists / missing ตรวจการมี field จริง

ตัวอย่าง `body.ip not in metadatas.blockip` เลือก Pass เพื่อส่งเฉพาะ IP ที่ไม่อยู่ในรายการ หรือเลือก Block เพื่อตัด IP ที่ไม่อยู่ในรายการ หากต้องการ `body.action equal body.customer or metadatas.todo` ให้สร้างกลุ่ม OR ที่มีข้อเปรียบเทียบ equal สองข้อ

Rule ทำงานตามลำดับจากบนลงล่าง โดย Rule ถัดไปได้รับข้อมูลที่เหลือจาก Rule ก่อนหน้า เช่น ["a","b","c"] → Block "b" → ["a","c"] → Pass "c" → ["c"] สมาชิกที่ถูกตัดจะไม่ถูกนำกลับมา หาก array เป้าหมายว่าง ระบบหยุดส่งทั้งหมดและตอบ skipped ทั้ง body และ metadatas สามารถเป็นเป้าหมายกรอง array ได้ การกรอง metadatas ทำบนสำเนาของคำขอ ไม่แก้ข้อมูล Session ที่ Register ไว้ สมาชิกแต่ละตัวประเมินกับ snapshot ก่อนเริ่ม Rule เดียวกัน

ตัวเลือก **ใช้ผล Rule กับตัวอย่าง JSON ขาออก** เริ่มต้นปิด: ตัวแปรและ Preview ใช้ข้อมูลก่อน Rule เพื่อช่วย map ค่า เมื่อเปิดจะใช้ข้อมูลที่กรองแล้ว ตัวเลือกนี้ไม่ถูกบันทึกและไม่มีผลกับการยิง webhook จริง ซึ่งใช้ Rule ทุกครั้ง หน้า Debug แสดงผลจริงแยกจากตัวอย่างสำหรับ map ค่า พร้อมจำนวนก่อน/หลัง จำนวนตรง/ถูกตัด และเหตุผลรายข้อ สามารถเล่นลำดับ หยุด หรือดูทีละขั้นได้

API:

- Endpoint create/update ใช้ `rules: {"version":1,"blocks":[...]}` ดู schema ใน OpenAPI แต่ละ block มี id, name, enabled, target, action และ condition
- target เป็น request หรือ array พร้อม source (body/metadatas) และ JSON pointer เช่น /items; item ใช้ในเงื่อนไขของ array เท่านั้น
- ละ rules ตอน PATCH เพื่อเก็บ Rule เดิม ส่ง blocks ว่างเพื่อล้าง ไม่รับ null และไม่รับ rules พร้อม conditions ที่ไม่ว่าง
- conditions เดิมยังทำงานได้ หน้า UI แปลงเป็น Pass พร้อม exists guard เมื่อเปิดแก้ไข
- POST /api/v1/webhook-rule-preview รับ rules, sample_body (ข้อความ JSON), metadatas ต้องมีสิทธิ์ test ไม่มีการยิงปลายทางหรือใช้โควตา Session ตอบ trace พร้อมผลจริง ข้อมูลผิดชนิดตอบ 422 พร้อม result
- POST /api/v1/webhook-preview รับ apply_rule_result (ค่าเริ่มต้น true สำหรับ client เดิม) และคืน rule_result กับ mapping_source (original/filtered)
- จำกัด 20 blocks, 100 ข้อเปรียบเทียบ, config 64 KiB, ค่าคงที่ 2 KiB, งบประเมินหนึ่งล้าน operation และ trace รวมประมาณ 1 MiB; trace ที่ตัดทอนมี truncated/trace_truncated
- Session นับการใช้เฉพาะส่งปลายทางสำเร็จ HTTP 2xx; Rule ที่ skipped หรือ error ไม่เพิ่ม use_count
