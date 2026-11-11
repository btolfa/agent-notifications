package notifier

import (
	"context"
	"encoding/json"
	"fmt"
	"os/exec"
	"strings"

	"github.com/777genius/agent-notifications/internal/analyzer"
	"github.com/777genius/agent-notifications/internal/logging"
)

// bb's builtin push-notifications plugin owns per-thread notification levels:
// a thread's own level, else childLevel for a subthread, else defaultLevel,
// each capped by every ancestor's own level. Agent Notifications reads the
// resolved level from it, so the bell in the bb thread header and
// `bb push-notifications thread <thread> --level ...` drive both.
const (
	bbLevelAll       = "all"
	bbLevelInputOnly = "input-only"
	bbLevelMuted     = "muted"
)

// bbThreadLevelQuery is a seam so tests can stub the push-notifications query.
var bbThreadLevelQuery = queryBBThreadLevel

// BBThreadAllows reports whether the bb thread's notification level lets this
// status through. Outside bb every status is allowed. A failed level query is
// logged and delivers: a broken lookup must not silently drop a question.
func BBThreadAllows(status analyzer.Status) bool {
	if !bbEnvironmentActive() {
		return true
	}
	level, err := bbThreadLevelQuery(bbCLIPath(), bbThreadID())
	if err != nil {
		logging.Warn("bb thread notification level unknown: %v", err)
		return true
	}
	return bbLevelAllows(level, status)
}

func bbLevelAllows(level string, status analyzer.Status) bool {
	switch level {
	case bbLevelMuted:
		return false
	case bbLevelInputOnly:
		return !isFinishedTurn(status)
	default:
		return true
	}
}

// isFinishedTurn marks the statuses that only report a turn ended; everything
// else asks for input or reports an error.
func isFinishedTurn(status analyzer.Status) bool {
	switch status {
	case analyzer.StatusTaskComplete, analyzer.StatusReviewComplete, analyzer.StatusAgentStopping:
		return true
	}
	return false
}

func queryBBThreadLevel(cli, threadID string) (string, error) {
	ctx, cancel := context.WithTimeout(context.Background(), bbFocusTimeout)
	defer cancel()

	output, err := exec.CommandContext(ctx, cli, "push-notifications", "thread", threadID, "--json").Output()
	if err != nil {
		return "", err
	}
	return parseBBThreadLevelOutput(output)
}

func parseBBThreadLevelOutput(output []byte) (string, error) {
	var resp struct {
		Effective string `json:"effective"`
	}
	if err := json.Unmarshal(output, &resp); err != nil {
		return "", err
	}
	switch resp.Effective {
	case bbLevelAll, bbLevelInputOnly, bbLevelMuted:
		return resp.Effective, nil
	}
	return "", fmt.Errorf("bb thread level answer has no effective level: %s", strings.TrimSpace(string(output)))
}
