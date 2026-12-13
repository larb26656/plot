package http

import (
	"net/http"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"

	"github.com/larb26656/plot/backend/internal/modules/notes/domain"
	"github.com/larb26656/plot/backend/internal/modules/notes/service"
	httpx "github.com/larb26656/plot/backend/internal/platform/http"
)

// Handler exposes Note CRUD routes.
type Handler struct {
	svc *service.Service
}

func NewHandler(svc *service.Service) *Handler {
	return &Handler{svc: svc}
}

func (h *Handler) RegisterRoutes(r *gin.RouterGroup) {
	r.GET("", h.list)
	r.POST("", h.create)
	r.GET("/:id", h.get)
	r.PATCH("/:id", h.update)
	r.DELETE("/:id", h.delete)
}

// @Summary List Notes
// @Tags Notes
// @Produce json
// @Success 200 {object} httpx.SuccessResponse[noteListResponse]
// @Failure 500 {object} httpx.ErrorResponse
// @Router /api/v1/notes [get]
func (h *Handler) list(c *gin.Context) {
	notes, err := h.svc.List(c.Request.Context())
	if err != nil {
		_ = c.Error(err)
		return
	}
	out := make([]noteResponse, len(notes))
	for i := range notes {
		out[i] = toNoteResponse(&notes[i])
	}
	c.JSON(http.StatusOK, httpx.Success(noteListResponse{Notes: out}))
}

// @Summary Create Note
// @Tags Notes
// @Accept json
// @Produce json
// @Param request body noteRequest true "Note fields"
// @Success 201 {object} httpx.SuccessResponse[noteResponse]
// @Failure 400 {object} httpx.ErrorResponse
// @Failure 500 {object} httpx.ErrorResponse
// @Router /api/v1/notes [post]
func (h *Handler) create(c *gin.Context) {
	req, ok := bindNote(c)
	if !ok {
		return
	}
	note, err := h.svc.Create(c.Request.Context(), service.NoteInput{Title: req.Title, Body: req.Body})
	if err != nil {
		_ = c.Error(err)
		return
	}
	c.JSON(http.StatusCreated, httpx.Success(toNoteResponse(note)))
}

// @Summary Get Note
// @Tags Notes
// @Produce json
// @Param id path string true "Note ID"
// @Success 200 {object} httpx.SuccessResponse[noteResponse]
// @Failure 400 {object} httpx.ErrorResponse
// @Failure 404 {object} httpx.ErrorResponse
// @Router /api/v1/notes/{id} [get]
func (h *Handler) get(c *gin.Context) {
	id, ok := noteID(c)
	if !ok {
		return
	}
	note, err := h.svc.Get(c.Request.Context(), id)
	if err != nil {
		_ = c.Error(err)
		return
	}
	c.JSON(http.StatusOK, httpx.Success(toNoteResponse(note)))
}

// @Summary Update Note
// @Tags Notes
// @Accept json
// @Produce json
// @Param id path string true "Note ID"
// @Param request body noteRequest true "Note fields"
// @Success 200 {object} httpx.SuccessResponse[noteResponse]
// @Failure 400 {object} httpx.ErrorResponse
// @Failure 404 {object} httpx.ErrorResponse
// @Router /api/v1/notes/{id} [patch]
func (h *Handler) update(c *gin.Context) {
	id, ok := noteID(c)
	if !ok {
		return
	}
	req, ok := bindNote(c)
	if !ok {
		return
	}
	note, err := h.svc.Update(c.Request.Context(), id, service.NoteInput{Title: req.Title, Body: req.Body})
	if err != nil {
		_ = c.Error(err)
		return
	}
	c.JSON(http.StatusOK, httpx.Success(toNoteResponse(note)))
}

// @Summary Delete Note
// @Tags Notes
// @Param id path string true "Note ID"
// @Success 204
// @Failure 400 {object} httpx.ErrorResponse
// @Failure 404 {object} httpx.ErrorResponse
// @Router /api/v1/notes/{id} [delete]
func (h *Handler) delete(c *gin.Context) {
	id, ok := noteID(c)
	if !ok {
		return
	}
	if err := h.svc.Delete(c.Request.Context(), id); err != nil {
		_ = c.Error(err)
		return
	}
	c.Status(http.StatusNoContent)
}

func bindNote(c *gin.Context) (noteRequest, bool) {
	var req noteRequest
	if !httpx.BindJSON(c, &req) {
		return req, false
	}
	return req, true
}

func noteID(c *gin.Context) (uuid.UUID, bool) {
	id, err := uuid.Parse(c.Param("id"))
	if err != nil {
		_ = c.Error(domain.ErrInvalidNote.New("invalid note id"))
		return uuid.Nil, false
	}
	return id, true
}
