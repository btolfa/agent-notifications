package notifier

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"os/exec"
	"strings"
	"time"

	"github.com/777genius/agent-notifications/internal/logging"
)

// bb (https://getbb.app) runs each agent in a thread shown in its desktop app
// or a browser. Only the bb client knows which thread the user is looking at,
// so the bundled bb plugin (bb-plugin/) asks every open bb window and answers
// through `bb agent-notifications focused <thread>`. A click opens the thread
// with `bb thread open` after raising the bb desktop app.
const (
	bbThreadIDEnv       = "BB_THREAD_ID"
	bbCLIEnv            = "BB_CLI"
	bbServerURLEnv      = "BB_SERVER_URL"
	bbHostDaemonPortEnv = "BB_HOST_DAEMON_PORT"

	// bbDesktopBundleID is raised on click so the thread switch is visible.
	bbDesktopBundleID = "dev.bb.desktop"
)

// bbFocusTimeout bounds the plugin query (CLI start plus the plugin's 300ms
// collection window) so a stalled bb server cannot hang the hook path. A
// timeout is treated as "unknown" and the notification is delivered.
const bbFocusTimeout = 2 * time.Second

// bbThreadFocusedQuery is a seam so tests can stub the plugin query.
var bbThreadFocusedQuery = queryBBThreadFocused

// bbEnvironmentActive reports whether this process runs inside a bb thread.
// bb exports both variables to every thread environment.
func bbEnvironmentActive() bool {
	return bbThreadID() != "" && bbCLIPath() != ""
}

func bbThreadID() string {
	return strings.TrimSpace(os.Getenv(bbThreadIDEnv))
}

func bbCLIPath() string {
	return strings.TrimSpace(os.Getenv(bbCLIEnv))
}

// bbThreadHasFocus reports whether a bb window has OS focus and shows this
// thread in its focused pane. Any failure - the plugin is not installed, the
// server is unreachable, malformed output - returns false so the caller still
// delivers the notification.
func bbThreadHasFocus() bool {
	focused, err := bbThreadFocusedQuery(bbCLIPath(), bbThreadID())
	if err != nil {
		logging.Debug("bb focus unknown: %v", err)
		return false
	}
	return focused
}

func queryBBThreadFocused(cli, threadID string) (bool, error) {
	ctx, cancel := context.WithTimeout(context.Background(), bbFocusTimeout)
	defer cancel()

	output, err := exec.CommandContext(ctx, cli, "agent-notifications", "focused", threadID, "--json").Output()
	if err != nil {
		return false, err
	}
	return parseBBFocusedOutput(output)
}

// parseBBFocusedOutput reads the plugin's `focused --json` answer. The
// `focused` field is required: bb's error envelope ({"ok": false, ...}) must
// not read as "unfocused" by accident of a zero value.
func parseBBFocusedOutput(output []byte) (bool, error) {
	var resp struct {
		Focused *bool `json:"focused"`
	}
	if err := json.Unmarshal(output, &resp); err != nil {
		return false, err
	}
	if resp.Focused == nil {
		return false, errors.New("bb focus answer has no focused field: " + strings.TrimSpace(string(output)))
	}
	return *resp.Focused, nil
}

// buildBBFocusScript builds the terminal-notifier -execute command for a bb
// thread: raise the bb desktop app, then open the thread. The click runs outside
// the thread environment, so the server address and PATH are baked in: BB_CLI
// is a `#!/usr/bin/env node` script, and the notifier's PATH has no node.
// Returns "" when the thread or CLI is unknown.
func buildBBFocusScript(threadID, cli, path, serverURL, hostDaemonPort string) string {
	threadID = strings.TrimSpace(threadID)
	cli = strings.TrimSpace(cli)
	if threadID == "" || cli == "" {
		return ""
	}

	envPrefix := ""
	for _, kv := range [][2]string{{"PATH", path}, {bbServerURLEnv, serverURL}, {bbHostDaemonPortEnv, hostDaemonPort}} {
		if value := strings.TrimSpace(kv[1]); value != "" {
			envPrefix += kv[0] + "=" + shellQuote(value) + " "
		}
	}
	// `;` keeps the thread switch even if the desktop app is not installed
	// (a browser-only setup).
	return "open -b " + shellQuote(bbDesktopBundleID) + " ; " +
		envPrefix + shellQuote(cli) + " thread open " + shellQuote(threadID)
}
