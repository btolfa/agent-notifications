//go:build darwin

package notifier

import "testing"

func TestTerminalHasFocus_BBUsesThreadFocus(t *testing.T) {
	setBBThread(t, "thr_a", testBBCLI)
	t.Setenv("__CFBundleIdentifier", bbDesktopBundleID)
	t.Setenv(herdrEnvVar, "1")
	t.Setenv(herdrPaneIDEnv, "w1:p1")

	origFront := frontmostBundleID
	frontmostBundleID = func() (string, bool) {
		t.Error("frontmost app must not be consulted inside a bb thread")
		return bbDesktopBundleID, true
	}
	t.Cleanup(func() { frontmostBundleID = origFront })

	stubBBFocusQuery(t, true, nil)
	if !terminalHasFocus("session-1", "/tmp/project") {
		t.Error("terminalHasFocus() = false, want true when bb reports the thread focused")
	}

	stubBBFocusQuery(t, false, nil)
	if terminalHasFocus("session-1", "/tmp/project") {
		t.Error("terminalHasFocus() = true, want false when another thread has focus")
	}
}

// TestBBLiveFocusQuery exercises the real bb CLI and plugin when the test
// runner itself runs inside a bb thread with the plugin installed.
func TestBBLiveFocusQuery(t *testing.T) {
	if hostBBThreadID == "" || hostBBCLI == "" {
		t.Skip("host process did not run inside a bb thread")
	}
	focused, err := queryBBThreadFocused(hostBBCLI, hostBBThreadID)
	if err != nil {
		t.Skipf("bb focus plugin did not answer (not installed?): %v", err)
	}
	t.Logf("bb thread %s focused=%v", hostBBThreadID, focused)
}
