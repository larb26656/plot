// Package mcp provides Streamable HTTP helpers for MCP integration tests.
package mcp

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/modelcontextprotocol/go-sdk/mcp"
	"github.com/stretchr/testify/require"
)

// Connect serves handler on httptest and returns an MCP client session (no auth).
func Connect(t testing.TB, handler http.Handler) *mcp.ClientSession {
	t.Helper()
	httpServer := httptest.NewServer(handler)
	t.Cleanup(httpServer.Close)
	return ConnectURL(t, httpServer.URL, "")
}

// ConnectURL connects an MCP client to endpoint. When bearerToken is non-empty,
// every request includes Authorization: Bearer <token>.
func ConnectURL(t testing.TB, endpoint, bearerToken string) *mcp.ClientSession {
	t.Helper()
	ctx := context.Background()
	transport := &mcp.StreamableClientTransport{Endpoint: endpoint}
	if bearerToken != "" {
		transport.HTTPClient = &http.Client{
			Transport: &bearerRoundTripper{
				base:  http.DefaultTransport,
				token: bearerToken,
			},
		}
	}
	client := mcp.NewClient(&mcp.Implementation{Name: "test", Version: "v1.0.0"}, nil)
	session, err := client.Connect(ctx, transport, nil)
	require.NoError(t, err)
	t.Cleanup(func() { _ = session.Close() })
	return session
}

type bearerRoundTripper struct {
	base  http.RoundTripper
	token string
}

func (b *bearerRoundTripper) RoundTrip(req *http.Request) (*http.Response, error) {
	cloned := req.Clone(req.Context())
	cloned.Header.Set("Authorization", "Bearer "+b.token)
	return b.base.RoundTrip(cloned)
}

// RequireTool finds a tool by name or fails the test.
func RequireTool(t testing.TB, session *mcp.ClientSession, name string) *mcp.Tool {
	t.Helper()
	tools, err := session.ListTools(context.Background(), nil)
	require.NoError(t, err)
	for _, tool := range tools.Tools {
		if tool.Name == name {
			return tool
		}
	}
	require.FailNowf(t, "tool not found", "expected tool %q among %d tools", name, len(tools.Tools))
	return nil
}

// ToolNames returns the names from ListTools.
func ToolNames(t testing.TB, session *mcp.ClientSession) []string {
	t.Helper()
	tools, err := session.ListTools(context.Background(), nil)
	require.NoError(t, err)
	names := make([]string, 0, len(tools.Tools))
	for _, tool := range tools.Tools {
		names = append(names, tool.Name)
	}
	return names
}

// DecodeOutput unmarshals structured tool content into T.
func DecodeOutput[T any](t testing.TB, result *mcp.CallToolResult) T {
	t.Helper()
	require.NotNil(t, result.StructuredContent)
	raw, err := json.Marshal(result.StructuredContent)
	require.NoError(t, err)
	var out T
	require.NoError(t, json.Unmarshal(raw, &out))
	return out
}

// ErrorText asserts IsError and returns the first text content.
func ErrorText(t testing.TB, result *mcp.CallToolResult) string {
	t.Helper()
	require.True(t, result.IsError)
	require.NotEmpty(t, result.Content)
	text, ok := result.Content[0].(*mcp.TextContent)
	require.True(t, ok)
	return text.Text
}
