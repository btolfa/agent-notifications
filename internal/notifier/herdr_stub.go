//go:build !darwin

package notifier

// herdrHostTerminalBundleID is only resolvable on macOS. On other platforms the
// host terminal cannot be identified here, so callers fall back to their
// platform-specific click-to-focus path.
func herdrHostTerminalBundleID() string { return "" }

// herdrPaneIDForSession is only resolvable on macOS (Herdr's host scan and
// pane list are macOS-specific here). Callers on other platforms fall back to
// the inherited HERDR_PANE_ID.
func herdrPaneIDForSession(string) string { return "" }
