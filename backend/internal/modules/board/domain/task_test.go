package domain

import (
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"

	"github.com/larb26656/plot/backend/internal/platform/apperr"
)

func TestParseStatusAcceptsTheSevenStates(t *testing.T) {
	for _, status := range Statuses() {
		// Act
		parsed, err := ParseStatus(string(status))

		// Assert
		require.NoError(t, err)
		require.Equal(t, status, parsed)
	}
}

func TestParseStatusRejectsUnknownValue(t *testing.T) {
	// Act
	_, err := ParseStatus("IN_REVIEW")

	// Assert
	require.Error(t, err)
}

func TestClosedStatusesStopBlocking(t *testing.T) {
	require.True(t, StatusDone.Closed())
	require.True(t, StatusWontfix.Closed())
	require.False(t, StatusNeedsInfo.Closed())
}

func TestNewTaskAppliesDefaults(t *testing.T) {
	// Arrange
	now := time.Date(2026, 12, 10, 9, 0, 0, 0, time.UTC)
	project := uuid.New()

	// Act
	task := NewTask(project, 7, "PLOT-7", "Title", "Desc", TargetAgent, now)

	// Assert
	require.Equal(t, StatusBacklog, task.Status)
	require.Equal(t, TargetAgent, task.ExecutionTarget)
	require.False(t, task.ReadyForAgent)
	require.Equal(t, "PLOT-7", task.Identifier)
	require.Nil(t, task.ParentID)
}

func TestSetReadyForAgentOnlyAllowsAgentTasks(t *testing.T) {
	// Arrange
	task := NewTask(uuid.New(), 1, "PLOT-1", "Human", "", TargetHuman, time.Now())

	// Act
	err := task.SetReadyForAgent(true, time.Now())

	// Assert
	require.Error(t, err)
	require.False(t, task.ReadyForAgent)
}

func TestSetExecutionTargetToHumanClearsReadiness(t *testing.T) {
	// Arrange
	task := NewTask(uuid.New(), 1, "PLOT-1", "Agent", "", TargetAgent, time.Now())
	require.NoError(t, task.SetReadyForAgent(true, time.Now()))

	// Act
	task.SetExecutionTarget(TargetHuman, time.Now())

	// Assert
	require.False(t, task.ReadyForAgent)
}

func TestValidateParentChainEnforcesDepth(t *testing.T) {
	// Arrange
	project := uuid.New()
	top := NewTask(project, 1, "PLOT-1", "Top", "", TargetHuman, time.Now())
	task := NewTask(project, 2, "PLOT-2", "Task", "", TargetHuman, time.Now())

	// Act
	err := ValidateParentChain(project, &task.ID, top, 3, 1)

	// Assert
	var failure *apperr.AppError
	require.ErrorAs(t, err, &failure)
	require.Equal(t, ErrTaskDepth.Code, failure.Code)
}
