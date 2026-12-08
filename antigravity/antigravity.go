// Package antigravity reads Google Antigravity session transcripts to report
// how full a session's context window is.
//
// Transcripts live under <appDataDir>/brain/<conversation-id>/.system_generated/logs/
// as transcript.jsonl (compact) and transcript_full.jsonl (untruncated), where
// appDataDir is $ANTIGRAVITY_APP_DATA_DIR or one of ~/.gemini/{antigravity-cli,
// antigravity,antigravity-ide}.
package antigravity

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"

	"github.com/bensyverson/contextfill/fill"
)

const (
	// AppDataDirEnv is the active product directory Antigravity sets in its
	// shells, e.g. ~/.gemini/antigravity-cli.
	AppDataDirEnv = "ANTIGRAVITY_APP_DATA_DIR"
	// LSAddressEnv is the local language server address (host:port) for
	// ConversationService.
	LSAddressEnv = "ANTIGRAVITY_LS_ADDRESS"
	// CSRFTokenEnv authenticates requests to ConversationService.
	CSRFTokenEnv = "ANTIGRAVITY_CSRF_TOKEN"
)

// ProductDirs are the Antigravity app data folder names under ~/.gemini.
var ProductDirs = []string{
	"antigravity-cli",
	"antigravity",
	"antigravity-ide",
}

// AppDirs returns the candidate Antigravity app data directories in lookup
// order: $ANTIGRAVITY_APP_DATA_DIR first when set, followed by ~/.gemini's
// product directories.
func AppDirs(env func(string) string) ([]string, error) {
	var dirs []string
	if d := env(AppDataDirEnv); d != "" {
		dirs = append(dirs, d)
	}
	if home := env("HOME"); home != "" {
		for _, name := range ProductDirs {
			d := filepath.Join(home, ".gemini", name)
			if !slices.Contains(dirs, d) {
				dirs = append(dirs, d)
			}
		}
	}
	if len(dirs) == 0 {
		return nil, errors.New("neither ANTIGRAVITY_APP_DATA_DIR nor HOME is set, so there is nowhere to look for Antigravity transcripts")
	}
	return dirs, nil
}

// Find returns the transcript path for sessionID under dirs without listing
// parent directories, so reads of the active session work inside Antigravity's
// terminal sandbox. It prefers transcript.jsonl and falls back to
// transcript_full.jsonl.
func Find(dirs []string, sessionID string) (string, error) {
	if sessionID == "" || filepath.Base(sessionID) != sessionID || sessionID == "." || sessionID == ".." {
		return "", fmt.Errorf("session %q: %w", sessionID, fill.ErrNoSession)
	}
	for _, dir := range dirs {
		logs := filepath.Join(dir, "brain", sessionID, ".system_generated", "logs")
		for _, name := range []string{"transcript.jsonl", "transcript_full.jsonl"} {
			p := filepath.Join(logs, name)
			info, err := os.Stat(p)
			if err == nil && !info.IsDir() {
				return p, nil
			}
		}
	}
	return "", fmt.Errorf("session %s: %w", sessionID, fill.ErrNoSession)
}

// Store is a fill.Source over Antigravity's local transcripts, optionally
// enriched with live subagent run state from ConversationService.
type Store struct {
	Dirs    []string
	Service *ServiceClient
}

// Latest returns the latest context reading for sessionID.
func (s Store) Latest(sessionID string) (fill.Reading, error) {
	path, err := Find(s.Dirs, sessionID)
	if err != nil {
		return fill.Reading{}, err
	}
	return Latest(path)
}
