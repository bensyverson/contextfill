package install_test

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/bensyverson/contextfill/fill"
	"github.com/bensyverson/contextfill/install"
)

func TestAntigravityPlaceDetectsAnyProductDir(t *testing.T) {
	home := t.TempDir()
	env := func(k string) string {
		if k == "HOME" {
			return home
		}
		return ""
	}

	place, err := install.AntigravityPlace(env)
	if err != nil {
		t.Fatalf("AntigravityPlace: %v", err)
	}
	wantPath := filepath.Join(home, ".gemini", "config", "hooks.json")
	if place.Path != wantPath {
		t.Errorf("Path = %q, want %q", place.Path, wantPath)
	}
	if place.Present {
		t.Error("Present = true before any Antigravity product dir exists")
	}

	// Unrelated ~/.gemini/config alone shouldn't count as Antigravity present.
	if err := os.MkdirAll(filepath.Join(home, ".gemini", "config"), 0o755); err != nil {
		t.Fatal(err)
	}
	if place, _ := install.AntigravityPlace(env); place.Present {
		t.Error("Present = true with only ~/.gemini/config")
	}

	if err := os.MkdirAll(filepath.Join(home, ".gemini", "antigravity-cli"), 0o755); err != nil {
		t.Fatal(err)
	}
	if place, _ := install.AntigravityPlace(env); !place.Present {
		t.Error("Present = false when ~/.gemini/antigravity-cli exists")
	}
}

func TestAntigravityCommandIncludesHarnessAndLimits(t *testing.T) {
	h := install.Hook{Program: "/opt/homebrew/bin/contextfill", Max: 40, MainMax: 33}
	want := "/opt/homebrew/bin/contextfill hook --harness antigravity --max 40 --main-max 33"
	if got := h.AntigravityCommand(); got != want {
		t.Errorf("AntigravityCommand = %q, want %q", got, want)
	}
}

func TestMergeAntigravityCreatesIsIdempotentAndPreservesOrder(t *testing.T) {
	cmd := "/opt/homebrew/bin/contextfill hook --harness antigravity --max 40 --main-max 33"
	other := `{
  "z-first": {
    "PreToolUse": [
      {
        "matcher": "run_command",
        "hooks": [{"type": "command", "command": "./guard.sh"}]
      }
    ]
  },
  "a-second": {
    "Stop": [{"type": "command", "command": "./done.sh"}]
  }
}
`
	out, changes, err := install.MergeAntigravity([]byte(other), cmd)
	if err != nil {
		t.Fatalf("MergeAntigravity: %v", err)
	}
	if len(changes) != 1 || changes[0].Kind != install.Added || changes[0].New != cmd {
		t.Fatalf("changes = %+v", changes)
	}
	// Key order preserved: z-first before a-second before contextfill.
	s := string(out)
	if !(strings.Index(s, `"z-first"`) < strings.Index(s, `"a-second"`) && strings.Index(s, `"a-second"`) < strings.Index(s, `"contextfill"`)) {
		t.Errorf("key order changed:\n%s", s)
	}

	// Verify exact Antigravity PostInvocation flat handler shape.
	var parsed map[string]struct {
		PostInvocation []struct {
			Type    string `json:"type"`
			Command string `json:"command"`
			Timeout int    `json:"timeout"`
		} `json:"PostInvocation"`
	}
	if err := json.Unmarshal(out, &parsed); err != nil {
		t.Fatalf("output not valid JSON: %v\n%s", err, out)
	}
	cf := parsed["contextfill"]
	if len(cf.PostInvocation) != 1 || cf.PostInvocation[0].Type != "command" || cf.PostInvocation[0].Command != cmd || cf.PostInvocation[0].Timeout != 10 {
		t.Errorf("contextfill hook = %+v", cf)
	}

	// Second run is a no-op.
	out2, changes2, err := install.MergeAntigravity(out, cmd)
	if err != nil {
		t.Fatalf("second MergeAntigravity: %v", err)
	}
	if len(changes2) != 1 || changes2[0].Kind != install.Unchanged {
		t.Errorf("second changes = %+v, want Unchanged", changes2)
	}
	if string(out2) != string(out) {
		t.Errorf("second run changed bytes")
	}
}

func TestMergeAntigravityReplacesOutdatedCommandInPlace(t *testing.T) {
	oldCmd := "/Users/someone/go/bin/contextfill hook --harness antigravity --max 40 --main-max 25"
	newCmd := "/opt/homebrew/bin/contextfill hook --harness antigravity --max 40 --main-max 33"
	initial := `{
  "contextfill": {
    "PostInvocation": [
      {
        "type": "command",
        "command": "` + oldCmd + `",
        "timeout": 10
      }
    ]
  },
  "after": {
    "Stop": [{"type": "command", "command": "./stop.sh"}]
  }
}
`
	out, changes, err := install.MergeAntigravity([]byte(initial), newCmd)
	if err != nil {
		t.Fatalf("MergeAntigravity: %v", err)
	}
	if len(changes) != 1 || changes[0].Kind != install.Replaced || changes[0].Old != oldCmd || changes[0].New != newCmd {
		t.Fatalf("changes = %+v", changes)
	}
	s := string(out)
	if strings.Index(s, `"contextfill"`) >= strings.Index(s, `"after"`) {
		t.Errorf("contextfill was not replaced in place:\n%s", s)
	}
}

