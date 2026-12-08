package antigravity

import (
	"strconv"
	"strings"
)

const (
	claudeDefaultWindow = 200_000
	millionWindow       = 1_000_000
	millionSuffix       = "[1m]"
)

type version struct{ major, minor int }

func (v version) atLeast(o version) bool {
	return v.major > o.major || v.major == o.major && v.minor >= o.minor
}

// claudeNativeMillion matches Claude Code's 1M-default threshold per family.
var claudeNativeMillion = map[string]version{
	"fable":  {5, 0},
	"sonnet": {5, 0},
	"haiku":  {5, 5},
	"opus":   {4, 7},
}

// WindowFor returns the context window Antigravity's model carries, or 0
// ("window unknown") when the model family isn't recognized.
//
// Antigravity does not record the active window in transcripts or
// ConversationService; known families come from documented specs:
//   - Gemini 2.5+, 3+, 3.5+, 4+ and gemini-pro-orchestrator*: 1M
//   - Claude models: 1M for Opus 4.7+, Sonnet 5+, Haiku 5.5+, Fable 5+, or
//     models carrying [1m]; 200k for older Claude models.
func WindowFor(model string) int {
	if model == "" {
		return 0
	}
	if strings.HasPrefix(model, "gemini-") {
		return geminiWindow(model)
	}
	if strings.Contains(model, "claude-") {
		return claudeWindow(model)
	}
	return 0
}

func geminiWindow(model string) int {
	if strings.HasPrefix(model, "gemini-pro-orchestrator") {
		return millionWindow
	}
	rest := strings.TrimPrefix(model, "gemini-")
	ver, _, _ := strings.Cut(rest, "-")
	v, ok := parseDotVersion(ver)
	if !ok {
		return 0
	}
	if v.atLeast(version{2, 5}) {
		return millionWindow
	}
	return 0
}

func parseDotVersion(s string) (version, bool) {
	majStr, minStr, hasDot := strings.Cut(s, ".")
	major, err := strconv.Atoi(majStr)
	if err != nil {
		return version{}, false
	}
	if !hasDot {
		return version{major: major}, true
	}
	minor, err := strconv.Atoi(minStr)
	if err != nil {
		return version{}, false
	}
	return version{major: major, minor: minor}, true
}

func claudeWindow(model string) int {
	if strings.HasSuffix(model, millionSuffix) {
		return millionWindow
	}
	_, id, found := strings.Cut(model, "claude-")
	if !found {
		return 0
	}
	parts := strings.Split(id, "-")
	if len(parts) < 2 {
		return 0
	}
	major, err := strconv.Atoi(parts[1])
	if err != nil {
		return 0
	}
	v := version{major: major}
	if len(parts) > 2 && len(parts[2]) <= 2 {
		if minor, err := strconv.Atoi(parts[2]); err == nil {
			v.minor = minor
		}
	}
	if first, known := claudeNativeMillion[parts[0]]; known && v.atLeast(first) {
		return millionWindow
	}
	return claudeDefaultWindow
}
