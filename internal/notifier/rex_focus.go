package notifier

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"
)

// Rex (Rex.app, CLI `rex`) is a terminal multiplexer with its own macOS app:
// the Rex server runs blocks (terminals), and one app window shows a session's
// windows as tabs. Blocks export their id in REX_BLOCK, and the server's CLI
// directory in REX_BIN_DIR. A block has focus when Rex is frontmost, its
// session shows the block's window and that window's focused block is this
// one. A click raises Rex and runs `rex block focus <block>`.
const (
	rexBlockEnv  = "REX_BLOCK"
	rexBinDirEnv = "REX_BIN_DIR"
	rexServerEnv = "REX_SERVER"

	// rexBundleID is the app that must be frontmost for a block to have OS
	// focus, and the one raised on click.
	rexBundleID = "com.superlogical.rex"
)

// rexFocusTimeout bounds each rex query so a stalled server cannot hang the
// hook path. A timeout is treated as "unknown" and the notification is
// delivered.
const rexFocusTimeout = 2 * time.Second

// Seams so tests can stub the CLI lookup and the server query.
var (
	rexCLIPath           = rexCLIFromEnv
	rexBlockFocusedQuery = queryRexBlockFocused
)

// rexEnvironmentActive reports whether this process runs in a Rex block.
func rexEnvironmentActive() bool {
	return rexBlockID() != ""
}

func rexBlockID() string {
	return strings.TrimSpace(os.Getenv(rexBlockEnv))
}

// rexCLIFromEnv returns the rex CLI that ships with the server running this
// block. The absolute path is baked into the click command, whose PATH does not
// include the user's bin directories. Returns "" when REX_BIN_DIR is unset.
func rexCLIFromEnv() string {
	dir := strings.TrimSpace(os.Getenv(rexBinDirEnv))
	if dir == "" {
		return ""
	}
	return filepath.Join(dir, "rex")
}

func queryRexBlockFocused(cli, block string) (bool, error) {
	inspect, err := runRex(cli, "block", "inspect", block, "--json")
	if err != nil {
		return false, err
	}
	var bi struct {
		SessionID string `json:"session_id"`
	}
	if err := json.Unmarshal(inspect, &bi); err != nil {
		return false, err
	}
	if bi.SessionID == "" {
		return false, errors.New("rex block inspect answer has no session_id: " + strings.TrimSpace(string(inspect)))
	}
	args, _ := json.Marshal(map[string]string{"session_id": bi.SessionID})
	view, err := runRex(cli, "api", "call", "session.view", string(args))
	if err != nil {
		return false, err
	}
	return rexBlockFocused(view, block)
}

// runRex runs the rex CLI against this block's server. --autostart=false keeps a
// hook from starting a server when none runs.
func runRex(cli string, args ...string) ([]byte, error) {
	ctx, cancel := context.WithTimeout(context.Background(), rexFocusTimeout)
	defer cancel()
	return exec.CommandContext(ctx, cli, append([]string{"--autostart=false"}, args...)...).Output()
}

// rexBlockFocused reports whether `session.view` shows block as the focused
// block of the session's active window. A block in another window (a
// background tab) is not focused.
func rexBlockFocused(view []byte, block string) (bool, error) {
	var sv struct {
		ActiveWindowID *string `json:"active_window_id"`
		Windows        []struct {
			WindowID       string `json:"window_id"`
			FocusedBlockID string `json:"focused_block_id"`
		} `json:"windows"`
	}
	if err := json.Unmarshal(view, &sv); err != nil {
		return false, err
	}
	if sv.ActiveWindowID == nil {
		return false, nil
	}
	for _, w := range sv.Windows {
		if w.WindowID == *sv.ActiveWindowID {
			return w.FocusedBlockID == block, nil
		}
	}
	return false, nil
}

// buildRexFocusScript builds the terminal-notifier -execute command for a Rex
// block: raise Rex, then focus the block, which switches to its window.
// Returns "" when the block or CLI is unknown.
func buildRexFocusScript(block, cli, server string) string {
	block = strings.TrimSpace(block)
	cli = strings.TrimSpace(cli)
	if block == "" || cli == "" {
		return ""
	}
	envPrefix := ""
	if server = strings.TrimSpace(server); server != "" {
		envPrefix = rexServerEnv + "=" + shellQuote(server) + " "
	}
	// `;` keeps the block focus even if activation fails.
	return "open -b " + shellQuote(rexBundleID) + " ; " +
		envPrefix + shellQuote(cli) + " --autostart=false block focus " + shellQuote(block)
}
