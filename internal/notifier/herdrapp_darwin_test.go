//go:build darwin

package notifier

import (
	"errors"
	"strings"
	"testing"
)

func stubHerdrAppFocus(t *testing.T, front string, frontOK bool, focused bool, queryErr error) *[]string {
	t.Helper()
	restoreFront := frontmostBundleID
	restoreQuery := herdrAppTerminalFocusedQuery
	t.Cleanup(func() {
		frontmostBundleID = restoreFront
		herdrAppTerminalFocusedQuery = restoreQuery
	})

	var calls []string
	frontmostBundleID = func() (string, bool) { return front, frontOK }
	herdrAppTerminalFocusedQuery = func(cli, terminal string) (bool, error) {
		calls = append(calls, cli+" "+terminal)
		return focused, queryErr
	}
	return &calls
}

func TestHerdrAppTerminalHasFocus(t *testing.T) {
	t.Setenv(herdrAppTerminalIDEnv, "t3")
	stubHerdrAppCLI(t, testHerdrAppCLI)

	t.Run("focused when the app is frontmost and shows the terminal", func(t *testing.T) {
		calls := stubHerdrAppFocus(t, herdrAppBundleID, true, true, nil)
		if !IsTerminalFocused("session-1", "/some/project") {
			t.Error("expected focus")
		}
		if len(*calls) != 1 || (*calls)[0] != testHerdrAppCLI+" t3" {
			t.Errorf("window query calls = %v", *calls)
		}
	})

	t.Run("another pane focused", func(t *testing.T) {
		stubHerdrAppFocus(t, herdrAppBundleID, true, false, nil)
		if IsTerminalFocused("session-1", "/some/project") {
			t.Error("expected no focus when another pane is focused")
		}
	})

	t.Run("app in the background skips the window query", func(t *testing.T) {
		calls := stubHerdrAppFocus(t, "com.mitchellh.ghostty", true, true, nil)
		if IsTerminalFocused("session-1", "/some/project") {
			t.Error("expected no focus while another app is frontmost")
		}
		if len(*calls) != 0 {
			t.Errorf("window must not be queried while the app is in the background, calls = %v", *calls)
		}
	})

	t.Run("frontmost unknown", func(t *testing.T) {
		stubHerdrAppFocus(t, "", false, true, nil)
		if IsTerminalFocused("session-1", "/some/project") {
			t.Error("expected no focus when the frontmost app is unknown")
		}
	})

	t.Run("window query fails", func(t *testing.T) {
		stubHerdrAppFocus(t, herdrAppBundleID, true, true, errors.New("no window"))
		if IsTerminalFocused("session-1", "/some/project") {
			t.Error("expected no focus when the window query fails")
		}
	})

	t.Run("cli missing", func(t *testing.T) {
		stubHerdrAppCLI(t, "")
		calls := stubHerdrAppFocus(t, herdrAppBundleID, true, true, nil)
		if IsTerminalFocused("session-1", "/some/project") {
			t.Error("expected no focus without the herdr-app CLI")
		}
		if len(*calls) != 0 {
			t.Errorf("window must not be queried without a CLI, calls = %v", *calls)
		}
	})
}

// TestHerdrAppLiveFocus exercises the real herdr-app CLI when the test runner
// itself runs in a herdr-core terminal. It is skipped elsewhere.
func TestHerdrAppLiveFocus(t *testing.T) {
	if hostHerdrAppTerminalID == "" {
		t.Skip("host process did not run in a herdr-core terminal")
	}
	t.Setenv(herdrAppTerminalIDEnv, hostHerdrAppTerminalID)

	cli := herdrAppCLIPath()
	if cli == "" {
		t.Fatal("herdr-app not found on PATH on a live herdr-core host")
	}
	focused, err := queryHerdrAppTerminalFocused(cli, hostHerdrAppTerminalID)
	if err != nil {
		t.Fatalf("herdr-app window query failed: %v", err)
	}
	t.Logf("terminal %s shown in the focused pane: %v", hostHerdrAppTerminalID, focused)
	if front, ok := frontmostBundleID(); ok {
		t.Logf("frontmost bundle: %s", front)
	}
	t.Logf("IsTerminalFocused=%v", IsTerminalFocused("live", "/some/project"))

	script := buildFocusScript("com.apple.Terminal", "/some/project")
	t.Logf("herdr-app click script: %s", script)
	if !strings.Contains(script, "agent.focus --terminal '"+hostHerdrAppTerminalID+"'") {
		t.Errorf("live click script should focus the terminal, got: %s", script)
	}
}
