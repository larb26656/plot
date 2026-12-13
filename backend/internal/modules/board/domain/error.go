package domain

import (
	"github.com/larb26656/plot/backend/internal/platform/apperr"
)

// ErrProjectNotFound identifies a missing Project.
var ErrProjectNotFound = apperr.Definition{Kind: apperr.KindNotFound, Code: "PROJECT_NOT_FOUND"}

// ErrProjectCodeTaken identifies a Project code that already exists.
var ErrProjectCodeTaken = apperr.Definition{Kind: apperr.KindConflict, Code: "PROJECT_CODE_TAKEN"}

// ErrInvalidProject identifies a Project payload that fails validation.
var ErrInvalidProject = apperr.Definition{Kind: apperr.KindInvalid, Code: "INVALID_PROJECT"}

// ErrTaskNotFound identifies a missing Task.
var ErrTaskNotFound = apperr.Definition{Kind: apperr.KindNotFound, Code: "TASK_NOT_FOUND"}

// ErrInvalidTask identifies a Task payload or change that fails validation.
var ErrInvalidTask = apperr.Definition{Kind: apperr.KindInvalid, Code: "INVALID_TASK"}

// ErrTaskCycle identifies a re-parent that would create a parent cycle.
var ErrTaskCycle = apperr.Definition{Kind: apperr.KindInvalid, Code: "TASK_CYCLE"}

// ErrTaskDepth identifies a parent change that would exceed three nesting levels.
var ErrTaskDepth = apperr.Definition{Kind: apperr.KindInvalid, Code: "TASK_DEPTH"}

// ErrBlockerNotFound identifies a referenced blocker Task that is missing.
var ErrBlockerNotFound = apperr.Definition{Kind: apperr.KindNotFound, Code: "BLOCKER_NOT_FOUND"}

// ErrHumanOnlyChange identifies a mutation that only a human caller may
// perform: closing a task (DONE/WONTFIX) or approving agent readiness.
// ADR-0013 gives agents no authority over the human-only board gates.
var ErrHumanOnlyChange = apperr.Definition{Kind: apperr.KindForbidden, Code: "HUMAN_ONLY_CHANGE"}

// ErrInvalidComment identifies a Comment payload that fails validation.
var ErrInvalidComment = apperr.Definition{Kind: apperr.KindInvalid, Code: "INVALID_COMMENT"}

// ErrTaskIdentifierTaken identifies a Task identifier that already exists
// within its Project.
var ErrTaskIdentifierTaken = apperr.Definition{Kind: apperr.KindConflict, Code: "TASK_IDENTIFIER_TAKEN"}
