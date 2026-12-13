package domain

import "github.com/larb26656/plot/backend/internal/platform/apperr"

// ErrNoteNotFound identifies a missing Note.
var ErrNoteNotFound = apperr.Definition{Kind: apperr.KindNotFound, Code: "NOTE_NOT_FOUND"}

// ErrInvalidNote identifies a Note payload that fails validation.
var ErrInvalidNote = apperr.Definition{Kind: apperr.KindInvalid, Code: "INVALID_NOTE"}
