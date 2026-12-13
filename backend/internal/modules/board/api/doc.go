// Package api is the public surface of board for other modules.
//
// Board is consumed through HTTP, MCP (future ticket), and bootstrap wiring
// today. Keep this package so the module has an explicit public boundary if
// other modules need board operations later.
package api
