package webhook

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"time"

	"bmsp-soar-middleware/internal/platform/response"
)

type rulePreviewRequest struct {
	Rules      json.RawMessage `json:"rules"`
	SampleBody string          `json:"sample_body"`
	Metadatas  json.RawMessage `json:"metadatas"`
}

func (h *Handler) RulePreview(w http.ResponseWriter, r *http.Request) {
	var input rulePreviewRequest
	if !decodeRulePreview(w, r, &input) {
		return
	}
	if len(input.Rules) == 0 {
		h.writeError(w, ErrInvalid)
		return
	}
	rules, err := decodeRuleSet(input.Rules, nil)
	if err != nil {
		h.writeError(w, err)
		return
	}
	if len(input.SampleBody) > maxBodyBytes || len(input.Metadatas) > 0 && !validMetadata(input.Metadatas) {
		h.writeError(w, ErrInvalid)
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 3*time.Second)
	defer cancel()
	result, err := evaluateRuleSet(ctx, rules, []byte(input.SampleBody), input.Metadatas, true)
	w.Header().Set("Cache-Control", "no-store")
	if err != nil {
		if errors.Is(err, ErrPayload) {
			response.JSON(w, 422, map[string]any{"error": err.Error(), "result": result})
			return
		}
		h.writeError(w, err)
		return
	}
	response.JSON(w, 200, result)
}
func decodeRulePreview(w http.ResponseWriter, r *http.Request, target any) bool {
	r.Body = http.MaxBytesReader(w, r.Body, 2*maxBodyBytes)
	defer r.Body.Close()
	decoder := json.NewDecoder(r.Body)
	decoder.DisallowUnknownFields()
	if decoder.Decode(target) != nil || decoder.Decode(new(any)) != io.EOF {
		response.Error(w, 400, "invalid rule preview JSON")
		return false
	}
	return true
}
