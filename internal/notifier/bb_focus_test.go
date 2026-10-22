package notifier

import (
	"errors"
	"testing"
)

const testBBCLI = "/Applications/bb.app/Contents/Resources/bb"

func setBBThread(t *testing.T, threadID, cli string) {
	t.Helper()
	t.Setenv(bbThreadIDEnv, threadID)
	t.Setenv(bbCLIEnv, cli)
	t.Setenv(bbServerURLEnv, "")
	t.Setenv(bbHostDaemonPortEnv, "")
}

func stubBBFocusQuery(t *testing.T, focused bool, err error) *[]string {
	t.Helper()
	var calls []string
	orig := bbThreadFocusedQuery
	bbThreadFocusedQuery = func(cli, threadID string) (bool, error) {
		calls = append(calls, cli+" "+threadID)
		return focused, err
	}
	t.Cleanup(func() { bbThreadFocusedQuery = orig })
	return &calls
}

func TestBBEnvironmentActive(t *testing.T) {
	tests := []struct {
		name     string
		threadID string
		cli      string
		want     bool
	}{
		{name: "inside a thread", threadID: "thr_a", cli: testBBCLI, want: true},
		{name: "thread without cli", threadID: "thr_a", cli: "", want: false},
		{name: "cli without thread", threadID: "", cli: testBBCLI, want: false},
		{name: "unset", want: false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			setBBThread(t, tt.threadID, tt.cli)
			if got := bbEnvironmentActive(); got != tt.want {
				t.Errorf("bbEnvironmentActive() = %v, want %v", got, tt.want)
			}
		})
	}
}

func TestParseBBFocusedOutput(t *testing.T) {
	tests := []struct {
		name    string
		output  string
		want    bool
		wantErr bool
	}{
		{name: "focused", output: `{"threadId":"thr_a","focused":true,"windows":[]}`, want: true},
		{name: "unfocused", output: `{"threadId":"thr_a","focused":false,"windows":[]}`, want: false},
		{name: "bb error envelope", output: `{"ok":false,"error":{"code":"unknown_command"}}`, wantErr: true},
		{name: "malformed", output: `{"focused":`, wantErr: true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := parseBBFocusedOutput([]byte(tt.output))
			if tt.wantErr {
				if err == nil {
					t.Fatalf("parseBBFocusedOutput(%q) expected error", tt.output)
				}
				return
			}
			if err != nil {
				t.Fatalf("parseBBFocusedOutput(%q) error: %v", tt.output, err)
			}
			if got != tt.want {
				t.Errorf("parseBBFocusedOutput(%q) = %v, want %v", tt.output, got, tt.want)
			}
		})
	}
}

func TestBBThreadHasFocus(t *testing.T) {
	setBBThread(t, "thr_a", testBBCLI)

	calls := stubBBFocusQuery(t, true, nil)
	if !bbThreadHasFocus() {
		t.Error("bbThreadHasFocus() = false, want true when the plugin reports focus")
	}
	if len(*calls) != 1 || (*calls)[0] != testBBCLI+" thr_a" {
		t.Errorf("query calls = %v, want one call for thr_a through BB_CLI", *calls)
	}

	stubBBFocusQuery(t, true, errors.New("unknown command agent-notifications"))
	if bbThreadHasFocus() {
		t.Error("bbThreadHasFocus() = true on a query error, want false (fail open)")
	}
}

func TestBuildBBFocusScript(t *testing.T) {
	tests := []struct {
		name      string
		threadID  string
		cli       string
		path      string
		serverURL string
		port      string
		want      string
	}{
		{
			name:     "default server",
			threadID: "thr_a",
			cli:      testBBCLI,
			want:     "open -b 'dev.bb.desktop' ; '" + testBBCLI + "' thread open 'thr_a'",
		},
		{
			name:      "bakes PATH and the server address",
			threadID:  "thr_a",
			cli:       testBBCLI,
			path:      "/opt/node/bin:/usr/bin",
			serverURL: "http://127.0.0.1:38886",
			port:      "38887",
			want: "open -b 'dev.bb.desktop' ; PATH='/opt/node/bin:/usr/bin' BB_SERVER_URL='http://127.0.0.1:38886' BB_HOST_DAEMON_PORT='38887' '" +
				testBBCLI + "' thread open 'thr_a'",
		},
		{name: "no thread", cli: testBBCLI, want: ""},
		{name: "no cli", threadID: "thr_a", want: ""},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := buildBBFocusScript(tt.threadID, tt.cli, tt.path, tt.serverURL, tt.port); got != tt.want {
				t.Errorf("buildBBFocusScript() = %q, want %q", got, tt.want)
			}
		})
	}
}

func TestBuildFocusScript_BBOpensThread(t *testing.T) {
	setBBThread(t, "thr_a", testBBCLI)
	// bb runs agents with the desktop app's bundle identity; the bb path must
	// win over the generic terminal heuristics and over a leaked Herdr pane.
	t.Setenv("__CFBundleIdentifier", bbDesktopBundleID)
	t.Setenv(herdrEnvVar, "1")
	t.Setenv(herdrPaneIDEnv, "w1:p1")
	t.Setenv("PATH", "/opt/node/bin")

	got := buildFocusScriptWithOptions(bbDesktopBundleID, "/tmp/project", "", "session-1")
	want := "open -b 'dev.bb.desktop' ; PATH='/opt/node/bin' '" + testBBCLI + "' thread open 'thr_a'"
	if got != want {
		t.Errorf("buildFocusScriptWithOptions() = %q, want %q", got, want)
	}
}
