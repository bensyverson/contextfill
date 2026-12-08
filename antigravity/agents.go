package antigravity

import (
	"encoding/json"
	"errors"
	"io/fs"
	"strings"

	"github.com/bensyverson/contextfill/fill"
)

const (
	toolInvokeSubagent  = "invoke_subagent"
	subagentResultIntro = "Created the following subagent:"
)

type launchedAgent struct {
	role  string
	model string
}

type subagentCreatedPayload struct {
	ConversationID string `json:"conversationId"`
}

// Agents lists the subagents launched by sessionID, combining invoke_subagent
// metadata from the parent's transcript, each child's own transcript, and
// (when Service is configured and reachable) live runState from
// ConversationService.
func (s Store) Agents(sessionID string) ([]fill.Agent, error) {
	parentPath, err := Find(s.Dirs, sessionID)
	if err != nil {
		return nil, err
	}

	var (
		pending []launchedAgent
		order   []string
		byID    = map[string]*fill.Agent{}
	)
	if err := scanTranscript(parentPath, func(e rawEntry) {
		switch e.Type {
		case stepPlannerResponse:
			// Each planner turn's tool results arrive before the next planner
			// turn; clearing pending prevents a failed invoke_subagent from
			// shifting roles onto a later turn's subagents.
			pending = pending[:0]
			for _, tc := range e.toolCalls() {
				if tc.Name == toolInvokeSubagent {
					pending = append(pending, launchedAgent{
						role:  tc.Args["Role"],
						model: tc.Args["Model"],
					})
				}
			}
		case stepGeneric:
			if len(pending) == 0 {
				return
			}
			id, ok := parseSubagentCreatedID(e.Content)
			if !ok {
				return
			}
			meta := pending[0]
			pending = pending[1:]
			if _, exists := byID[id]; !exists {
				order = append(order, id)
				byID[id] = &fill.Agent{
					ID:          id,
					Description: meta.role,
					Model:       meta.model,
				}
			}
		}
	}); err != nil {
		return nil, err
	}

	// Best-effort live runState and child discovery from ConversationService.
	liveState := map[string]string{}
	if s.Service != nil {
		if children, err := s.Service.ListChildren(sessionID); err == nil {
			for _, c := range children {
				if c.ID == "" {
					continue
				}
				liveState[c.ID] = c.State.RunState
				if _, exists := byID[c.ID]; !exists {
					order = append(order, c.ID)
					desc := c.Annotations.Title
					if desc == "" {
						desc = c.State.Summary
					}
					byID[c.ID] = &fill.Agent{
						ID:          c.ID,
						Description: desc,
					}
				}
			}
		}
	}

	agents := make([]fill.Agent, 0, len(order))
	for _, id := range order {
		a := *byID[id]
		if childPath, err := Find(s.Dirs, id); err == nil {
			reading, finished, readErr := childStatus(childPath)
			switch {
			case readErr == nil:
				a.Reading = reading
				if reading.Model != "" {
					a.Model = reading.Model
				}
				a.Finished = finished
			case errors.Is(readErr, fill.ErrNoUsage):
				a.Finished = finished
			case errors.Is(readErr, fs.ErrPermission), errors.Is(readErr, fs.ErrNotExist):
				// Under a terminal sandbox that allows stat but denies reading
				// another conversation's brain dir, leave the reading zero
				// rather than failing --agents or --json for the whole session.
			default:
				return nil, readErr
			}
		}
		if runState, ok := liveState[id]; ok && runState != "" {
			a.Finished = runState == runStateIdle
		}
		agents = append(agents, a)
	}
	return agents, nil
}

// childStatus reads a subagent's transcript once, returning its latest usable
// reading and whether its final step is a completed PLANNER_RESPONSE with no
// pending tool calls.
func childStatus(path string) (fill.Reading, bool, error) {
	var (
		best         *rawEntry
		lastType     string
		lastToolCnt  int
		seenAnyEntry bool
	)
	if err := scanTranscript(path, func(e rawEntry) {
		seenAnyEntry = true
		lastType = e.Type
		lastToolCnt = len(e.ToolCalls)
		if e.Type == stepPlannerResponse && e.used() > 0 {
			cp := e
			best = &cp
		}
	}); err != nil {
		return fill.Reading{}, false, err
	}
	finished := seenAnyEntry && lastType == stepPlannerResponse && lastToolCnt == 0
	if best == nil {
		return fill.Reading{}, finished, fill.ErrNoUsage
	}
	return best.reading(), finished, nil
}

// parseSubagentCreatedID extracts conversationId from an invoke_subagent
// GENERIC result step.
func parseSubagentCreatedID(content string) (string, bool) {
	_, rest, ok := strings.Cut(content, subagentResultIntro)
	if !ok {
		return "", false
	}
	start := strings.IndexByte(rest, '{')
	if start < 0 {
		return "", false
	}
	dec := json.NewDecoder(strings.NewReader(rest[start:]))
	var p subagentCreatedPayload
	if err := dec.Decode(&p); err != nil || p.ConversationID == "" {
		return "", false
	}
	return p.ConversationID, true
}
