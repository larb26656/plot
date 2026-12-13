package bootstrap

import (
	"fmt"
	"os"
	"time"
)

const (
	defaultDatabasePath = "data/plot.db"
	defaultHTTPAddr     = ":8080"
	defaultAccessTTL    = 15 * time.Minute
	defaultRefreshTTL   = 7 * 24 * time.Hour
)

// Config holds process settings loaded from the environment.
type Config struct {
	DatabasePath string
	HTTPAddr     string
	WebRoot      string
	// APIKey is an optional shared Bearer secret for /api/v1.
	// Empty disables the API-key auth path; JWT login remains required.
	APIKey string
	Auth   AuthConfig
}

// AuthConfig holds login and JWT Session settings.
type AuthConfig struct {
	Username   string
	Password   string
	JWTSecret  string
	AccessTTL  time.Duration
	RefreshTTL time.Duration
}

// LoadConfig reads settings from the environment. Username, password, and
// JWT secret are required and must be non-empty.
func LoadConfig() (Config, error) {
	username := os.Getenv("PLOT_USERNAME")
	password := os.Getenv("PLOT_PASSWORD")
	jwtSecret := os.Getenv("PLOT_JWT_SECRET")
	if username == "" || password == "" || jwtSecret == "" {
		return Config{}, fmt.Errorf("PLOT_USERNAME, PLOT_PASSWORD, and PLOT_JWT_SECRET are required")
	}

	return Config{
		DatabasePath: envString("DATABASE_PATH", defaultDatabasePath),
		HTTPAddr:     envString("HTTP_ADDR", defaultHTTPAddr),
		WebRoot:      os.Getenv("WEB_ROOT"),
		APIKey:       os.Getenv("PLOT_API_KEY"),
		Auth: AuthConfig{
			Username:   username,
			Password:   password,
			JWTSecret:  jwtSecret,
			AccessTTL:  envDuration("PLOT_ACCESS_TTL", defaultAccessTTL),
			RefreshTTL: envDuration("PLOT_REFRESH_TTL", defaultRefreshTTL),
		},
	}, nil
}

func envString(key, fallback string) string {
	if raw := os.Getenv(key); raw != "" {
		return raw
	}
	return fallback
}

func envDuration(key string, fallback time.Duration) time.Duration {
	raw := os.Getenv(key)
	if raw == "" {
		return fallback
	}
	d, err := time.ParseDuration(raw)
	if err != nil || d <= 0 {
		return fallback
	}
	return d
}
