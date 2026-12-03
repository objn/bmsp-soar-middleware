package webhook

import (
	"bytes"
	"context"
	"crypto/rand"
	"database/sql"
	_ "embed"
	"encoding/base64"
	"encoding/json"
	"errors"
	"html/template"
	"io"
	"log/slog"
	"mime"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	"github.com/go-chi/chi/v5"
)

//go:embed result.html
var resultHTML string
var resultTemplate = template.Must(template.New("result").Parse(resultHTML))
var errResultNotFound = errors.New("result not found or expired")

type resultDetails struct {
	Customer  string   `json:"customer,omitempty"`
	RequestID string   `json:"request_id,omitempty"`
	Decision  string   `json:"decision,omitempty"`
	IPs       []string `json:"ips,omitempty"`
	IPCount   int      `json:"ip_count,omitempty"`
}
type publicResult struct {
	ID, Status           string
	HTTPStatus           int
	Details              resultDetails
	CreatedAt, ExpiresAt time.Time
}
type resultStore interface {
	BeginResult(context.Context) (publicResult, error)
	FinishResult(context.Context, string, string, int, resultDetails) error
	GetResult(context.Context, string) (publicResult, error)
}

var _ resultStore = (*Repository)(nil)

func (r *Repository) BeginResult(ctx context.Context) (publicResult, error) {
	var result publicResult
	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return result, err
	}
	defer tx.Rollback()
	// Expired public receipts are removed in small batches during new requests.
	if _, err = tx.ExecContext(ctx, `DELETE FROM bmsp_middleware_webhook_results WHERE id IN (SELECT id FROM bmsp_middleware_webhook_results WHERE expires_at<=NOW() ORDER BY expires_at LIMIT 100)`); err != nil {
		return result, err
	}
	err = tx.QueryRowContext(ctx, `INSERT INTO bmsp_middleware_webhook_results DEFAULT VALUES RETURNING id,status,http_status,created_at,expires_at`).Scan(&result.ID, &result.Status, &result.HTTPStatus, &result.CreatedAt, &result.ExpiresAt)
	if err == nil {
		err = tx.Commit()
	}
	return result, err
}
func (r *Repository) FinishResult(ctx context.Context, id, status string, httpStatus int, details resultDetails) error {
	raw, err := json.Marshal(details)
	if err != nil {
		return err
	}
	_, err = r.db.ExecContext(ctx, `UPDATE bmsp_middleware_webhook_results SET status=$2,http_status=$3,details=$4::jsonb WHERE id=$1`, id, status, httpStatus, string(raw))
	return err
}
func (r *Repository) GetResult(ctx context.Context, id string) (publicResult, error) {
	var result publicResult
	var details []byte
	err := r.db.QueryRowContext(ctx, `SELECT id,status,http_status,details,created_at,expires_at FROM bmsp_middleware_webhook_results WHERE id=$1 AND expires_at>NOW()`, id).Scan(&result.ID, &result.Status, &result.HTTPStatus, &details, &result.CreatedAt, &result.ExpiresAt)
	if errors.Is(err, sql.ErrNoRows) {
		return result, errResultNotFound
	}
	if err != nil {
		return result, err
	}
	err = json.Unmarshal(details, &result.Details)
	return result, err
}

// JSON remains the default, including */*. Only a positive HTML/text preference
// that outranks JSON selects the browser redirect flow. More-specific q=0 wins.
func prefersHTML(r *http.Request) bool {
	type preference struct {
		quality     float64
		specificity int
	}
	html, jsonPref := preference{0, -1}, preference{0, -1}
	explicitHTML := false
	update := func(p *preference, q float64, spec int) {
		if spec > p.specificity || spec == p.specificity && q > p.quality {
			p.quality = q
			p.specificity = spec
		}
	}
	for _, header := range r.Header.Values("Accept") {
		for _, part := range strings.Split(header, ",") {
			media, params, err := mime.ParseMediaType(strings.TrimSpace(part))
			if err != nil {
				continue
			}
			q := 1.0
			if raw, ok := params["q"]; ok {
				q, err = strconv.ParseFloat(raw, 64)
				if err != nil || !(q >= 0 && q <= 1) {
					continue
				}
			}
			switch strings.ToLower(media) {
			case "text/html":
				explicitHTML = true
				update(&html, q, 2)
			case "text/*":
				explicitHTML = true
				update(&html, q, 1)
			case "application/json":
				update(&jsonPref, q, 2)
			case "application/*":
				update(&jsonPref, q, 1)
			case "*/*":
				update(&html, q, 0)
				update(&jsonPref, q, 0)
			}
		}
	}
	return explicitHTML && html.quality > 0 && (html.quality > jsonPref.quality || html.quality == jsonPref.quality && html.specificity > jsonPref.specificity)
}

