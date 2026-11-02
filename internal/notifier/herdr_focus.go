package notifier

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
)

// Herdr (https://herdr.dev) is a terminal workspace manager that runs each
// agent in a pane of its own. Unlike tmux, it does not forward the outer
// terminal's identity (TERM_PROGRAM / __CFBundleIdentifier) into panes, so the
// generic terminal-detection heuristics cannot identify the host here. These
// helpers detect a Herdr pane, read the pane's own focus flag, and build the
// click-to-focus command that raises the host terminal and lets Herdr switch to
// the originating pane itself.
const (
	herdrEnvVar        = "HERDR_ENV"
	herdrPaneIDEnv     = "HERDR_PANE_ID"
	herdrBinPathEnv    = "HERDR_BIN_PATH"
	herdrSocketPathEnv = "HERDR_SOCKET_PATH"
)

// herdrPaneIDForSessionQuery resolves the live pane id for an agent session.
// It is a seam so tests can stub session-to-pane resolution without a live
// Herdr server; the real implementation is platform-specific.
var herdrPaneIDForSessionQuery = herdrPaneIDForSession

// herdrEnvironmentActive reports whether this process runs inside a Herdr pane.
// The pane id is required: HERDR_ENV alone is not enough to attribute focus.
func herdrEnvironmentActive() bool {
	return os.Getenv(herdrEnvVar) == "1" && herdrPaneID() != ""
}

// herdrPaneID returns the public pane id Herdr exports to this pane process.
func herdrPaneID() string {
	return strings.TrimSpace(os.Getenv(herdrPaneIDEnv))
}

// herdrBinaryPath returns the Herdr CLI to invoke. Herdr exports HERDR_BIN_PATH
// to panes; fall back to PATH for builds that predate it.
func herdrBinaryPath() string {
	if path := strings.TrimSpace(os.Getenv(herdrBinPathEnv)); path != "" {
		return path
	}
	return "herdr"
}

// herdrSocketPath returns the socket of the Herdr session this pane belongs to.
// Baking it into the click command keeps named sessions working, where the CLI
// would otherwise resolve the default session.
func herdrSocketPath() string {
	return strings.TrimSpace(os.Getenv(herdrSocketPathEnv))
}

// buildHerdrFocusScript builds the terminal-notifier -execute command for a
// Herdr pane: raise the host terminal (when known), then ask Herdr to focus the
// originating pane with `herdr agent focus <pane>`. Herdr performs the actual
// workspace/tab/pane switch, so agent-notifications never has to model Herdr's
// topology. Returns "" when the pane id is unavailable.
func buildHerdrFocusScript(hostBundleID, paneID, herdrBin, socketPath string) string {
	paneID = strings.TrimSpace(paneID)
	herdrBin = strings.TrimSpace(herdrBin)
	if paneID == "" || herdrBin == "" {
		return ""
	}

	envPrefix := ""
	if socketPath = strings.TrimSpace(socketPath); socketPath != "" {
		envPrefix = herdrSocketPathEnv + "=" + shellQuote(socketPath) + " "
	}
	focus := envPrefix + shellQuote(herdrBin) + " agent focus " + shellQuote(paneID)
	if host := strings.TrimSpace(hostBundleID); host != "" {
		// Raise the host terminal first so Herdr's switch is visible, then
		// select the pane. `;` keeps the pane focus even if activation fails.
		return "open -b " + shellQuote(host) + " ; " + focus
	}
	return focus
}

// herdrPaneIdentity is the subset of a Herdr pane record needed to attribute
// OS focus to a notification session: the pane id and the agent session Herdr
// has recorded for it.
type herdrPaneIdentity struct {
	PaneID       string
	AgentSession string
}

type herdrPaneListResponse struct {
	Result struct {
		Panes []struct {
			PaneID       string `json:"pane_id"`
			Focused      bool   `json:"focused"`
			AgentSession struct {
				Value string `json:"value"`
			} `json:"agent_session"`
		} `json:"panes"`
	} `json:"result"`
}

// parseHerdrFocusedPane extracts the focused pane from `herdr pane list` JSON.
// It returns an empty identity (and no error) when no pane reports focus.
func parseHerdrFocusedPane(output []byte) (herdrPaneIdentity, error) {
	var resp herdrPaneListResponse
	if err := json.Unmarshal(output, &resp); err != nil {
		return herdrPaneIdentity{}, err
	}
	for _, pane := range resp.Result.Panes {
		if pane.Focused {
			return herdrPaneIdentity{PaneID: pane.PaneID, AgentSession: pane.AgentSession.Value}, nil
		}
	}
	return herdrPaneIdentity{}, nil
}

// herdrFocusedPaneMatches reports whether the focused Herdr pane belongs to the
// notification's session. sessionID (the agent's own session id, which Herdr
// records as agent_session.value) is authoritative; the inherited pane id is
// only a fallback for panes whose agent session Herdr could not determine.
func herdrFocusedPaneMatches(focused herdrPaneIdentity, paneID, sessionID string) bool {
	if herdrAgentSessionMatches(focused.AgentSession, sessionID) {
		return true
	}
	return paneID != "" && focused.PaneID == paneID
}

// herdrAgentSessionMatches reports whether the agent session Herdr recorded for
// a pane is sessionID. Most agents report a bare id; Herdr's pi integration
// reports the session file path instead, named "<timestamp>_<id>.jsonl".
func herdrAgentSessionMatches(recorded, sessionID string) bool {
	if recorded == "" || sessionID == "" {
		return false
	}
	if recorded == sessionID {
		return true
	}
	base := strings.TrimSuffix(filepath.Base(recorded), ".jsonl")
	return base != recorded && strings.HasSuffix(base, "_"+sessionID)
}

// parseHerdrPaneIDForSession finds the pane id Herdr associates with sessionID
// in `herdr pane list` JSON. It returns "" (and no error) when no pane reports
// that session.
func parseHerdrPaneIDForSession(output []byte, sessionID string) (string, error) {
	if sessionID == "" {
		return "", nil
	}
	var resp herdrPaneListResponse
	if err := json.Unmarshal(output, &resp); err != nil {
		return "", err
	}
	for _, pane := range resp.Result.Panes {
		if herdrAgentSessionMatches(pane.AgentSession.Value, sessionID) {
			return pane.PaneID, nil
		}
	}
	return "", nil
}
