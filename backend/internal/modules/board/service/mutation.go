package service

import (
	"github.com/larb26656/plot/backend/internal/modules/board/domain"
)

// Mutation identifies the caller of any board mutation.
type Mutation struct {
	// Actor is HUMAN for JWT sessions and AGENT for API keys.
	Actor domain.ActorKind
	// Via is the surface the call came through: WEB_UI or MCP.
	Via domain.Via
}

// normalized fills defaults: an empty Via becomes WEB_UI, and an empty Actor
// is derived from the Via (MCP means an agent; every other surface a human).
func (m Mutation) normalized() Mutation {
	if m.Via == "" {
		m.Via = domain.ViaWebUI
	}
	if m.Actor == "" {
		if m.Via == domain.ViaMCP {
			m.Actor = domain.ActorAgent
		} else {
			m.Actor = domain.ActorHuman
		}
	}
	return m
}
