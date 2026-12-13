package http

import (
	"encoding/json"
	"fmt"
	"net/http"
	"time"

	"github.com/gin-gonic/gin"

	"github.com/larb26656/plot/backend/internal/modules/board/domain"
	"github.com/larb26656/plot/backend/internal/platform/pubsub"
)

// pingInterval keeps intermediaries from closing an idle stream.
const pingInterval = 15 * time.Second

// EventsHandler streams board mutations to browsers over Server-Sent
// Events. It consumes the same pub/sub bus the board service publishes to.
type EventsHandler struct {
	bus *pubsub.Bus[domain.Event]
}

// NewEventsHandler builds a handler for the given broadcast bus.
func NewEventsHandler(bus *pubsub.Bus[domain.Event]) *EventsHandler {
	return &EventsHandler{bus: bus}
}

// RegisterEvents mounts GET /events on the given (authenticated) group.
func (h *EventsHandler) RegisterEvents(r *gin.RouterGroup) {
	r.GET("", h.stream)
}

// @Summary Stream Board Events
// @Description Server-Sent Events stream of board mutations. Every event is
// @Description a JSON object with project_id, project_code, task_id,
// @Description task_identifier, kind, actor, via and at; kinds reuse the
// @Description audit action names (plus project_created).
// @Tags Board
// @Produce text/event-stream
// @Success 200 {string} string "text/event-stream; each frame is `data: <json>\\n\\n`, with `: ping` keepalives"
// @Failure 401
// @Router /api/v1/events [get]
func (h *EventsHandler) stream(c *gin.Context) {
	sub := h.bus.Subscribe()
	defer sub.Close()

	c.Header("Content-Type", "text/event-stream")
	c.Header("Cache-Control", "no-cache")
	c.Header("X-Accel-Buffering", "no")
	c.Status(http.StatusOK)
	// Gin's writer implements http.Flusher; flush the headers now so the
	// browser starts the stream before the first event arrives.
	c.Writer.Flush()

	ping := time.NewTicker(pingInterval)
	defer ping.Stop()
	for {
		select {
		case <-c.Request.Context().Done():
			return
		case <-ping.C:
			if _, err := fmt.Fprint(c.Writer, ": ping\n\n"); err != nil {
				return
			}
			c.Writer.Flush()
		case event := <-sub.Events():
			data, err := json.Marshal(event)
			if err != nil {
				continue
			}
			if _, err := fmt.Fprintf(c.Writer, "data: %s\n\n", data); err != nil {
				return
			}
			c.Writer.Flush()
		}
	}
}