func TestRemoveAntigravityRemovesOnlyContextfill(t *testing.T) {
	cmd := "/opt/homebrew/bin/contextfill hook --harness antigravity --max 40 --main-max 33"
	start := `{
  "other": {
    "Stop": [{"type": "command", "command": "./stop.sh"}]
  }
}
`
	merged, _, err := install.MergeAntigravity([]byte(start), cmd)
	if err != nil {
		t.Fatalf("MergeAntigravity: %v", err)
	}
	removed, changes, err := install.RemoveAntigravity(merged)
	if err != nil {
		t.Fatalf("RemoveAntigravity: %v", err)
	}
	if len(changes) != 1 || changes[0].Kind != install.Removed || changes[0].Old != cmd {
		t.Fatalf("changes = %+v", changes)
	}
	if strings.Contains(string(removed), `"contextfill"`) || !strings.Contains(string(removed), `"other"`) {
		t.Errorf("unexpected result:\n%s", removed)
	}

	// Removing again is Unchanged.
	_, changes2, err := install.RemoveAntigravity(removed)
	if err != nil || len(changes2) != 1 || changes2[0].Kind != install.Unchanged {
		t.Errorf("second RemoveAntigravity = %+v, %v", changes2, err)
	}
}

func TestInstallAndUninstallAntigravityRefusesInvalidJSON(t *testing.T) {
	path := filepath.Join(t.TempDir(), "hooks.json")
	if err := os.WriteFile(path, []byte("{not json"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := install.InstallAntigravity(path, "/bin/contextfill hook --harness antigravity --max 40 --main-max 33"); !errors.Is(err, install.ErrInvalidSettings) {
		t.Errorf("InstallAntigravity err = %v, want ErrInvalidSettings", err)
	}
	if got, _ := os.ReadFile(path); string(got) != "{not json" {
		t.Errorf("invalid file was modified: %q", got)
	}

	validPath := filepath.Join(t.TempDir(), "config", "hooks.json")
	cmd := "/opt/homebrew/bin/contextfill hook --harness antigravity --max 40 --main-max 33"
	changes, err := install.InstallAntigravity(validPath, cmd)
	if err != nil {
		t.Fatalf("InstallAntigravity: %v", err)
	}
	if len(changes) != 1 || changes[0].Harness != fill.Antigravity || !strings.HasPrefix(changes[0].String(), "Antigravity: added a PostInvocation hook") {
		t.Errorf("changes = %+v (%q)", changes, changes[0].String())
	}
	uChanges, err := install.UninstallAntigravity(validPath)
	if err != nil {
		t.Fatalf("UninstallAntigravity: %v", err)
	}
	if len(uChanges) != 1 || uChanges[0].Harness != fill.Antigravity || uChanges[0].Kind != install.Removed {
		t.Errorf("uninstall changes = %+v", uChanges)
	}
}

func TestMergeAntigravityRepairsBrokenShapeAndFormatsEmptyOldCleanly(t *testing.T) {
	cmd := "/opt/homebrew/bin/contextfill hook --harness antigravity --max 40 --main-max 33"
	cases := []struct {
		name string
		body string
	}{
		{"missing type", `{"contextfill":{"PostInvocation":[{"command":"` + cmd + `","timeout":10}]}}`},
		{"wrong type", `{"contextfill":{"PostInvocation":[{"type":"prompt","command":"` + cmd + `","timeout":10}]}}`},
		{"stale extra event", `{"contextfill":{"PostToolUse":[],"PostInvocation":[{"type":"command","command":"` + cmd + `","timeout":10}]}}`},
		{"empty object", `{"contextfill":{}}`},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			out, changes, err := install.MergeAntigravity([]byte(tc.body), cmd)
			if err != nil {
				t.Fatalf("MergeAntigravity: %v", err)
			}
			if len(changes) != 1 || changes[0].Kind != install.Replaced {
				t.Fatalf("changes = %+v, want Replaced", changes)
			}
			changes[0].Harness = fill.Antigravity
			changes[0].Path = "/tmp/hooks.json"
			if strings.Contains(changes[0].String(), "  ") {
				t.Errorf("garbled change message with double space: %q", changes[0].String())
			}
			// Re-running after repair must be Unchanged.
			_, changes2, err := install.MergeAntigravity(out, cmd)
			if err != nil || len(changes2) != 1 || changes2[0].Kind != install.Unchanged {
				t.Errorf("after repair: changes = %+v, err = %v", changes2, err)
			}
		})
	}
}
