package service

// NoteInput is the writable payload for creating or updating a Note.
type NoteInput struct {
	Title string
	Body  string
}
