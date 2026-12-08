package fill

import "fmt"

// Harness is the agent harness a session runs in.
type Harness string

const (
	ClaudeCode  Harness = "claude"
	OpenCode    Harness = "opencode"
	Antigravity Harness = "antigravity"
)

// Detect returns the harness whose shell this is. OpenCode and Antigravity
// win over Claude Code: a session started from a Claude Code shell inherits
// Claude Code's variables, so the inner harness's marker is more specific.
// With none, it is Claude Code, whose missing session variable then explains
// itself.
func Detect(env func(string) string) Harness {
	if env("OPENCODE") == "1" {
		return OpenCode
	}
	if env("ANTIGRAVITY_AGENT") == "1" {
		return Antigravity
	}
	return ClaudeCode
}

const (
	// claudeCodeAlias is Claude Code's name in bootstrap and the other house
	// tools, accepted as well as "claude".
	claudeCodeAlias = "claude-code"
	// agyAlias is Antigravity CLI's short binary name, accepted as well as
	// "antigravity".
	agyAlias = "agy"
)

// ParseHarness reads a --harness value.
func ParseHarness(name string) (Harness, error) {
	switch h := Harness(name); h {
	case ClaudeCode, OpenCode, Antigravity:
		return h, nil
	case claudeCodeAlias:
		return ClaudeCode, nil
	case agyAlias:
		return Antigravity, nil
	}
	return "", fmt.Errorf("--harness is %s (or %s), %s, or %s (or %s), not %q",
		ClaudeCode, claudeCodeAlias, OpenCode, Antigravity, agyAlias, name)
}

// SessionEnv is the variable the harness sets to the running session's id in
// every shell it starts.
func (h Harness) SessionEnv() string {
	switch h {
	case OpenCode:
		return "OPENCODE_SESSION_ID"
	case Antigravity:
		return "ANTIGRAVITY_CONVERSATION_ID"
	default:
		return "CLAUDE_CODE_SESSION_ID"
	}
}
