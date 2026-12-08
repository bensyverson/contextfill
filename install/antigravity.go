package install

import (
	"bytes"
	"encoding/json"
)

const antigravityHookKey = "contextfill"

// antigravityHookSpec is the named hook block written under "contextfill" in
// ~/.gemini/config/hooks.json.
type antigravityHookSpec struct {
	Enabled        *bool   `json:"enabled,omitempty"`
	PostInvocation []entry `json:"PostInvocation"`
}

// MergeAntigravity returns hooks.json with a "contextfill" PostInvocation hook
// running command, and what changed. Any unrelated named hook is kept untouched
// and in order. When "contextfill" already runs command unchanged, data is
// returned as it was.
func MergeAntigravity(data []byte, command string) ([]byte, []Change, error) {
	var top object
	if len(bytes.TrimSpace(data)) > 0 {
		var err error
		top, err = parseObject(data)
		if err != nil {
			return nil, nil, invalid("%v", err)
		}
	}

	desired := encodeValue(antigravityHookSpec{
		PostInvocation: []entry{{Type: "command", Command: command, Timeout: hookTimeout}},
	})

	existingRaw, exists := top.get(antigravityHookKey)
	if exists {
		var spec antigravityHookSpec
		specObj, objErr := parseObject(existingRaw)
		if objErr == nil && json.Unmarshal(existingRaw, &spec) == nil {
			enabled := spec.Enabled == nil || *spec.Enabled
			exactKeys := len(specObj) == 1 && specObj[0].Key == "PostInvocation"
			if enabled && exactKeys && len(spec.PostInvocation) == 1 &&
				spec.PostInvocation[0].Type == "command" &&
				spec.PostInvocation[0].Command == command {
				return data, []Change{{Kind: Unchanged, New: command}}, nil
			}
			oldCmd := firstCommand(spec.PostInvocation)
			top = top.set(antigravityHookKey, desired)
			out, err := pretty(top)
			return out, []Change{{Kind: Replaced, Old: oldCmd, New: command}}, err
		}
		top = top.set(antigravityHookKey, desired)
		out, err := pretty(top)
		return out, []Change{{Kind: Replaced, New: command}}, err
	}

	top = top.set(antigravityHookKey, desired)
	out, err := pretty(top)
	return out, []Change{{Kind: Added, New: command}}, err
}

// RemoveAntigravity returns hooks.json without its "contextfill" hook entry,
// and what changed. When no "contextfill" entry exists it returns data as it
// was.
func RemoveAntigravity(data []byte) ([]byte, []Change, error) {
	if len(bytes.TrimSpace(data)) == 0 {
		return data, []Change{{Kind: Unchanged}}, nil
	}
	top, err := parseObject(data)
	if err != nil {
		return nil, nil, invalid("%v", err)
	}
	existingRaw, exists := top.get(antigravityHookKey)
	if !exists {
		return data, []Change{{Kind: Unchanged}}, nil
	}
	var spec antigravityHookSpec
	_ = json.Unmarshal(existingRaw, &spec)
	oldCmd := firstCommand(spec.PostInvocation)
	top = top.without(antigravityHookKey)
	out, err := pretty(top)
	return out, []Change{{Kind: Removed, Old: oldCmd}}, err
}

func firstCommand(entries []entry) string {
	for _, e := range entries {
		if e.Command != "" {
			return e.Command
		}
	}
	return ""
}
