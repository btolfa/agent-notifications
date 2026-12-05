package notifier

import (
	"net/url"
	"os"
	"path/filepath"
	"strings"
)

// managedTopologyFocusScript returns the click action for environments that
// own their topology: bb threads, Herdr panes, the Herdr app and Rex. owned is
// false outside them, or when no action can be built there (no bb, Herdr or Rex CLI),
// leaving the bundle-ID paths to the caller. The hook path and the context path (Pi) share it.
func managedTopologyFocusScript(sessionID string) (script string, owned bool) {
	// A bb thread lives in the bb app, not in a terminal: open the thread.
	if bbEnvironmentActive() {
		if script := buildBBFocusScript(bbThreadID(), bbCLIPath(), os.Getenv("PATH"), os.Getenv(bbServerURLEnv), os.Getenv(bbHostDaemonPortEnv)); script != "" {
			return script, true
		}
	}

	// Herdr hides the host terminal from panes, so no bundle-ID path can
	// identify it. Let Herdr itself switch to the originating pane and raise the
	// host terminal first. The pane is resolved from sessionID when possible, so
	// a stale inherited pane id (opencode's long-lived `serve` daemon) cannot
	// misdirect the click.
	if herdrEnvironmentActive() {
		paneID := herdrPaneID()
		if resolved := herdrPaneIDForSessionQuery(sessionID); resolved != "" {
			paneID = resolved
		}
		if script := buildHerdrFocusScript(herdrHostTerminalBundleID(), paneID, herdrBinaryPath(), herdrSocketPath()); script != "" {
			return script, true
		}
	}

	// The Herdr app's window shows many terminals; let it switch to this one.
	if herdrAppEnvironmentActive() {
		if script := buildHerdrAppFocusScript(herdrAppTerminalID(), herdrAppCLIPath()); script != "" {
			return script, true
		}
	}

	// Rex shows many blocks in one app window; let it switch to this one.
	if rexEnvironmentActive() {
		if script := buildRexFocusScript(rexBlockID(), rexCLIPath(), os.Getenv(rexServerEnv)); script != "" {
			return script, true
		}
	}
	return "", false
}

// buildFocusScript returns the shell command for -execute in terminal-notifier.
// For Warp: opens WARP_FOCUS_URL so Warp raises the originating window/tab/pane.
// For Ghostty: uses AXDocument attribute (OSC 7 CWD) via Accessibility API,
// falling back to plain app activation.
// For all apps (including Electron editors and regular terminals): invokes the
// binary's focus-window subcommand which uses CGS + AXTitle APIs to find and
// raise the correct window across Spaces.
// Returns "" when cwd is empty or unusable (caller should use -activate instead),
// except Warp/iTerm2 session targeting which can work without cwd.
func buildFocusScript(bundleID, cwd string) string {
	return buildFocusScriptWithOptions(bundleID, cwd, "", "")
}

func buildFocusScriptWithOptions(bundleID, cwd, ghosttyTerminalID, sessionID string) string {
	if script, owned := managedTopologyFocusScript(sessionID); owned {
		return script
	}

	if isIterm2BundleID(bundleID) {
		return buildIterm2FocusScript(cwd)
	}

	if focusURL := warpFocusURL(); focusURL != "" {
		return buildWarpFocusScript(focusURL, bundleID, cwd)
	}

	if isGhosttyBundleID(bundleID) {
		if cwd == "" {
			return ""
		}
		return buildGhosttyFocusScript(bundleID, cwd, ghosttyTerminalID)
	}

	if cwd == "" {
		return ""
	}

	folderName := filepath.Base(cwd)
	if folderName == "" || folderName == "." || folderName == string(filepath.Separator) {
		return ""
	}

	if isElectronEditorBundleID(bundleID) {
		return buildElectronEditorFocusScript(bundleID, cwd)
	}

	// All other terminals: use focus-window subcommand (AXTitle matching + CGS Space switching).
	// Previously used AppleScript (-execute osascript), but macOS Tahoe (26.x) broke
	// Automation permission prompts for notification click handlers — osascript fails silently.
	// The focus-window approach uses Accessibility + Screen Recording instead of Automation,
	// with graceful fallback to app-level activation when permissions are not granted.
	// See: https://github.com/777genius/agent-notifications/issues/47
	return buildBinaryFocusScript(bundleID, cwd, "")
}

// isElectronEditorBundleID reports whether bundleID belongs to an Electron-based
// editor (VS Code, Cursor, etc.). These apps don't support AppleScript window
// enumeration (-1708) and require the binary focus-window subcommand instead.
func isElectronEditorBundleID(bundleID string) bool {
	return bundleID == "com.microsoft.VSCode" ||
		bundleID == "com.microsoft.VSCodeInsiders" ||
		bundleID == "com.todesktop.230313mzl4w4u92" // Cursor
}

// isGhosttyBundleID reports whether bundleID is Ghostty.
func isGhosttyBundleID(bundleID string) bool {
	return bundleID == "com.mitchellh.ghostty"
}

// shellQuote wraps s in single quotes, escaping internal single quotes
// using the '\" technique (end quote, literal apostrophe, resume quote).
func shellQuote(s string) string {
	return "'" + strings.ReplaceAll(s, "'", `'\''`) + "'"
}

// buildBinaryFocusScript builds the -execute script for apps that use the
// binary's focus-window subcommand (all macOS terminals including Electron editors and Ghostty).
// Returns "" (causing -activate fallback) if os.Executable() fails.
func buildBinaryFocusScript(bundleID, cwd, ghosttyTerminalID string) string {
	exe, err := os.Executable()
	if err != nil {
		return ""
	}
	exe, err = filepath.EvalSymlinks(exe)
	if err != nil {
		return ""
	}
	cmd := shellQuote(exe) + " focus-window " + shellQuote(bundleID) + " " + shellQuote(cwd)
	if isGhosttyBundleID(bundleID) && ghosttyTerminalID != "" {
		cmd += " --ghostty-terminal-id " + shellQuote(ghosttyTerminalID)
	}
	return cmd
}

// buildElectronEditorFocusScript builds the -execute script for Electron-based
// editors (VS Code, Cursor). Invokes the binary's focus-window subcommand which
// activates the app, waits for AXWindows to populate, then raises the window
// matching cwd.
func buildElectronEditorFocusScript(bundleID, cwd string) string {
	return buildBinaryFocusScript(bundleID, cwd, "")
}

// buildGhosttyFocusScript builds the -execute script for Ghostty.
// Invokes the binary's focus-window subcommand which activates Ghostty,
// waits for AXWindows to populate, then raises the window matching cwd via
// AXDocument (OSC 7 file:// URL). AXDocument is window-level only; tabs and
// split panes within a window are not individually addressable.
func buildGhosttyFocusScript(bundleID, cwd, ghosttyTerminalID string) string {
	return buildBinaryFocusScript(bundleID, cwd, ghosttyTerminalID)
}

// cwdToFileURL converts an absolute path to a file:// URL. Ghostty exposes the
// window CWD (set via OSC 7) as a file:// URL in the AXDocument attribute.
// Uses net/url for RFC-3986-compliant percent-encoding.
func cwdToFileURL(cwd string) string {
	u := url.URL{Scheme: "file", Path: strings.TrimRight(cwd, "/") + "/"}
	return u.String()
}
