package domain

// ActorKind says whose credential performed an action: a JWT session is a
// HUMAN, an API key is an AGENT.
type ActorKind string

const (
	ActorHuman ActorKind = "HUMAN"
	ActorAgent ActorKind = "AGENT"
)

// Via names the surface an action came through.
type Via string

const (
	ViaWebUI Via = "WEB_UI"
	ViaMCP   Via = "MCP"
)
