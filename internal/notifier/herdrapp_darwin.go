//go:build darwin

package notifier

import (
	"strings"

	"github.com/777genius/agent-notifications/internal/logging"
)

// herdrAppTerminalHasFocus reports whether the Herdr app is frontmost and its
// focused pane shows this terminal. Any uncertainty - no herdr-app CLI, an
// lsappinfo failure, a failed window query - returns false so the caller still
// delivers the notification.
func herdrAppTerminalHasFocus() bool {
	front, ok := frontmostBundleID()
	if !ok || !strings.EqualFold(front, herdrAppBundleID) {
		return false
	}

	cli := herdrAppCLIPath()
	if cli == "" {
		logging.Debug("Herdr app focus unknown: %s not found on PATH", herdrAppCLIName)
		return false
	}
	focused, err := herdrAppTerminalFocusedQuery(cli, herdrAppTerminalID())
	if err != nil {
		logging.Debug("Herdr app focus unknown: %v", err)
		return false
	}
	return focused
}
