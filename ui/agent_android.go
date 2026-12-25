package ui

// Phones and televisions offer nothing to AI agents, and their app does not contain the server: see agent.go.
type agentSwitch struct{}

func (*agentSwitch) on() bool { return false }

func (*agentSwitch) stop() {}

func agentCommands(*App) {}