type resultWriter struct {
	header http.Header
	code   int
	body   bytes.Buffer
}

func (w *resultWriter) Header() http.Header { return w.header }
func (w *resultWriter) WriteHeader(code int) {
	if w.code == 0 {
		w.code = code
	}
}
func (w *resultWriter) Write(body []byte) (int, error) {
	if w.code == 0 {
		w.code = 200
	}
	return w.body.Write(body)
}

func (h *Handler) Receive(w http.ResponseWriter, r *http.Request) {
	w.Header().Add("Vary", "Accept")
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("Referrer-Policy", "no-referrer")
	if !prefersHTML(r) {
		h.receiveJSON(w, r)
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 12*time.Second)
	defer cancel()
	r = r.WithContext(ctx)
	// Reject unknown tokens before allocating public result rows or sending anything.
	query, err := url.ParseQuery(r.URL.RawQuery)
	if err != nil {
		h.renderResult(w, publicResult{Status: "failed", HTTPStatus: 400}, 400)
		return
	}
	token := query.Get("token")
	if len(query["token"]) != 1 || !validToken(token) {
		h.renderResult(w, publicResult{Status: "failed", HTTPStatus: 401}, 401)
		return
	}
	capture, captureErr := h.service.CaptureState(token)
	if captureErr != nil || !capture.Listening {
		if _, err = h.service.Authenticate(ctx, token); err != nil {
			code := 503
			if errors.Is(err, ErrToken) {
				code = 401
			}
			h.renderResult(w, publicResult{Status: "failed", HTTPStatus: code}, code)
			return
		}
	}
	store, ok := h.service.store.(resultStore)
	if !ok {
		h.renderResult(w, publicResult{Status: "failed", HTTPStatus: 503}, 503)
		return
	}
	var body []byte
	if r.Method == http.MethodPost {
		body, err = io.ReadAll(http.MaxBytesReader(w, r.Body, maxBodyBytes))
		r.Body.Close()
		if err != nil {
			code := 400
			var limit *http.MaxBytesError
			if errors.As(err, &limit) {
				code = 413
			}
			h.renderResult(w, publicResult{Status: "failed", HTTPStatus: code}, code)
			return
		}
		r.Body = io.NopCloser(bytes.NewReader(body))
	} else {
		payload := map[string]any{}
		for key, values := range query {
			if key == "token" || key == "session" {
				continue
			}
			if len(values) == 1 {
				payload[key] = values[0]
			} else {
				payload[key] = values
			}
		}
		body, _ = json.Marshal(payload)
	}
	details := summarizeResult(body)
	result, err := store.BeginResult(ctx)
	if err != nil {
		h.renderResult(w, publicResult{Status: "failed", HTTPStatus: 503}, 503)
		return
	}
	response := &resultWriter{header: make(http.Header)}
	defer func() {
		state, code := "failed", response.code
		if recovered := recover(); recovered != nil {
			if recovered == http.ErrAbortHandler {
				panic(recovered)
			}
			code = 500
			slog.Error("webhook browser processing failed")
		}
		var output struct {
			Status string `json:"status"`
		}
		if code == 200 && json.Unmarshal(response.body.Bytes(), &output) == nil {
			switch output.Status {
			case "forwarded", "captured", "skipped":
				state = output.Status
			}
		}
		if code == 0 {
			code = 500
		}
		persistCtx, stop := context.WithTimeout(context.WithoutCancel(ctx), 3*time.Second)
		defer stop()
		if err := store.FinishResult(persistCtx, result.ID, state, code, details); err != nil {
			slog.Error("could not persist webhook browser result")
		}
		// Keep Location relative: Go's http.Redirect resolves it against the internal
		// path and would lose reverse-proxy prefixes such as /mid/api/.
		w.Header().Set("Location", "webhook/results/"+result.ID)
		w.WriteHeader(http.StatusSeeOther)
	}()
	h.receiveJSON(response, r)
}

func summarizeResult(body []byte) resultDetails {
	var fields map[string]any
	if json.Unmarshal(body, &fields) != nil {
		return resultDetails{}
	}
	text := func(value any, limit int) string {
		str, _ := value.(string)
		runes := []rune(strings.TrimSpace(str))
		if len(runes) > limit {
			runes = runes[:limit]
		}
		return string(runes)
	}
	details := resultDetails{Customer: text(fields["customer"], 256), RequestID: text(fields["request_id"], 256), Decision: text(fields["decision"], 64)}
	ips := []any{}
	switch value := fields["ip"].(type) {
	case string:
		ips = append(ips, value)
	case []any:
		ips = value
	}
	for _, value := range ips {
		if ip := text(value, 256); ip != "" {
			details.IPCount++
			if len(details.IPs) < 100 {
				details.IPs = append(details.IPs, ip)
			}
		}
	}
	return details
}

