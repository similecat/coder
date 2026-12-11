package types

import (
	"fmt"
	"strings"
)

// AgentMode defines the interaction mode of the coder chat REPL session.
// The mode combines a prompt persona section with an effective approval policy.
type AgentMode string

const (
	ModePlan        AgentMode = "plan"        // Read-only analysis: produce plans & proposals without modifying files or running commands
	ModeAsk         AgentMode = "ask"         // Q&A: inspect the codebase and answer questions without modifying files or running commands
	ModeInteractive AgentMode = "interactive" // Full tool access with smart_auto approvals (confirm shell commands & external writes)
	ModeAuto        AgentMode = "auto"        // Fully autonomous agent execution with full_auto approvals
)

// DefaultAgentMode is the mode active when none is configured or persisted.
const DefaultAgentMode = ModeInteractive

// ParseAgentMode parses raw user/config input (case-insensitive, with aliases) into an AgentMode.
// An empty string resolves to DefaultAgentMode.
func ParseAgentMode(raw string) (AgentMode, error) {
	switch strings.ToLower(strings.TrimSpace(raw)) {
	case "":
		return DefaultAgentMode, nil
	case string(ModePlan), "planning":
		return ModePlan, nil
	case string(ModeAsk), "qa", "question":
		return ModeAsk, nil
	case string(ModeInteractive), "chat", "default":
		return ModeInteractive, nil
	case string(ModeAuto), "autonomous", "yolo":
		return ModeAuto, nil
	default:
		return "", fmt.Errorf("invalid mode %q (expected plan, ask, interactive, or auto)", raw)
	}
}

// NormalizeAgentMode maps raw input to an AgentMode, falling back to DefaultAgentMode when invalid.
func NormalizeAgentMode(raw string) AgentMode {
	if mode, err := ParseAgentMode(raw); err == nil {
		return mode
	}
	return DefaultAgentMode
}

// AllAgentModes returns the supported modes in canonical display order.
func AllAgentModes() []AgentMode {
	return []AgentMode{ModePlan, ModeAsk, ModeInteractive, ModeAuto}
}

// String implements fmt.Stringer.
func (m AgentMode) String() string {
	return string(NormalizeAgentMode(string(m)))
}

// IsReadOnly reports whether the mode forbids file mutations and shell execution.
// Plan & Ask modes expose only read/search tools to the model.
func (m AgentMode) IsReadOnly() bool {
	switch NormalizeAgentMode(string(m)) {
	case ModePlan, ModeAsk:
		return true
	default:
		return false
	}
}

// ApprovalPolicy maps the mode to its effective approval policy.
// Plan & Ask default to strict_ask (belt-and-suspenders on top of read-only tools);
// Interactive uses smart_auto; Auto uses full_auto.
func (m AgentMode) ApprovalPolicy() ApprovalPolicy {
	switch NormalizeAgentMode(string(m)) {
	case ModePlan, ModeAsk:
		return ApprovalStrictAsk
	case ModeAuto:
		return ApprovalFullAuto
	default:
		return ApprovalSmartAuto
	}
}