package router

import (
	"log/slog"
	"net/http"
	"time"

	"bmsp-soar-middleware/internal/modules/auth"
	"bmsp-soar-middleware/internal/modules/webhook"
	"bmsp-soar-middleware/internal/platform/apidocs"
	"bmsp-soar-middleware/internal/platform/response"
	"github.com/go-chi/chi/v5"
	"github.com/go-chi/chi/v5/middleware"
)

func New(webhooks *webhook.Handler, accounts *auth.Handler) http.Handler {
	r := chi.NewRouter()
	r.Use(cors, middleware.RequestID, requestLogger, recoverer)

	r.Get("/health", func(w http.ResponseWriter, r *http.Request) {
		response.JSON(w, http.StatusOK, map[string]string{"status": "ok"})
	})

	r.With(accounts.WebhookAccess).Get("/webhook", webhooks.ScopedReceive)
	for _, method := range []string{"GET", "POST", "PUT", "PATCH"} {
		permission := "read"
		if method != http.MethodGet {
			permission = "write"
		}
		r.With(accounts.Safety, accounts.Require(permission)).MethodFunc(method, "/raw-files/{name}", accounts.ExternalRawFile)
	}
	r.With(accounts.WebhookAccess).Post("/webhook", webhooks.ScopedReceive)
	r.With(accounts.WebhookAccess).Post("/webhook/sessions", webhooks.RegisterSession)
	r.Get("/webhook/results/{id}", webhooks.Result)
	r.Route("/api/v1", func(api chi.Router) {
		api.Use(accounts.Safety)
		api.Get("/auth/status", accounts.Status)
		api.Post("/auth/setup", accounts.Setup)
		api.Post("/auth/setup/verify", accounts.VerifySetup)
		api.Post("/auth/login", accounts.Login)
		api.With(accounts.Require("read")).Get("/auth/me", accounts.Me)
		api.With(accounts.Require("read")).Patch("/auth/profile", accounts.Profile)
		api.With(accounts.Require("read")).Post("/auth/logout", accounts.Logout)
		api.With(accounts.Require("users")).Get("/users", accounts.Users)
		api.With(accounts.Require("users")).Post("/users", accounts.CreateUser)
		api.With(accounts.Require("users")).Patch("/users/{id}", accounts.UpdateUser)
		api.With(accounts.Require("users")).Delete("/users/{id}", accounts.DeleteUser)
		api.With(accounts.Require("read")).Get("/customers", accounts.Customers)
		api.With(accounts.Require("users")).Post("/customers", accounts.Customers)
		api.With(accounts.Require("users")).Patch("/customers/{id}", accounts.Customers)
		api.With(accounts.Require("users")).Delete("/customers/{id}", accounts.Customers)
		api.With(accounts.Require("read")).Get("/raw-files", accounts.RawFiles)
		api.With(accounts.Require("write")).Post("/raw-files/token", accounts.GenerateRawFileToken)
		api.With(accounts.Require("read")).Get("/raw-files/{id}", accounts.RawFiles)
		api.With(accounts.Require("write")).Post("/raw-files", accounts.RawFiles)
		api.With(accounts.Require("write")).Post("/raw-files/{id}", accounts.RawFiles)
		api.With(accounts.Require("write")).Put("/raw-files/{id}", accounts.RawFiles)
		api.With(accounts.Require("write")).Patch("/raw-files/{id}", accounts.RawFiles)
		api.With(accounts.Require("delete")).Delete("/raw-files/{id}", accounts.RawFiles)
		api.With(accounts.Require("read")).Get("/webhook-endpoints", webhooks.List)
		api.With(accounts.Require("read")).Get("/session-templates", webhooks.SessionTemplates)
		api.With(accounts.Require("write")).Post("/session-templates", webhooks.SessionTemplates)
		api.With(accounts.Require("write")).Patch("/session-templates/{id}", webhooks.SessionTemplates)
		api.With(accounts.Require("delete")).Delete("/session-templates/{id}", webhooks.SessionTemplates)
		api.With(accounts.Require("read")).Get("/webhook-sessions", webhooks.Sessions)
		api.With(accounts.Require("read")).Get("/webhook-sessions/{id}", webhooks.Sessions)
		api.With(accounts.Require("test")).Post("/webhook-sessions", webhooks.Sessions)
		api.With(accounts.Require("write")).Patch("/webhook-sessions/{id}", webhooks.Sessions)
		api.With(accounts.Require("delete")).Delete("/webhook-sessions/{id}", webhooks.Sessions)
		api.With(accounts.Require("write")).Post("/webhook-endpoints", webhooks.Create)
		api.With(accounts.Require("write")).Patch("/webhook-endpoints/{id}", webhooks.Update)
		api.With(accounts.Require("delete")).Delete("/webhook-endpoints/{id}", webhooks.Delete)
		api.With(accounts.Require("read")).Get("/webhook-endpoints/{id}/sample", webhooks.Sample)
		api.With(accounts.Require("test")).Post("/webhook-endpoints/{id}/preview", webhooks.Preview)
		api.With(accounts.Require("test")).Post("/webhook-preview", webhooks.Preview)
		api.With(accounts.Require("test")).Post("/webhook-rule-preview", webhooks.RulePreview)
		api.With(accounts.Require("test")).Get("/webhook-capture", webhooks.Capture)
		api.With(accounts.Require("test")).Post("/webhook-capture", webhooks.Capture)
		api.With(accounts.Require("test")).Delete("/webhook-capture", webhooks.Capture)
	})

	r.Get("/apidocs", func(w http.ResponseWriter, r *http.Request) {
		// Keep reverse-proxy prefixes such as /mid/api/ in the browser URL.
		w.Header().Set("Location", "apidocs/")
		w.WriteHeader(http.StatusMovedPermanently)
	})
	r.Get("/apidocs/*", apidocs.New().ServeHTTP)

	r.NotFound(func(w http.ResponseWriter, r *http.Request) {
		response.Error(w, http.StatusNotFound, "route not found")
	})
	r.MethodNotAllowed(func(w http.ResponseWriter, r *http.Request) {
		response.Error(w, http.StatusMethodNotAllowed, "method not allowed")
	})
	return r
}

