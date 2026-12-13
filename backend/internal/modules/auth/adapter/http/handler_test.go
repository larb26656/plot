// Module-level HTTP integration for login, refresh, and logout handler contracts.
// These routes are public; no auth middleware is mounted here on an isolated database.
// Protected API routes that require JWT or API key are covered in bootstrap tests (e.g. api_key_test.go).
package http_test

import (
	"net/http"
	"testing"
	"time"

	authhttp "github.com/larb26656/plot/backend/internal/modules/auth/adapter/http"
	authsqlite "github.com/larb26656/plot/backend/internal/modules/auth/adapter/sqlite"
	"github.com/larb26656/plot/backend/internal/modules/auth/domain"
	"github.com/larb26656/plot/backend/internal/modules/auth/service"
	httpx "github.com/larb26656/plot/backend/internal/platform/http"
	"github.com/larb26656/plot/backend/internal/testkit"
	"github.com/stretchr/testify/require"
)

func TestLoginReturnsBearerTokens(t *testing.T) {
	// Arrange
	router := newAuthRouter(t)

	// Act
	tokens := testkit.DecodeSuccess[tokenData](t, testkit.Request(t, router, http.MethodPost, "/api/v1/auth/login", map[string]string{
		"username": "admin",
		"password": "secret",
	}, http.StatusOK))

	// Assert
	require.NotEmpty(t, tokens.AccessToken)
	require.NotEmpty(t, tokens.RefreshToken)
	require.Equal(t, "Bearer", tokens.TokenType)
	require.Equal(t, int64(900), tokens.ExpiresIn)
}

func TestLoginRejectsInvalidCredentials(t *testing.T) {
	// Arrange
	router := newAuthRouter(t)

	// Act
	failure := testkit.DecodeFailure(t, testkit.Request(t, router, http.MethodPost, "/api/v1/auth/login", map[string]string{
		"username": "admin",
		"password": "wrong",
	}, http.StatusUnauthorized))

	// Assert
	require.Equal(t, domain.ErrInvalidCredentials.Code, failure.Code)
}

func TestLoginRejectsMissingCredentials(t *testing.T) {
	// Arrange
	router := newAuthRouter(t)

	// Act
	failure := testkit.DecodeFailure(t, testkit.Request(t, router, http.MethodPost, "/api/v1/auth/login", map[string]string{
		"username": "admin",
	}, http.StatusBadRequest))

	// Assert
	require.Equal(t, "VALIDATION", failure.Code)
}

func TestLoginRejectsMalformedJSON(t *testing.T) {
	// Arrange
	router := newAuthRouter(t)

	// Act
	failure := testkit.DecodeFailure(t, testkit.Request(t, router, http.MethodPost, "/api/v1/auth/login", "{", http.StatusBadRequest))

	// Assert
	require.Equal(t, "VALIDATION", failure.Code)
}

func TestRefreshRotatesTokens(t *testing.T) {
	// Arrange
	router := newAuthRouter(t)
	first := testkit.DecodeSuccess[tokenData](t, testkit.Request(t, router, http.MethodPost, "/api/v1/auth/login", map[string]string{
		"username": "admin",
		"password": "secret",
	}, http.StatusOK))

	// Act
	rotated := testkit.DecodeSuccess[tokenData](t, testkit.Request(t, router, http.MethodPost, "/api/v1/auth/refresh", map[string]string{
		"refresh_token": first.RefreshToken,
	}, http.StatusOK))

	// Assert
	require.NotEqual(t, first.RefreshToken, rotated.RefreshToken)
	require.NotEmpty(t, rotated.AccessToken)
}

func TestRefreshRejectsInvalidToken(t *testing.T) {
	// Arrange
	router := newAuthRouter(t)

	// Act
	failure := testkit.DecodeFailure(t, testkit.Request(t, router, http.MethodPost, "/api/v1/auth/refresh", map[string]string{
		"refresh_token": "not-a-real-token",
	}, http.StatusUnauthorized))

	// Assert
	require.Equal(t, domain.ErrInvalidRefresh.Code, failure.Code)
}

func TestLogoutThenRefreshIsUnauthorized(t *testing.T) {
	// Arrange
	router := newAuthRouter(t)
	tokens := testkit.DecodeSuccess[tokenData](t, testkit.Request(t, router, http.MethodPost, "/api/v1/auth/login", map[string]string{
		"username": "admin",
		"password": "secret",
	}, http.StatusOK))
	rotated := testkit.DecodeSuccess[tokenData](t, testkit.Request(t, router, http.MethodPost, "/api/v1/auth/refresh", map[string]string{
		"refresh_token": tokens.RefreshToken,
	}, http.StatusOK))

	// Act: logout
	logoutBody := map[string]string{"refresh_token": rotated.RefreshToken}
	testkit.DecodeSuccess[logoutData](t, testkit.Request(t, router, http.MethodPost, "/api/v1/auth/logout", logoutBody, http.StatusOK))
	failure := testkit.DecodeFailure(t, testkit.Request(t, router, http.MethodPost, "/api/v1/auth/refresh", logoutBody, http.StatusUnauthorized))

	// Assert
	require.Equal(t, domain.ErrInvalidRefresh.Code, failure.Code)
}

func newAuthRouter(t *testing.T) http.Handler {
	t.Helper()
	pool := testkit.NewDatabase(t)
	svc := service.New(authsqlite.NewRepository(pool), pool, service.Config{
		Username:   "admin",
		Password:   "secret",
		JWTSecret:  "jwt-test-secret",
		AccessTTL:  15 * time.Minute,
		RefreshTTL: 7 * 24 * time.Hour,
	})
	router := httpx.NewRouter()
	authhttp.NewHandler(svc).RegisterRoutes(router.Group("/api/v1/auth"))
	return router
}

type tokenData struct {
	AccessToken  string `json:"access_token"`
	RefreshToken string `json:"refresh_token"`
	ExpiresIn    int64  `json:"expires_in"`
	TokenType    string `json:"token_type"`
}

type logoutData struct {
	OK bool `json:"ok"`
}
