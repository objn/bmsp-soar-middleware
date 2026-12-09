package webhook

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/url"

	"strings"
	"time"

	"bmsp-soar-middleware/internal/platform/response"
	"github.com/go-chi/chi/v5"
)

const maxBodyBytes = 1 << 20 // 1 MiB

type Handler struct{ service *Service }

func NewHandler(service *Service) *Handler { return &Handler{service} }

func (h *Handler) ScopedReceive(w http.ResponseWriter, r *http.Request) {
	if err := h.service.guardToken(r.Context(), r.URL.Query().Get("token")); err != nil {
		response.Error(w, 403, "webhook token is not available in this customer")
		return
	}
	h.Receive(w, r)
}

func (h *Handler) receiveJSON(w http.ResponseWriter, r *http.Request) {
	query, err := url.ParseQuery(r.URL.RawQuery)
	if err != nil {
		response.Error(w, 400, "invalid query parameters")
		return
	}
	tokens := query["token"]
	if len(tokens) != 1 || strings.TrimSpace(tokens[0]) == "" {
		response.Error(w, 400, "exactly one non-empty token query parameter is required")
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 12*time.Second)
	defer cancel()
	query.Del("token")
	sessions := query["session"]
	if len(sessions) > 1 || len(sessions) == 1 && !validID(sessions[0]) {
		responseSessionError(w, 400, "session must be a single UUID")
		return
	}
	sessionID := query.Get("session")
	query.Del("session")
	session, err := h.service.resolveSession(ctx, tokens[0], sessionID)
	if err != nil {
		h.sessionError(w, err)
		return
	}
	var body []byte
	contentType := "application/json"
	if r.Method == http.MethodPost {
		r.Body = http.MaxBytesReader(w, r.Body, maxBodyBytes)
		defer r.Body.Close()
		body, err = io.ReadAll(r.Body)
		if err != nil {
			var sizeErr *http.MaxBytesError
			if errors.As(err, &sizeErr) {
				response.Error(w, http.StatusRequestEntityTooLarge, "webhook body exceeds 1 MiB")
			} else {
				response.Error(w, http.StatusBadRequest, "could not read webhook body")
			}
			return
		}
		contentType = r.Header.Get("Content-Type")
	} else {
		payload := map[string]any{}
		for key, values := range query {
			if len(values) == 1 {
				payload[key] = values[0]
			} else {
				payload[key] = values
			}
		}
		body, _ = json.Marshal(payload)
	}
	if len(body) > maxBodyBytes {
		response.Error(w, 413, "webhook body exceeds 1 MiB")
		return
	}
	var metadata json.RawMessage
	reservationID := ""
	finalizing := false
	defer func() {
		if reservationID != "" && !finalizing {
			_ = h.service.finishSession(ctx, reservationID, false)
		}
	}()
	sample := &Sample{}
	if session != nil {
		state, captureErr := h.service.CaptureState(tokens[0])
		if captureErr == nil && state.Listening && state.Method != "" && state.Method != r.Method {
			h.writeError(w, ErrCaptureMethod)
			return
		}
		session, err = h.service.reserveSession(ctx, tokens[0], sessionID)
		if err != nil {
			h.sessionError(w, err)
			return
		}
		reservationID = session.ReservationID
		metadata = session.Metadatas
		sample.Session = session.Session
		sample.Metadatas = metadata
	}
	captured, captureErr := h.service.captureInput(tokens[0], r.Method, contentType, body, session)
	if captureErr != nil {
		h.writeError(w, captureErr)
		return
	}
	if captured {
		if endpoint, err := h.service.Authenticate(ctx, tokens[0]); err == nil {
			_ = h.service.recordSample(ctx, endpoint.ID, r.Method, contentType, body, tokens[0], sample)
		}
		response.JSON(w, 200, map[string]string{"status": "captured"})
		return
	}
	endpoint, err := h.service.Authenticate(ctx, tokens[0])
	if err != nil {
		h.writeError(w, err)
		return
	}
	if err := h.service.recordSample(ctx, endpoint.ID, r.Method, contentType, body, tokens[0], sample); err != nil {
		h.writeError(w, err)
		return
	}
	if endpoint.CaptureOnly {
		response.JSON(w, 200, map[string]string{"status": "captured"})
		return
	}
	if err := h.service.Forward(ctx, endpoint, body, contentType, metadata); err != nil {
		if errors.Is(err, ErrSkipped) {
			response.JSON(w, 200, map[string]string{"status": "skipped"})
			return
		}
		h.writeError(w, err)
		return
	}
	finalizing = true
	if err := h.service.finishSession(ctx, reservationID, true); err != nil {
		h.writeError(w, err)
		return
	}
	response.JSON(w, http.StatusOK, map[string]string{"status": "forwarded"})
}

