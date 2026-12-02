package webhook

import (
	"errors"
	"io"
	"net/http"

	"bmsp-soar-middleware/internal/platform/response"
)

const maxBodyBytes = 1 << 20 // 1 MiB

// Receive acknowledges a webhook without storing or processing its payload.
func Receive(w http.ResponseWriter, r *http.Request) {
	if r.Method == http.MethodPost {
		r.Body = http.MaxBytesReader(w, r.Body, maxBodyBytes)
		defer r.Body.Close()
		if _, err := io.Copy(io.Discard, r.Body); err != nil {
			var sizeErr *http.MaxBytesError
			if errors.As(err, &sizeErr) {
				response.Error(w, http.StatusRequestEntityTooLarge, "webhook body exceeds 1 MiB")
			} else {
				response.Error(w, http.StatusBadRequest, "could not read webhook body")
			}
			return
		}
	}
	response.JSON(w, http.StatusOK, map[string]string{"status": "received"})
}
