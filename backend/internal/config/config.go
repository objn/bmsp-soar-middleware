package config

import (
	"errors"
	"fmt"
	"net/url"
	"os"
	"strconv"
	"strings"

	"github.com/joho/godotenv"
)

type Config struct {
	AppEnv         string
	Port           string
	DatabaseURL    string
	FrontendOrigin string
	SetupSecret    string
}

// Load finds the root .env when running from the repository root or backend.
// Runtime environment variables take precedence over file values.
func Load() (Config, error) {
	for _, path := range []string{".env", "../.env"} {
		err := godotenv.Load(path)
		if errors.Is(err, os.ErrNotExist) {
			continue
		}
		if err != nil {
			return Config{}, fmt.Errorf("load .env: %w", err)
		}
		break
	}
	cfg := Config{
		AppEnv:      strings.TrimSpace(os.Getenv("APP_ENV")),
		Port:        strings.TrimSpace(os.Getenv("PORT")),
		DatabaseURL: strings.TrimSpace(os.Getenv("DATABASE_URL")),
	}
	if cfg.AppEnv == "" {
		cfg.AppEnv = "development"
	}
	cfg.FrontendOrigin = strings.TrimRight(strings.TrimSpace(os.Getenv("FRONTEND_ORIGIN")), "/")
	cfg.SetupSecret = os.Getenv("SETUP_SECRET")
	if cfg.SetupSecret != "" && (len(cfg.SetupSecret) < 32 || len(cfg.SetupSecret) > 512) {
		return Config{}, errors.New("SETUP_SECRET must contain between 32 and 512 bytes")
	}
	if cfg.FrontendOrigin == "" {
		frontendPort := os.Getenv("FRONTEND_PORT")
		if frontendPort == "" {
			frontendPort = "3444"
		}
		cfg.FrontendOrigin = "http://localhost:" + frontendPort
	}
	origin, originErr := url.Parse(cfg.FrontendOrigin)
	if originErr != nil || origin.Host == "" || (origin.Scheme != "http" && origin.Scheme != "https") || origin.User != nil || origin.Path != "" || origin.RawQuery != "" || origin.Fragment != "" {
		return Config{}, errors.New("FRONTEND_ORIGIN must be an HTTP(S) origin without a path")
	}
	port, err := strconv.Atoi(cfg.Port)
	if err != nil || port < 1 || port > 65535 {
		return Config{}, errors.New("PORT must be an integer between 1 and 65535")
	}
	cfg.Port = strconv.Itoa(port)
	u, err := url.Parse(cfg.DatabaseURL)
	if err != nil || u == nil || (u.Scheme != "postgres" && u.Scheme != "postgresql") || u.Hostname() == "" {
		return Config{}, errors.New("DATABASE_URL must be a PostgreSQL connection URL")
	}
	return cfg, nil
}
