package http

import (
	"net/http"

	"github.com/gin-gonic/gin"

	"github.com/larb26656/plot/backend/internal/modules/board/domain"
	"github.com/larb26656/plot/backend/internal/modules/board/service"
	httpx "github.com/larb26656/plot/backend/internal/platform/http"
	"github.com/larb26656/plot/backend/internal/platform/http/middleware"
)

// Handler exposes board Project and Task routes.
type Handler struct {
	svc *service.Service
}

func NewHandler(svc *service.Service) *Handler {
	return &Handler{svc: svc}
}

// RegisterProjects mounts /projects routes on the given group.
func (h *Handler) RegisterProjects(r *gin.RouterGroup) {
	r.GET("", h.listProjects)
	r.POST("", h.createProject)
	r.POST("/:code/tasks", h.createTask)
}

// RegisterTasks mounts /tasks routes on the given group.
func (h *Handler) RegisterTasks(r *gin.RouterGroup) {
	r.GET("", h.listTasks)
	r.GET("/:ref", h.getTask)
	r.PATCH("/:ref", h.patchTask)
	r.GET("/:ref/comments", h.listComments)
	r.POST("/:ref/comments", h.addComment)
	r.GET("/:ref/activity", h.listActivity)
}

// @Summary List Projects
// @Tags Board
// @Produce json
// @Success 200 {object} httpx.SuccessResponse[projectListResponse]
// @Failure 500 {object} httpx.ErrorResponse
// @Router /api/v1/projects [get]
func (h *Handler) listProjects(c *gin.Context) {
	projects, err := h.svc.ListProjects(c.Request.Context())
	if err != nil {
		_ = c.Error(err)
		return
	}
	out := make([]projectResponse, len(projects))
	for i := range projects {
		out[i] = toProjectResponse(&projects[i])
	}
	c.JSON(http.StatusOK, httpx.Success(projectListResponse{Projects: out}))
}

// @Summary Create Project
// @Tags Board
// @Accept json
// @Produce json
// @Param request body createProjectRequest true "Project fields; the code is set once"
// @Success 201 {object} httpx.SuccessResponse[projectResponse]
// @Failure 400 {object} httpx.ErrorResponse
// @Failure 409 {object} httpx.ErrorResponse
// @Router /api/v1/projects [post]
func (h *Handler) createProject(c *gin.Context) {
	var req createProjectRequest
	if !httpx.BindJSON(c, &req) {
		return
	}
	project, err := h.svc.CreateProject(c.Request.Context(), service.CreateProjectInput{
		Code: req.Code, Name: req.Name,
	})
	if err != nil {
		_ = c.Error(err)
		return
	}
	c.JSON(http.StatusCreated, httpx.Success(toProjectResponse(project)))
}

// @Summary Create Task
// @Tags Board
// @Accept json
// @Produce json
// @Param code path string true "Project code"
// @Param request body createTaskRequest true "Task fields"
// @Success 201 {object} httpx.SuccessResponse[taskResponse]
// @Failure 400 {object} httpx.ErrorResponse
// @Failure 404 {object} httpx.ErrorResponse
// @Router /api/v1/projects/{code}/tasks [post]
func (h *Handler) createTask(c *gin.Context) {
	var req createTaskRequest
	if !httpx.BindJSON(c, &req) {
		return
	}
	view, err := h.svc.CreateTask(c.Request.Context(), mutationFromRequest(c), service.CreateTaskInput{
		ProjectCode:     c.Param("code"),
		ParentRef:       req.ParentRef,
		Title:           req.Title,
		Description:     req.Description,
		ExecutionTarget: req.ExecutionTarget,
		BlockedBy:       req.BlockedBy,
	})
	if err != nil {
		_ = c.Error(err)
		return
	}
	c.JSON(http.StatusCreated, httpx.Success(toTaskResponse(*view)))
}

// @Summary List Tasks
// @Tags Board
// @Produce json
// @Param project query string false "Project code or UUID"
// @Param parent query string false "Parent task identifier or UUID"
// @Param status query string false "BACKLOG|TODO|IN_PROGRESS|NEEDS_REVIEW|DONE|NEEDS_INFO|WONTFIX"
// @Param target query string false "HUMAN|AGENT"
// @Param ready query string false "Filter by ready_for_agent (true|false)"
// @Param blocked query string false "Filter by unresolved blockers (true|false)"
// @Param q query string false "Case-insensitive search over identifier, title, description"
// @Success 200 {object} httpx.SuccessResponse[taskListResponse]
// @Failure 400 {object} httpx.ErrorResponse
// @Failure 404 {object} httpx.ErrorResponse
// @Router /api/v1/tasks [get]
func (h *Handler) listTasks(c *gin.Context) {
	var query taskListQuery
	if !httpx.BindQuery(c, &query) {
		return
	}
	taskQuery, err := toTaskQuery(query)
	if err != nil {
		_ = c.Error(domain.ErrInvalidTask.New("filter value must be true or false"))
		return
	}
	views, err := h.svc.ListTasks(c.Request.Context(), taskQuery)
	if err != nil {
		_ = c.Error(err)
		return
	}
	out := make([]taskResponse, len(views))
	for i := range views {
		out[i] = toTaskResponse(views[i])
	}
	c.JSON(http.StatusOK, httpx.Success(taskListResponse{Tasks: out}))
}