// All origins, requested methods, and requested headers are permitted.
func cors(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Access-Control-Allow-Origin", "*")
		if origin := r.Header.Get("Origin"); origin != "" {
			w.Header().Set("Access-Control-Allow-Origin", origin)
			w.Header().Set("Access-Control-Allow-Credentials", "true")
			w.Header().Add("Vary", "Origin")
		}
		w.Header().Set("Access-Control-Expose-Headers", "*")
		if r.Method == http.MethodOptions {
			w.Header().Add("Vary", "Access-Control-Request-Method")
			w.Header().Add("Vary", "Access-Control-Request-Headers")
			if method := r.Header.Get("Access-Control-Request-Method"); method != "" {
				w.Header().Set("Access-Control-Allow-Methods", method)
			} else {
				w.Header().Set("Access-Control-Allow-Methods", "*")
			}
			if headers := r.Header.Get("Access-Control-Request-Headers"); headers != "" {
				w.Header().Set("Access-Control-Allow-Headers", headers)
			} else {
				w.Header().Set("Access-Control-Allow-Headers", "*")
			}
			w.WriteHeader(http.StatusNoContent)
			return
		}
		next.ServeHTTP(w, r)
	})
}

func requestLogger(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		start := time.Now()
		ww := middleware.NewWrapResponseWriter(w, r.ProtoMajor)
		next.ServeHTTP(ww, r)
		slog.Info("http request", "request_id", middleware.GetReqID(r.Context()),
			"method", r.Method, "status", ww.Status(), "duration", time.Since(start))
	})
}

func recoverer(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		defer func() {
			if value := recover(); value != nil {
				if value == http.ErrAbortHandler {
					panic(value)
				}
				slog.Error("request panic", "request_id", middleware.GetReqID(r.Context()))
				response.Error(w, http.StatusInternalServerError, "internal server error")
			}
		}()
		next.ServeHTTP(w, r)
	})
}
