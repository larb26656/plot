package bootstrap

import (
	"context"
	"fmt"
	"log/slog"
	"net/http"
	"reflect"
	"strings"
	"sync"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/gin-gonic/gin/binding"
	"github.com/go-playground/validator/v10"

	authhttp "github.com/larb26656/plot/backend/internal/modules/auth/adapter/http"
	authsqlite "github.com/larb26656/plot/backend/internal/modules/auth/adapter/sqlite"
	authsvc "github.com/larb26656/plot/backend/internal/modules/auth/service"
	boardhttp "github.com/larb26656/plot/backend/internal/modules/board/adapter/http"
	boardmcp "github.com/larb26656/plot/backend/internal/modules/board/adapter/mcp"
	boardsqlite "github.com/larb26656/plot/backend/internal/modules/board/adapter/sqlite"
	boarddomain "github.com/larb26656/plot/backend/internal/modules/board/domain"
	boardsvc "github.com/larb26656/plot/backend/internal/modules/board/service"
	noteshttp "github.com/larb26656/plot/backend/internal/modules/notes/adapter/http"
	notessqlite "github.com/larb26656/plot/backend/internal/modules/notes/adapter/sqlite"
	notessvc "github.com/larb26656/plot/backend/internal/modules/notes/service"
	"github.com/larb26656/plot/backend/internal/platform/apidocs"
	"github.com/larb26656/plot/backend/internal/platform/database"
	httpx "github.com/larb26656/plot/backend/internal/platform/http"
	"github.com/larb26656/plot/backend/internal/platform/http/middleware"
	"github.com/larb26656/plot/backend/internal/platform/pubsub"
)

// App owns the process-wide dependencies of the running API.
type App struct {
	Pool   *database.Pool
	Router *gin.Engine
}

var configureJSONValidator sync.Once

func New(ctx context.Context) (*App, error) {
	cfg, err := LoadConfig()
	if err != nil {
		return nil, err
	}
	return NewWithConfig(ctx, cfg)
}

func NewWithConfig(ctx context.Context, cfg Config) (*App, error) {
	pool, err := database.NewPool(ctx, cfg.DatabasePath)
	if err != nil {
		return nil, err
	}

	configureJSONValidator.Do(func() {
		if v, ok := binding.Validator.Engine().(*validator.Validate); ok {
			v.RegisterTagNameFunc(func(field reflect.StructField) string {
				name := strings.SplitN(field.Tag.Get("json"), ",", 2)[0]
				if name == "-" {
					return ""
				}
				return name
			})
		}
	})

	authService := authsvc.New(authsqlite.NewRepository(pool), pool, authsvc.Config{
		Username:   cfg.Auth.Username,
		Password:   cfg.Auth.Password,
		JWTSecret:  cfg.Auth.JWTSecret,
		AccessTTL:  cfg.Auth.AccessTTL,
		RefreshTTL: cfg.Auth.RefreshTTL,
	})

	boardRepository := boardsqlite.NewRepository(pool)
	boardEvents := pubsub.NewBus[boarddomain.Event]()
	boardService := boardsvc.New(boardRepository, boardRepository, boardRepository, pool, boardEvents)
	notesService := notessvc.New(notessqlite.NewRepository(pool))

	r := httpx.NewRouter()
	httpx.ServeWeb(r, cfg.WebRoot)
	apidocs.Register(r)

	r.GET("/healthz", health)

	api := r.Group("/api/v1")
	authhttp.NewHandler(authService).RegisterRoutes(api.Group("/auth"))

	protected := api.Group("")
	protected.Use(middleware.Authenticate(cfg.Auth.JWTSecret, cfg.APIKey))

	boardhttp.NewHandler(boardService).RegisterProjects(protected.Group("/projects"))
	boardhttp.NewHandler(boardService).RegisterTasks(protected.Group("/tasks"))
	boardhttp.NewEventsHandler(boardEvents).RegisterEvents(protected.Group("/events"))
	noteshttp.NewHandler(notesService).RegisterRoutes(protected.Group("/notes"))

	// The MCP endpoint is closed completely unless an API key is configured:
	// without one there is no way to authenticate an agent, so /mcp is never
	// mounted.
	if cfg.APIKey != "" {
		mcpServer := boardmcp.NewServer()
		boardmcp.RegisterTools(mcpServer, boardService)
		r.Any("/mcp", middleware.Authenticate(cfg.Auth.JWTSecret, cfg.APIKey),
			gin.WrapH(boardmcp.NewStreamableHandler(mcpServer)))
	} else {
		slog.Info("PLOT_API_KEY is not set; /mcp is not mounted")
	}

	return &App{Pool: pool, Router: r}, nil
}

func (a *App) Close() {
	if a.Pool != nil {
		if err := a.Pool.Close(); err != nil {
			slog.Error("close database pool", "error", err)
		}
	}
}

func Run(ctx context.Context) error {
	cfg, err := LoadConfig()
	if err != nil {
		return err
	}

	app, err := NewWithConfig(ctx, cfg)
	if err != nil {
		return err
	}
	defer app.Close()

	srv := &http.Server{Addr: cfg.HTTPAddr, Handler: app.Router}
	errCh := make(chan error, 1)
	go func() {
		fmt.Println("listening on", cfg.HTTPAddr)
		errCh <- srv.ListenAndServe()
	}()

	select {
	case <-ctx.Done():
		shutdownCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		_ = srv.Shutdown(shutdownCtx)
		err := <-errCh
		if err == nil || err == http.ErrServerClosed {
			return nil
		}
		return err
	case err := <-errCh:
		if err == http.ErrServerClosed {
			return nil
		}
		return err
	}
}

// @Summary Health check
// @Tags Health
// @Produce json
// @Success 200 {object} healthResponse
// @Router /healthz [get]
func health(c *gin.Context) { c.JSON(http.StatusOK, healthResponse{Status: "ok"}) }

type healthResponse struct {
	Status string `json:"status"`
}
