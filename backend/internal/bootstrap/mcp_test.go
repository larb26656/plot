package bootstrap_test

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/modelcontextprotocol/go-sdk/mcp"
	"github.com/stretchr/testify/require"

	mcptest "github.com/larb26656/plot/backend/internal/testkit/mcp"
)

func TestMCPExposesBoardToolsBehindTheAPIKey(t *testing.T) {
	// Arrange
	app := newTestApp(t, "mcp-secret")
	defer app.Close()
	httpServer := httptest.NewServer(app.Router)
	t.Cleanup(httpServer.Close)
	session := mcptest.ConnectURL(t, httpServer.URL+"/mcp", "mcp-secret")

	// Act
	names := mcptest.ToolNames(t, session)

	// Assert
	require.ElementsMatch(t, []string{
		"list_projects", "list_tasks", "get_task",
		"create_task", "update_task", "add_comment",
	}, names)
}

func TestMCPRequiresBearer(t *testing.T) {
	// Arrange
	app := newTestApp(t, "mcp-secret")
	defer app.Close()
	req := httptest.NewRequest(http.MethodPost, "/mcp", nil)

	// Act
	recorder := httptest.NewRecorder()
	app.Router.ServeHTTP(recorder, req)

	// Assert
	require.Equal(t, http.StatusUnauthorized, recorder.Code)
}

func TestMCPRefusesToMountWithoutAPIKey(t *testing.T) {
	// Arrange: no API key configured — the endpoint must be closed completely.
	app := newTestApp(t, "")
	defer app.Close()
	httpServer := httptest.NewServer(app.Router)
	t.Cleanup(httpServer.Close)
	client := mcp.NewClient(&mcp.Implementation{Name: "test", Version: "v1.0.0"}, nil)
	transport := &mcp.StreamableClientTransport{Endpoint: httpServer.URL + "/mcp"}

	// Act
	_, err := client.Connect(t.Context(), transport, nil)

	// Assert
	require.Error(t, err)
}
