package http

type noteRequest struct {
	Title string `json:"title" binding:"required,max=200"`
	Body  string `json:"body"`
}