// @Summary Get Task
// @Tags Board
// @Produce json
// @Param ref path string true "Task identifier (PLOT-4) or UUID"
// @Success 200 {object} httpx.SuccessResponse[taskDetailResponse]
// @Failure 400 {object} httpx.ErrorResponse
// @Failure 404 {object} httpx.ErrorResponse
// @Router /api/v1/tasks/{ref} [get]
func (h *Handler) getTask(c *gin.Context) {
	view, err := h.svc.GetTask(c.Request.Context(), c.Param("ref"))
	if err != nil {
		_ = c.Error(err)
		return
	}
	c.JSON(http.StatusOK, httpx.Success(toTaskDetailResponse(view)))
}

// @Summary Update Task
// @Tags Board
// @Accept json
// @Produce json
// @Param ref path string true "Task identifier (PLOT-4) or UUID"
// @Param request body patchTaskRequest true "Task fields to change; the identifier is immutable"
// @Success 200 {object} httpx.SuccessResponse[taskResponse]
// @Failure 400 {object} httpx.ErrorResponse
// @Failure 404 {object} httpx.ErrorResponse
// @Router /api/v1/tasks/{ref} [patch]
func (h *Handler) patchTask(c *gin.Context) {
	var req patchTaskRequest
	if !httpx.BindJSON(c, &req) {
		return
	}
	var in service.PatchTaskInput
	if req.Title != nil {
		in.Title = req.Title
	}
	if req.Description != nil {
		in.Description = req.Description
	}
	if req.Status != nil {
		in.Status = req.Status
	}
	if req.ExecutionTarget != nil {
		in.ExecutionTarget = req.ExecutionTarget
	}
	if req.ParentRef != nil {
		in.ParentRef = req.ParentRef
	}
	if req.ReadyForAgent != nil {
		in.ReadyForAgent = req.ReadyForAgent
	}
	if req.BlockedBy != nil {
		in.BlockedBy = *req.BlockedBy
	}
	view, err := h.svc.PatchTask(c.Request.Context(), mutationFromRequest(c), c.Param("ref"), in)
	if err != nil {
		_ = c.Error(err)
		return
	}
	c.JSON(http.StatusOK, httpx.Success(toTaskResponse(*view)))
}

// mutationFromRequest maps the authenticated credential to the mutation
// identity: API key = agent, JWT (or unknown credential) = human, and the
// REST surface is always WEB_UI.
func mutationFromRequest(c *gin.Context) service.Mutation {
	actor := domain.ActorHuman
	if middleware.Credential(c) == middleware.CredentialAPIKey {
		actor = domain.ActorAgent
	}
	return service.Mutation{Actor: actor, Via: domain.ViaWebUI}
}

// @Summary List Task Comments
// @Tags Board
// @Produce json
// @Param ref path string true "Task identifier (PLOT-4) or UUID"
// @Success 200 {object} httpx.SuccessResponse[commentListResponse]
// @Failure 400 {object} httpx.ErrorResponse
// @Failure 404 {object} httpx.ErrorResponse
// @Router /api/v1/tasks/{ref}/comments [get]
func (h *Handler) listComments(c *gin.Context) {
	comments, err := h.svc.ListComments(c.Request.Context(), c.Param("ref"))
	if err != nil {
		_ = c.Error(err)
		return
	}
	out := make([]commentResponse, len(comments))
	for i := range comments {
		out[i] = toCommentResponse(&comments[i])
	}
	c.JSON(http.StatusOK, httpx.Success(commentListResponse{Comments: out}))
}

// @Summary Add Task Comment
// @Tags Board
// @Accept json
// @Produce json
// @Param ref path string true "Task identifier (PLOT-4) or UUID"
// @Param request body createCommentRequest true "Comment body (Markdown)"
// @Success 201 {object} httpx.SuccessResponse[commentResponse]
// @Failure 400 {object} httpx.ErrorResponse
// @Failure 404 {object} httpx.ErrorResponse
// @Router /api/v1/tasks/{ref}/comments [post]
func (h *Handler) addComment(c *gin.Context) {
	var req createCommentRequest
	if !httpx.BindJSON(c, &req) {
		return
	}
	comment, err := h.svc.AddComment(c.Request.Context(), mutationFromRequest(c), c.Param("ref"), req.Body)
	if err != nil {
		_ = c.Error(err)
		return
	}
	c.JSON(http.StatusCreated, httpx.Success(toCommentResponse(comment)))
}

// @Summary List Task Activity
// @Tags Board
// @Produce json
// @Param ref path string true "Task identifier (PLOT-4) or UUID"
// @Success 200 {object} httpx.SuccessResponse[activityResponse]
// @Failure 400 {object} httpx.ErrorResponse
// @Failure 404 {object} httpx.ErrorResponse
// @Router /api/v1/tasks/{ref}/activity [get]
func (h *Handler) listActivity(c *gin.Context) {
	items, err := h.svc.ListActivity(c.Request.Context(), c.Param("ref"))
	if err != nil {
		_ = c.Error(err)
		return
	}
	c.JSON(http.StatusOK, httpx.Success(activityResponse{Events: toActivityResponse(items)}))
}
