package bootstrap_test

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"testing"
	"time"

	"github.com/larb26656/plot/backend/internal/bootstrap"
	"github.com/larb26656/plot/backend/internal/platform/database"
	"github.com/larb26656/plot/backend/internal/testkit"
	"github.com/stretchr/testify/require"
)

func TestAPIRoutesRejectMissingBearer(t *testing.T) {
	// Arrange
	app := newTestApp(t, "test-secret")
	defer app.Close()

	// Act
	recorder := httptest.NewRecorder()
	app.Router.ServeHTTP(recorder, httptest.NewRequest(http.MethodGet, "/api/v1/projects", nil))

	// Assert
	require.Equal(t, http.StatusUnauthorized, recorder.Code)
}

func TestAPIRoutesAllowMatchingAPIKey(t *testing.T) {
	// Arrange
	app := newTestApp(t, "test-secret")
	defer app.Close()
	req := httptest.NewRequest(http.MethodGet, "/api/v1/projects", nil)
	req.Header.Set("Authorization", "Bearer test-secret")

	// Act
	recorder := httptest.NewRecorder()
	app.Router.ServeHTTP(recorder, req)

	// Assert
	require.Equal(t, http.StatusOK, recorder.Code)
}

func TestAPIRoutesAllowJWTFromLogin(t *testing.T) {
	// Arrange
	app := newTestApp(t, "")
	defer app.Close()
	access := loginAccessToken(t, app)

	req := httptest.NewRequest(http.MethodGet, "/api/v1/projects", nil)
	req.Header.Set("Authorization", "Bearer "+access)

	// Act
	recorder := httptest.NewRecorder()
	app.Router.ServeHTTP(recorder, req)

	// Assert
	require.Equal(t, http.StatusOK, recorder.Code)
}

func TestAuthLoginIsPublic(t *testing.T) {
	// Arrange
	app := newTestApp(t, "test-secret")
	defer app.Close()

	// Act
	body, err := json.Marshal(map[string]string{
		"username": "admin",
		"password": "secret",
	})
	require.NoError(t, err)
	recorder := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodPost, "/api/v1/auth/login", bytes.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	app.Router.ServeHTTP(recorder, req)

	// Assert
	require.Equal(t, http.StatusOK, recorder.Code)
}

func TestHealthzStaysOpenWhenAuthConfigured(t *testing.T) {
	// Arrange
	app := newTestApp(t, "test-secret")
	defer app.Close()

	// Act
	recorder := httptest.NewRecorder()
	app.Router.ServeHTTP(recorder, httptest.NewRequest(http.MethodGet, "/healthz", nil))

	// Assert
	require.Equal(t, http.StatusOK, recorder.Code)
}

func TestAPIRoutesRequireJWTWhenAPIKeyEmpty(t *testing.T) {
	// Arrange
	app := newTestApp(t, "")
	defer app.Close()

	// Act
	recorder := httptest.NewRecorder()
	app.Router.ServeHTTP(recorder, httptest.NewRequest(http.MethodGet, "/api/v1/projects", nil))

	// Assert
	require.Equal(t, http.StatusUnauthorized, recorder.Code)
}

func loginAccessToken(t *testing.T, app *bootstrap.App) string {
	t.Helper()
	body, err := json.Marshal(map[string]string{
		"username": "admin",
		"password": "secret",
	})
	require.NoError(t, err)
	recorder := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodPost, "/api/v1/auth/login", bytes.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	app.Router.ServeHTTP(recorder, req)
	require.Equal(t, http.StatusOK, recorder.Code)

	var envelope struct {
		Success bool `json:"success"`
		Data    struct {
			AccessToken string `json:"access_token"`
		} `json:"data"`
	}
	require.NoError(t, json.Unmarshal(recorder.Body.Bytes(), &envelope))
	require.True(t, envelope.Success)
	require.NotEmpty(t, envelope.Data.AccessToken)
	return envelope.Data.AccessToken
}

func newTestApp(t *testing.T, apiKey string) *bootstrap.App {
	t.Helper()
	dbPath := filepath.Join(t.TempDir(), "test.db")
	seed, err := database.NewPool(context.Background(), dbPath)
	require.NoError(t, err)
	testkit.Migrate(t, seed.DB)
	require.NoError(t, seed.Close())

	ctx, cancel := context.WithCancel(context.Background())
	t.Cleanup(cancel)

	app, err := bootstrap.NewWithConfig(ctx, bootstrap.Config{
		DatabasePath: dbPath,
		HTTPAddr:     ":0",
		APIKey:       apiKey,
		Auth: bootstrap.AuthConfig{
			Username:   "admin",
			Password:   "secret",
			JWTSecret:  "jwt-test-secret",
			AccessTTL:  15 * time.Minute,
			RefreshTTL: 7 * 24 * time.Hour,
		},
	})
	require.NoError(t, err)
	return app
}

func TestCommentAuthorFollowsCredential(t *testing.T) {
	// Arrange
	app := newTestApp(t, "test-secret")
	defer app.Close()
	authed := func(method, path string, body io.Reader, token string) *httptest.ResponseRecorder {
		t.Helper()
		req := httptest.NewRequest(method, path, body)
		if body != nil {
			req.Header.Set("Content-Type", "application/json")
		}
		req.Header.Set("Authorization", "Bearer "+token)
		recorder := httptest.NewRecorder()
		app.Router.ServeHTTP(recorder, req)
		return recorder
	}

	// An agent (API key) creates a project and task, then comments.
	require.Equal(t, http.StatusCreated, authed(http.MethodPost, "/api/v1/projects",
		bytes.NewBufferString(`{"code":"PLOT","name":"Plot"}`), "test-secret").Code)
	require.Equal(t, http.StatusCreated, authed(http.MethodPost, "/api/v1/projects/PLOT/tasks",
		bytes.NewBufferString(`{"title":"Work"}`), "test-secret").Code)

	// Act
	agentComment := authed(http.MethodPost, "/api/v1/tasks/PLOT-1/comments",
		bytes.NewBufferString(`{"body":"from agent"}`), "test-secret")
	humanComment := authed(http.MethodPost, "/api/v1/tasks/PLOT-1/comments",
		bytes.NewBufferString(`{"body":"from human"}`), loginAccessToken(t, app))

	// Assert
	var envelope struct {
		Success bool `json:"success"`
		Data    struct {
			Author string `json:"author"`
			Body   string `json:"body"`
		} `json:"data"`
	}
	require.Equal(t, http.StatusCreated, agentComment.Code)
	require.NoError(t, json.Unmarshal(agentComment.Body.Bytes(), &envelope))
	require.Equal(t, "AGENT", envelope.Data.Author)
	require.Equal(t, "from agent", envelope.Data.Body)

	require.Equal(t, http.StatusCreated, humanComment.Code)
	require.NoError(t, json.Unmarshal(humanComment.Body.Bytes(), &envelope))
	require.Equal(t, "HUMAN", envelope.Data.Author)
	require.Equal(t, "from human", envelope.Data.Body)
}
