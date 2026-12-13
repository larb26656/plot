package bootstrap

import (
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

func setRequiredAuthEnv(t *testing.T) {
	t.Helper()
	t.Setenv("PLOT_USERNAME", "admin")
	t.Setenv("PLOT_PASSWORD", "secret")
	t.Setenv("PLOT_JWT_SECRET", "jwt-test-secret")
}

func TestLoadConfigDefaults(t *testing.T) {
	// Arrange
	setRequiredAuthEnv(t)
	t.Setenv("DATABASE_PATH", "")
	t.Setenv("HTTP_ADDR", "")
	t.Setenv("PLOT_ACCESS_TTL", "")
	t.Setenv("PLOT_REFRESH_TTL", "")

	// Act
	cfg, err := LoadConfig()
	// Assert
	require.NoError(t, err)
	require.Equal(t, defaultDatabasePath, cfg.DatabasePath)
	require.Equal(t, defaultHTTPAddr, cfg.HTTPAddr)
	require.Equal(t, "admin", cfg.Auth.Username)
	require.Equal(t, "secret", cfg.Auth.Password)
	require.Equal(t, "jwt-test-secret", cfg.Auth.JWTSecret)
	require.Equal(t, defaultAccessTTL, cfg.Auth.AccessTTL)
	require.Equal(t, defaultRefreshTTL, cfg.Auth.RefreshTTL)
}

func TestLoadConfigFromEnv(t *testing.T) {
	// Arrange
	setRequiredAuthEnv(t)
	t.Setenv("DATABASE_PATH", "var/library.db")
	t.Setenv("HTTP_ADDR", ":9090")
	t.Setenv("PLOT_API_KEY", "dev-secret")
	t.Setenv("PLOT_USERNAME", "reader")
	t.Setenv("PLOT_PASSWORD", "pass")
	t.Setenv("PLOT_JWT_SECRET", "super-secret")
	t.Setenv("PLOT_ACCESS_TTL", "5m")
	t.Setenv("PLOT_REFRESH_TTL", "48h")

	// Act
	cfg, err := LoadConfig()
	// Assert
	require.NoError(t, err)
	require.Equal(t, "var/library.db", cfg.DatabasePath)
	require.Equal(t, ":9090", cfg.HTTPAddr)
	require.Equal(t, "dev-secret", cfg.APIKey)
	require.Equal(t, "reader", cfg.Auth.Username)
	require.Equal(t, "pass", cfg.Auth.Password)
	require.Equal(t, "super-secret", cfg.Auth.JWTSecret)
	require.Equal(t, 5*time.Minute, cfg.Auth.AccessTTL)
	require.Equal(t, 48*time.Hour, cfg.Auth.RefreshTTL)
}

func TestLoadConfigAPIKeyEmptyWhenUnset(t *testing.T) {
	// Arrange
	setRequiredAuthEnv(t)
	t.Setenv("PLOT_API_KEY", "")

	// Act
	cfg, err := LoadConfig()
	// Assert
	require.NoError(t, err)
	require.Empty(t, cfg.APIKey)
}

func TestLoadConfigRequiresAuthCredentials(t *testing.T) {
	// Arrange
	t.Setenv("PLOT_USERNAME", "")
	t.Setenv("PLOT_PASSWORD", "secret")
	t.Setenv("PLOT_JWT_SECRET", "jwt")

	// Act & Assert
	_, err := LoadConfig()
	require.Error(t, err)

	t.Setenv("PLOT_USERNAME", "admin")
	t.Setenv("PLOT_PASSWORD", "")
	_, err = LoadConfig()
	require.Error(t, err)

	t.Setenv("PLOT_PASSWORD", "secret")
	t.Setenv("PLOT_JWT_SECRET", "")
	_, err = LoadConfig()
	require.Error(t, err)
}

func TestLoadConfigInvalidDurationFallsBack(t *testing.T) {
	// Arrange
	setRequiredAuthEnv(t)
	t.Setenv("PLOT_ACCESS_TTL", "nope")
	t.Setenv("PLOT_REFRESH_TTL", "0s")

	// Act
	cfg, err := LoadConfig()
	// Assert
	require.NoError(t, err)
	require.Equal(t, defaultAccessTTL, cfg.Auth.AccessTTL)
	require.Equal(t, defaultRefreshTTL, cfg.Auth.RefreshTTL)
}
