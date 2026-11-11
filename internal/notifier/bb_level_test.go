package notifier

import (
	"errors"
	"testing"

	"github.com/777genius/agent-notifications/internal/analyzer"
)

func stubBBLevelQuery(t *testing.T, level string, err error) *[]string {
	t.Helper()
	var calls []string
	orig := bbThreadLevelQuery
	bbThreadLevelQuery = func(cli, threadID string) (string, error) {
		calls = append(calls, cli+" "+threadID)
		return level, err
	}
	t.Cleanup(func() { bbThreadLevelQuery = orig })
	return &calls
}

func TestBBThreadAllows(t *testing.T) {
	tests := []struct {
		name   string
		level  string
		err    error
		status analyzer.Status
		want   bool
	}{
		{name: "all keeps finished turns", level: "all", status: analyzer.StatusTaskComplete, want: true},
		{name: "input-only drops task complete", level: "input-only", status: analyzer.StatusTaskComplete, want: false},
		{name: "input-only drops review complete", level: "input-only", status: analyzer.StatusReviewComplete, want: false},
		{name: "input-only drops agent stopping", level: "input-only", status: analyzer.StatusAgentStopping, want: false},
		{name: "input-only keeps questions", level: "input-only", status: analyzer.StatusQuestion, want: true},
		{name: "input-only keeps approvals", level: "input-only", status: analyzer.StatusPermissionRequest, want: true},
		{name: "input-only keeps plans", level: "input-only", status: analyzer.StatusPlanReady, want: true},
		{name: "input-only keeps errors", level: "input-only", status: analyzer.StatusAPIError, want: true},
		{name: "muted drops questions", level: "muted", status: analyzer.StatusQuestion, want: false},
		{name: "query failure delivers", err: errors.New("no plugin"), status: analyzer.StatusTaskComplete, want: true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			setBBThread(t, "thr_a", testBBCLI)
			calls := stubBBLevelQuery(t, tt.level, tt.err)
			if got := BBThreadAllows(tt.status); got != tt.want {
				t.Fatalf("BBThreadAllows(%s) at %q = %v, want %v", tt.status, tt.level, got, tt.want)
			}
			if len(*calls) != 1 || (*calls)[0] != testBBCLI+" thr_a" {
				t.Fatalf("calls = %v", *calls)
			}
		})
	}
}

func TestBBThreadAllowsOutsideBB(t *testing.T) {
	setBBThread(t, "", "")
	calls := stubBBLevelQuery(t, "muted", nil)
	if !BBThreadAllows(analyzer.StatusQuestion) {
		t.Fatal("outside bb every status must be allowed")
	}
	if len(*calls) != 0 {
		t.Fatalf("queried bb outside a thread: %v", *calls)
	}
}

func TestParseBBThreadLevelOutput(t *testing.T) {
	got, err := parseBBThreadLevelOutput([]byte(`{"threadId":"thr_a","own":"inherit","effective":"input-only","source":"child-default"}`))
	if err != nil || got != "input-only" {
		t.Fatalf("got %q, %v", got, err)
	}
	for _, bad := range []string{`{"ok":false,"error":{"code":"thread_not_found"}}`, `{"effective":"loud"}`, `nope`} {
		if _, err := parseBBThreadLevelOutput([]byte(bad)); err == nil {
			t.Fatalf("parse(%s) accepted", bad)
		}
	}
}
