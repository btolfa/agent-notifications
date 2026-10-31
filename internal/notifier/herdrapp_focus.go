package notifier

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"os/exec"
	"strings"
	"time"
)

// The Herdr desktop app (Herdr.app, CLI `herdr-app`) is a separate stack from
// the Herdr terminal multiplexer: herdr-core (`hc`) runs the terminals and the
// app window shows them in spaces, tabs and panes. Terminals carry only their
// herdr-core address in HC_TERMINAL_ID, so the window is asked which pane has
// focus (`herdr-app status`) and which pane shows this terminal
// (`herdr-app ls`). A click raises the app and runs
// `herdr-app do agent.focus --terminal <t>`, which switches space, tab and pane.
const (
	herdrAppTerminalIDEnv = "HC_TERMINAL_ID"
	herdrAppCLIName       = "herdr-app"

	// herdrAppBundleID is the app that must be frontmost for a pane to have
	// OS focus, and the one raised on click.
	herdrAppBundleID = "dev.herdr.app"
)

// herdrAppFocusTimeout bounds each herdr-app query so a stalled window cannot
// hang the hook path. A timeout is treated as "unknown" and the notification
// is delivered.
const herdrAppFocusTimeout = 2 * time.Second

// Seams so tests can stub the CLI lookup and the window query.
var (
	herdrAppCLIPath              = lookupHerdrAppCLI
	herdrAppTerminalFocusedQuery = queryHerdrAppTerminalFocused
)

// herdrAppEnvironmentActive reports whether this process runs in a herdr-core
// terminal, which the Herdr app shows.
func herdrAppEnvironmentActive() bool {
	return herdrAppTerminalID() != ""
}

func herdrAppTerminalID() string {
	return strings.TrimSpace(os.Getenv(herdrAppTerminalIDEnv))
}

// lookupHerdrAppCLI resolves herdr-app on the hook's PATH (the app installs it
// as a link). The absolute path is baked into the click command, whose PATH
// does not include the user's bin directories. Returns "" when not found.
func lookupHerdrAppCLI() string {
	path, err := exec.LookPath(herdrAppCLIName)
	if err != nil {
		return ""
	}
	return path
}

func queryHerdrAppTerminalFocused(cli, terminal string) (bool, error) {
	status, err := runHerdrApp(cli, "status")
	if err != nil {
		return false, err
	}
	layout, err := runHerdrApp(cli, "ls")
	if err != nil {
		return false, err
	}
	return herdrAppTerminalFocused(status, layout, terminal)
}

func runHerdrApp(cli string, args ...string) ([]byte, error) {
	ctx, cancel := context.WithTimeout(context.Background(), herdrAppFocusTimeout)
	defer cancel()
	return exec.CommandContext(ctx, cli, args...).Output()
}

// herdrAppTerminalFocused reports whether the focused pane in `herdr-app
// status` is the pane `herdr-app ls` shows terminal in. status.agent is not
// used: it falls back to the first agent when no agent pane has focus. A
// terminal that no pane shows (another tab's hidden terminal, a terminal block
// with focus) is not focused.
func herdrAppTerminalFocused(status, layout []byte, terminal string) (bool, error) {
	var st struct {
		FocusedPane *string `json:"focused_pane"`
	}
	if err := json.Unmarshal(status, &st); err != nil {
		return false, err
	}
	if st.FocusedPane == nil || *st.FocusedPane == "" {
		return false, nil
	}

	var ls struct {
		Spaces []struct {
			Tabs []struct {
				Terminals []struct {
					Terminal string  `json:"terminal"`
					Pane     *string `json:"pane"`
				} `json:"terminals"`
			} `json:"tabs"`
		} `json:"spaces"`
	}
	if err := json.Unmarshal(layout, &ls); err != nil {
		return false, err
	}
	if ls.Spaces == nil {
		return false, errors.New("herdr-app ls answer has no spaces: " + strings.TrimSpace(string(layout)))
	}
	for _, space := range ls.Spaces {
		for _, tab := range space.Tabs {
			for _, t := range tab.Terminals {
				if t.Terminal == terminal && t.Pane != nil && *t.Pane == *st.FocusedPane {
					return true, nil
				}
			}
		}
	}
	return false, nil
}

// buildHerdrAppFocusScript builds the terminal-notifier -execute command for a
// herdr-core terminal: raise the Herdr app, then show the terminal's agent.
// Returns "" when the terminal or CLI is unknown.
func buildHerdrAppFocusScript(terminal, cli string) string {
	terminal = strings.TrimSpace(terminal)
	cli = strings.TrimSpace(cli)
	if terminal == "" || cli == "" {
		return ""
	}
	// `;` keeps the switch even if activation fails.
	return "open -b " + shellQuote(herdrAppBundleID) + " ; " +
		shellQuote(cli) + " do agent.focus --terminal " + shellQuote(terminal)
}
