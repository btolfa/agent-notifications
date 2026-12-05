//go:build darwin

package notifier

import (
	"strings"

	"github.com/777genius/agent-notifications/internal/logging"
)

// rexBlockHasFocus reports whether Rex is frontmost and shows this block as
// the focused block of the active window. Any uncertainty - no rex CLI, an
// lsappinfo failure, a failed server query - returns false so the caller still
// delivers the notification.
// shortcut: assumes one Rex app window per session view; with several app
// windows the session's active window may sit in a non-key one. Upgrade if Rex
// exposes per-client window focus.
func rexBlockHasFocus() bool {
	front, ok := frontmostBundleID()
	if !ok || !strings.EqualFold(front, rexBundleID) {
		return false
	}

	cli := rexCLIPath()
	if cli == "" {
		logging.Debug("Rex focus unknown: %s is unset", rexBinDirEnv)
		return false
	}
	focused, err := rexBlockFocusedQuery(cli, rexBlockID())
	if err != nil {
		logging.Debug("Rex focus unknown: %v", err)
		return false
	}
	return focused
}
