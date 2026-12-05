//go:build darwin

package notifier

import (
	"context"
	"errors"
	"strings"
	"testing"
)

func stubRexFocus(t *testing.T, front string, frontOK bool, focused bool, queryErr error) *[]string {
	t.Helper()
	restoreFront := frontmostBundleID
	restoreQuery := rexBlockFocusedQuery
	t.Cleanup(func() {
		frontmostBundleID = restoreFront
		rexBlockFocusedQuery = restoreQuery
	})

	var calls []string
	frontmostBundleID = func() (string, bool) { return front, frontOK }
	rexBlockFocusedQuery = func(cli, block string) (bool, error) {
		calls = append(calls, cli+" "+block)
		return focused, queryErr
	}
	return &calls
}

func TestRexBlockHasFocus(t *testing.T) {
	t.Setenv(rexBlockEnv, "block:b1")
	stubRexCLI(t, testRexCLI)

	t.Run("focused when Rex is frontmost and shows the block", func(t *testing.T) {
		calls := stubRexFocus(t, rexBundleID, true, true, nil)
		if !IsTerminalFocused("session-1", "/some/project") {
			t.Error("expected focus")
		}
		if len(*calls) != 1 || (*calls)[0] != testRexCLI+" block:b1" {
			t.Errorf("server query calls = %v", *calls)
		}
	})

	t.Run("another block focused", func(t *testing.T) {
		stubRexFocus(t, rexBundleID, true, false, nil)
		if IsTerminalFocused("session-1", "/some/project") {
			t.Error("expected no focus when another block is focused")
		}
	})

	t.Run("Rex in the background skips the server query", func(t *testing.T) {
		calls := stubRexFocus(t, "com.mitchellh.ghostty", true, true, nil)
		if IsTerminalFocused("session-1", "/some/project") {
			t.Error("expected no focus while another app is frontmost")
		}
		if len(*calls) != 0 {
			t.Errorf("server must not be queried while Rex is in the background, calls = %v", *calls)
		}
	})

	t.Run("server query fails", func(t *testing.T) {
		stubRexFocus(t, rexBundleID, true, true, errors.New("server down"))
		if IsTerminalFocused("session-1", "/some/project") {
			t.Error("expected no focus when the server query fails")
		}
	})

	t.Run("cli missing", func(t *testing.T) {
		stubRexCLI(t, "")
		calls := stubRexFocus(t, rexBundleID, true, true, nil)
		if IsTerminalFocused("session-1", "/some/project") {
			t.Error("expected no focus without the rex CLI")
		}
		if len(*calls) != 0 {
			t.Errorf("server must not be queried without a CLI, calls = %v", *calls)
		}
	})
}

func TestHasLocalTerminalContextInsideRex(t *testing.T) {
	isolateTopologyEnv(t)
	t.Setenv("TERM_PROGRAM", "rex")
	t.Setenv(rexBlockEnv, "block:b1")
	if !HasLocalTerminalContext(context.Background()) {
		t.Error("a Rex block must count as a local terminal")
	}
}

// TestRexLiveFocus exercises the real rex CLI when the test runner itself runs
// in a Rex block. It is skipped elsewhere.
func TestRexLiveFocus(t *testing.T) {
	if hostRexBlock == "" {
		t.Skip("host process did not run in a Rex block")
	}
	t.Setenv(rexBlockEnv, hostRexBlock)

	cli := rexCLIPath()
	if cli == "" {
		t.Fatal("REX_BIN_DIR unset on a live Rex host")
	}
	focused, err := queryRexBlockFocused(cli, hostRexBlock)
	if err != nil {
		t.Fatalf("rex server query failed: %v", err)
	}
	t.Logf("block %s focused in its session: %v", hostRexBlock, focused)
	if front, ok := frontmostBundleID(); ok {
		t.Logf("frontmost bundle: %s", front)
	}
	t.Logf("IsTerminalFocused=%v", IsTerminalFocused("live", "/some/project"))

	script := buildFocusScript(rexBundleID, "/some/project")
	t.Logf("rex click script: %s", script)
	if !strings.Contains(script, "block focus '"+hostRexBlock+"'") {
		t.Errorf("live click script should focus the block, got: %s", script)
	}
}
