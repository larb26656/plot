// Module-level HTTP integration for the Note CRUD handler contract.
package http_test

import (
	"net/http"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"

	noteshttp "github.com/larb26656/plot/backend/internal/modules/notes/adapter/http"
	notessqlite "github.com/larb26656/plot/backend/internal/modules/notes/adapter/sqlite"
	notessvc "github.com/larb26656/plot/backend/internal/modules/notes/service"
	httpx "github.com/larb26656/plot/backend/internal/platform/http"
	"github.com/larb26656/plot/backend/internal/testkit"
)

func TestCreateReturnsCreatedNote(t *testing.T) {
	// Arrange
	router := newNotesRouter(t)

	// Act
	note := testkit.DecodeSuccess[noteData](t, testkit.Request(t, router, http.MethodPost, "/api/v1/notes", map[string]string{
		"title": "First note",
		"body":  "Some text",
	}, http.StatusCreated))

	// Assert
	_, err := uuid.Parse(note.ID)
	require.NoError(t, err)
	require.Equal(t, "First note", note.Title)
	require.Equal(t, "Some text", note.Body)
	require.NotZero(t, note.CreatedAt)
	require.NotZero(t, note.UpdatedAt)
}

func TestCreateRejectsBlankTitle(t *testing.T) {
	// Arrange
	router := newNotesRouter(t)

	// Act
	response := testkit.Request(t, router, http.MethodPost, "/api/v1/notes", map[string]string{
		"title": " ",
	}, http.StatusBadRequest)

	// Assert
	failure := testkit.DecodeFailure(t, response)
	require.Equal(t, "INVALID_NOTE", failure.Code)
}

func TestListReturnsNotesNewestFirst(t *testing.T) {
	// Arrange
	router := newNotesRouter(t)
	first := testkit.DecodeSuccess[noteData](t, testkit.Request(t, router, http.MethodPost, "/api/v1/notes", map[string]string{"title": "First"}, http.StatusCreated))
	time.Sleep(2 * time.Millisecond)
	second := testkit.DecodeSuccess[noteData](t, testkit.Request(t, router, http.MethodPost, "/api/v1/notes", map[string]string{"title": "Second"}, http.StatusCreated))

	// Act
	list := testkit.DecodeSuccess[noteListData](t, testkit.Request(t, router, http.MethodGet, "/api/v1/notes", nil, http.StatusOK))

	// Assert
	require.Len(t, list.Notes, 2)
	require.Equal(t, second.ID, list.Notes[0].ID)
	require.Equal(t, first.ID, list.Notes[1].ID)
}

func TestGetReturnsNoteByID(t *testing.T) {
	// Arrange
	router := newNotesRouter(t)
	created := testkit.DecodeSuccess[noteData](t, testkit.Request(t, router, http.MethodPost, "/api/v1/notes", map[string]string{"title": "Kept"}, http.StatusCreated))

	// Act
	note := testkit.DecodeSuccess[noteData](t, testkit.Request(t, router, http.MethodGet, "/api/v1/notes/"+created.ID, nil, http.StatusOK))

	// Assert
	require.Equal(t, created.ID, note.ID)
	require.Equal(t, "Kept", note.Title)
}

func TestGetMissingNoteReturnsNotFound(t *testing.T) {
	// Arrange
	router := newNotesRouter(t)

	// Act
	response := testkit.Request(t, router, http.MethodGet, "/api/v1/notes/"+uuid.NewString(), nil, http.StatusNotFound)

	// Assert
	failure := testkit.DecodeFailure(t, response)
	require.Equal(t, "NOTE_NOT_FOUND", failure.Code)
}

func TestGetRejectsInvalidID(t *testing.T) {
	// Arrange
	router := newNotesRouter(t)

	// Act
	response := testkit.Request(t, router, http.MethodGet, "/api/v1/notes/not-a-uuid", nil, http.StatusBadRequest)

	// Assert
	failure := testkit.DecodeFailure(t, response)
	require.Equal(t, "INVALID_NOTE", failure.Code)
}

func TestUpdateRewritesNote(t *testing.T) {
	// Arrange
	router := newNotesRouter(t)
	created := testkit.DecodeSuccess[noteData](t, testkit.Request(t, router, http.MethodPost, "/api/v1/notes", map[string]string{"title": "Old"}, http.StatusCreated))

	// Act
	updated := testkit.DecodeSuccess[noteData](t, testkit.Request(t, router, http.MethodPatch, "/api/v1/notes/"+created.ID, map[string]string{
		"title": "New",
		"body":  "text",
	}, http.StatusOK))

	// Assert
	require.Equal(t, created.ID, updated.ID)
	require.Equal(t, "New", updated.Title)
	require.Equal(t, "text", updated.Body)
}

func TestDeleteRemovesNote(t *testing.T) {
	// Arrange
	router := newNotesRouter(t)
	created := testkit.DecodeSuccess[noteData](t, testkit.Request(t, router, http.MethodPost, "/api/v1/notes", map[string]string{"title": "Doomed"}, http.StatusCreated))

	// Act
	testkit.Request(t, router, http.MethodDelete, "/api/v1/notes/"+created.ID, nil, http.StatusNoContent)
	response := testkit.Request(t, router, http.MethodGet, "/api/v1/notes/"+created.ID, nil, http.StatusNotFound)

	// Assert
	failure := testkit.DecodeFailure(t, response)
	require.Equal(t, "NOTE_NOT_FOUND", failure.Code)
}

func newNotesRouter(t *testing.T) http.Handler {
	t.Helper()
	pool := testkit.NewDatabase(t)
	svc := notessvc.New(notessqlite.NewRepository(pool))
	r := httpx.NewRouter()
	noteshttp.NewHandler(svc).RegisterRoutes(r.Group("/api/v1/notes"))
	return r
}

type noteData struct {
	ID        string    `json:"id"`
	Title     string    `json:"title"`
	Body      string    `json:"body"`
	CreatedAt time.Time `json:"created_at"`
	UpdatedAt time.Time `json:"updated_at"`
}

type noteListData struct {
	Notes []noteData `json:"notes"`
}