func (h *Handler) List(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	ctx, cancel := context.WithTimeout(r.Context(), 3*time.Second)
	defer cancel()
	items, err := h.service.List(ctx)
	if err != nil {
		h.writeError(w, err)
		return
	}
	response.JSON(w, 200, items)
}
func decode(w http.ResponseWriter, r *http.Request, target any) bool {
	r.Body = http.MaxBytesReader(w, r.Body, 256<<10)
	defer r.Body.Close()
	decoder := json.NewDecoder(r.Body)
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(target); err != nil {
		response.Error(w, 400, "invalid configuration JSON")
		return false
	}
	if decoder.Decode(new(any)) != io.EOF {
		response.Error(w, 400, "invalid configuration JSON")
		return false
	}
	return true
}
func (h *Handler) Create(w http.ResponseWriter, r *http.Request) {
	var input CreateRequest
	if !decode(w, r, &input) {
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 3*time.Second)
	defer cancel()
	item, err := h.service.Create(ctx, input)
	if err != nil {
		h.writeError(w, err)
		return
	}
	response.JSON(w, 201, item)
}
func (h *Handler) Update(w http.ResponseWriter, r *http.Request) {
	var input UpdateRequest
	if !decode(w, r, &input) {
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 3*time.Second)
	defer cancel()
	item, err := h.service.Update(ctx, endpointID(r), input)
	if err != nil {
		h.writeError(w, err)
		return
	}
	response.JSON(w, 200, item)
}
func (h *Handler) Delete(w http.ResponseWriter, r *http.Request) {
	ctx, cancel := context.WithTimeout(r.Context(), 3*time.Second)
	defer cancel()
	if err := h.service.Delete(ctx, endpointID(r)); err != nil {
		h.writeError(w, err)
		return
	}
	w.WriteHeader(204)
}
func (h *Handler) writeError(w http.ResponseWriter, err error) {
	switch {
	case errors.Is(err, ErrInvalid):
		response.Error(w, 400, "invalid name, description, HTTP(S) destination, method, token or body rules")
	case errors.Is(err, ErrPayload):
		response.Error(w, 422, ErrPayload.Error())
	case errors.Is(err, ErrToken):
		response.Error(w, 401, "invalid webhook token")
	case errors.Is(err, ErrNotFound):
		response.Error(w, 404, ErrNotFound.Error())
	case errors.Is(err, ErrDuplicate):
		response.Error(w, 409, ErrDuplicate.Error())
	case errors.Is(err, ErrNoSample):
		response.Error(w, 404, ErrNoSample.Error())
	case errors.Is(err, ErrCaptureLimit):
		response.Error(w, 429, ErrCaptureLimit.Error())
	case errors.Is(err, ErrCaptureMethod):
		response.Error(w, 405, ErrCaptureMethod.Error())
	case errors.Is(err, ErrForward):
		response.Error(w, 502, ErrForward.Error())
	default:
		response.Error(w, 503, "webhook database unavailable; check connection and migration")
	}
}

func (h *Handler) Sample(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	ctx, cancel := context.WithTimeout(r.Context(), 3*time.Second)
	defer cancel()
	sample, err := h.service.Sample(ctx, endpointID(r))
	if err != nil {
		h.writeError(w, err)
		return
	}
	response.JSON(w, 200, sample)
}
func (h *Handler) Preview(w http.ResponseWriter, r *http.Request) {
	// Saved-route previews must authorize the path ID even though their body
	// contains caller-supplied configuration. The generic draft preview has no ID.
	if id := endpointID(r); id != "" {
		if !validID(id) {
			h.writeError(w, ErrInvalid)
			return
		}
		items, err := h.service.List(r.Context())
		if err != nil {
			h.writeError(w, err)
			return
		}
		found := false
		for _, item := range items {
			if strings.EqualFold(item.ID, id) {
				found = true
				break
			}
		}
		if !found {
			h.writeError(w, ErrNotFound)
			return
		}
	}
	var input PreviewRequest
	r.Body = http.MaxBytesReader(w, r.Body, 2*maxBodyBytes)
	defer r.Body.Close()
	decoder := json.NewDecoder(r.Body)
	decoder.DisallowUnknownFields()
	if decoder.Decode(&input) != nil || decoder.Decode(new(any)) != io.EOF {
		response.Error(w, 400, "invalid preview JSON")
		return
	}
	preview, err := h.service.Preview(r.Context(), input)
	if err != nil {
		h.writeError(w, err)
		return
	}
	w.Header().Set("Cache-Control", "no-store")
	response.JSON(w, 200, preview)
}

func (h *Handler) Capture(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	token := r.URL.Query().Get("token")
	if !validToken(token) {
		response.Error(w, 400, "invalid token")
		return
	}
	if err := h.service.guardToken(r.Context(), token); err != nil {
		response.Error(w, 403, "webhook token is not available in this customer")
		return
	}
	if r.Method == http.MethodDelete {
		if err := h.service.stopCapture(r.Context(), token); err != nil {
			h.writeError(w, err)
			return
		}
		w.WriteHeader(204)
		return
	}
	var state CaptureState
	var err error
	if r.Method == http.MethodPost {
		state, err = h.service.startCapture(h.service.sessionContext(r.Context(), token), token, r.URL.Query().Get("method"))
	} else {
		state, err = h.service.captureState(r.Context(), token)
	}
	if err != nil {
		h.writeError(w, err)
		return
	}
	response.JSON(w, 200, state)
}

func endpointID(r *http.Request) string {
	return chi.URLParam(r, "id")
}
