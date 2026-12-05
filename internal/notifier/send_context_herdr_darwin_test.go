//go:build darwin

package notifier

import (
	"context"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/777genius/agent-notifications/internal/config"
)

// isolateTopologyEnv clears every environment signal the focus paths read, so
// a test run from inside bb, Herdr or a known terminal starts from nothing.
func isolateTopologyEnv(t *testing.T) {
	t.Helper()
	for _, key := range []string{
		bbThreadIDEnv, bbCLIEnv, bbServerURLEnv, bbHostDaemonPortEnv,
		herdrEnvVar, herdrPaneIDEnv, herdrBinPathEnv, herdrSocketPathEnv, herdrAppTerminalIDEnv,
		rexBlockEnv, rexBinDirEnv, rexServerEnv,
		"__CFBundleIdentifier", "TERM_PROGRAM", "TMUX", "TMUX_PANE", "ZELLIJ", "ZELLIJ_SESSION_NAME",
		"WEZTERM_PANE", "KITTY_WINDOW_ID", "SSH_CONNECTION", "SSH_CLIENT", "SSH_TTY",
	} {
		t.Setenv(key, "")
	}
}

func enterHerdrPane(t *testing.T) {
	t.Helper()
	isolateTopologyEnv(t)
	t.Setenv(herdrEnvVar, "1")
	t.Setenv(herdrPaneIDEnv, "w1:p1")
	t.Setenv(herdrBinPathEnv, "/opt/homebrew/opt/herdr/bin/herdr")
}

// Herdr hides the host terminal's identity from its panes, so the Pi desktop
// gate must accept the pane itself as a local terminal.
func TestHasLocalTerminalContextInsideHerdr(t *testing.T) {
	isolateTopologyEnv(t)
	t.Setenv(herdrEnvVar, "1")
	t.Setenv(herdrPaneIDEnv, "w1:p1")
	if !HasLocalTerminalContext(context.Background()) {
		t.Error("a Herdr pane must count as a local terminal")
	}

	isolateTopologyEnv(t)
	t.Setenv(herdrAppTerminalIDEnv, "t-42")
	if !HasLocalTerminalContext(context.Background()) {
		t.Error("a Herdr app terminal must count as a local terminal")
	}

	t.Setenv("SSH_CONNECTION", "10.0.0.1 22 10.0.0.2 22")
	if HasLocalTerminalContext(context.Background()) {
		t.Error("SSH must still win over a Herdr environment")
	}
}

// Herdr's pi integration records the session file path; Pi reports the bare
// session id. Focus must still resolve to the session's pane.
func TestTerminalHasFocusContextUsesHerdrPane(t *testing.T) {
	enterHerdrPane(t)
	const session = "019a2b3c-pi"
	recorded := "/Users/me/.pi/agent/sessions/proj/2026-11-02T10-00-00-000Z_" + session + ".jsonl"
	hosts := []string{"com.mitchellh.ghostty"}

	stubHerdrFocus(t, hosts, "com.mitchellh.ghostty", true, herdrPaneIdentity{PaneID: "w9:p9", AgentSession: recorded}, nil)
	if !terminalHasFocusContext(context.Background(), session, "/some/project") {
		t.Error("expected focus when the session's Herdr pane is focused in the frontmost host")
	}

	stubHerdrFocus(t, hosts, "com.mitchellh.ghostty", true, herdrPaneIdentity{PaneID: "w9:p9", AgentSession: "/x/2026_other.jsonl"}, nil)
	if terminalHasFocusContext(context.Background(), session, "/some/project") {
		t.Error("expected no focus when another session's pane is focused")
	}
}

// The context path must hand the click to Herdr even though the host terminal
// bundle is unknown inside a pane.
func TestNativeDesktopContextClickTargetsHerdrPane(t *testing.T) {
	enterHerdrPane(t)
	stubHerdrFocus(t, []string{"com.mitchellh.ghostty"}, "com.mitchellh.ghostty", true, herdrPaneIdentity{}, nil)
	herdrPaneIDForSessionQuery = func(session string) string {
		if session == "pi-session" {
			return "w1:p7"
		}
		return ""
	}

	root := t.TempDir()
	argsFile := filepath.Join(root, "args")
	helper := filepath.Join(root, "notifier")
	script := "#!/bin/sh\nfor a in \"$@\"; do printf '%s\\n' \"$a\"; done > " + shellQuote(argsFile) + "\n"
	if err := os.WriteFile(helper, []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}

	cfg := config.DefaultConfig()
	cfg.Notifications.Desktop.ClickToFocus = true
	cfg.Notifications.Desktop.Sound = false
	n := New(cfg)
	if err := n.sendNativeDesktopContext(context.Background(), "", "Pi", "Pi completed a task", "", "pi-session", "/some/project", "", sendOptions{runtimeRoot: root, nativeHelper: helper}); err != nil {
		t.Fatal(err)
	}

	raw, err := os.ReadFile(argsFile)
	if err != nil {
		t.Fatal(err)
	}
	args := strings.Split(strings.TrimRight(string(raw), "\n"), "\n")
	i := slices.Index(args, "-execute")
	if i < 0 || i+1 >= len(args) {
		t.Fatalf("expected an -execute click action, got %q", args)
	}
	if !strings.Contains(args[i+1], "agent focus 'w1:p7'") {
		t.Errorf("click must focus the session's live Herdr pane, got %q", args[i+1])
	}
	if slices.Contains(args, "-activate") {
		t.Errorf("Herdr owns the click; no -activate expected, got %q", args)
	}
}