func (h *Handler) Result(w http.ResponseWriter, r *http.Request) {
	id := chi.URLParam(r, "id")
	if !validID(id) {
		h.renderResult(w, publicResult{Status: "not_found"}, 404)
		return
	}
	store, ok := h.service.store.(resultStore)
	if !ok {
		h.renderResult(w, publicResult{Status: "unavailable"}, 503)
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 3*time.Second)
	defer cancel()
	result, err := store.GetResult(ctx, id)
	if errors.Is(err, errResultNotFound) {
		h.renderResult(w, publicResult{Status: "not_found"}, 404)
		return
	}
	if err != nil {
		h.renderResult(w, publicResult{Status: "unavailable"}, 503)
		return
	}
	h.renderResult(w, result, 200)
}

func (h *Handler) renderResult(w http.ResponseWriter, result publicResult, status int) {
	title, message, tone, icon := "กำลังตรวจสอบผลลัพธ์", "ยังยืนยันผลการส่งไม่ได้ สามารถรีเฟรชหน้านี้เพื่อตรวจสอบได้โดยไม่ส่งคำขอซ้ำ", "warning", "…"
	switch result.Status {
	case "forwarded":
		title = "ส่งข้อมูลเรียบร้อยแล้ว"
		message = "ระบบส่งคำตอบของคุณไปยังระบบปลายทางแล้ว"
		tone = "success"
		icon = "✓"
	case "captured":
		title = "ได้รับข้อมูลทดสอบแล้ว"
		message = "ข้อมูลถูกเก็บเป็นตัวอย่าง และไม่ได้ส่งไปยังระบบปลายทาง"
		tone = "info"
		icon = "✓"
	case "skipped":
		title = "รับข้อมูลแล้ว แต่ไม่ได้ส่งต่อ"
		message = "ข้อมูลไม่ตรงตามเงื่อนไขที่กำหนด กรุณาติดต่อผู้ดูแลระบบ"
		icon = "!"
	case "failed":
		title = "ไม่สามารถส่งข้อมูลได้"
		message = "กรุณาติดต่อผู้ดูแลระบบเพื่อตรวจสอบผล ก่อนส่งคำขอเดิมอีกครั้ง"
		tone = "error"
		icon = "!"
		if result.HTTPStatus == 401 || result.HTTPStatus == 400 {
			message = "ลิงก์หรือข้อมูลไม่ถูกต้อง กรุณาติดต่อผู้ส่งลิงก์"
		}
	case "not_found":
		title = "ไม่พบหน้าผลลัพธ์"
		message = "ลิงก์ผลลัพธ์ไม่ถูกต้องหรือหมดอายุแล้ว"
		tone = "error"
		icon = "!"
	case "unavailable":
		title = "ยังไม่สามารถแสดงผลลัพธ์ได้"
		message = "กรุณาลองรีเฟรชหน้านี้ภายหลัง การเปิดหน้าผลลัพธ์ไม่ส่ง Webhook ซ้ำ"
		tone = "error"
		icon = "!"
	}
	nonceBytes := make([]byte, 16)
	if _, err := rand.Read(nonceBytes); err != nil {
		http.Error(w, "result unavailable", 503)
		return
	}
	nonce := base64.RawStdEncoding.EncodeToString(nonceBytes)
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("Referrer-Policy", "no-referrer")
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.Header().Set("X-Frame-Options", "DENY")
	w.Header().Set("Content-Security-Policy", "default-src 'none'; style-src 'unsafe-inline'; script-src 'nonce-"+nonce+"'; base-uri 'none'; frame-ancestors 'none'; form-action 'none'")
	data := struct {
		Title, Message, Tone, Icon, Nonce, Timestamp string
		Details                                      resultDetails
		ExtraIPs                                     int
	}{title, message, tone, icon, nonce, "", result.Details, max(0, result.Details.IPCount-len(result.Details.IPs))}
	if !result.CreatedAt.IsZero() {
		data.Timestamp = result.CreatedAt.UTC().Format(time.RFC3339)
	}
	var html bytes.Buffer
	if err := resultTemplate.Execute(&html, data); err != nil {
		http.Error(w, "result unavailable", 500)
		return
	}
	w.WriteHeader(status)
	w.Write(html.Bytes())
}
