package notifier

import "testing"

const (
	testRexCLI    = "/Rex Server.app/Contents/MacOS/rex"
	testRexServer = "unix:///Users/me/Library/Application%20Support/rex/server.sock"
)

// Shape captured from rex 1.0.1 `api call session.view`, trimmed to the fields read.
const testRexView = `{"revision":22,"session_id":"session:s1","label":"silent-mesa",
 "active_window_id":"window:w2",
 "windows":[
  {"window_id":"window:w1","label":"Window 1","focused_block_id":"block:b1","layers":[]},
  {"window_id":"window:w2","label":"Window 2","focused_block_id":"block:b2","layers":[]}
 ]}`

func TestRexEnvironmentActive(t *testing.T) {
	t.Setenv(rexBlockEnv, "block:b1")
	if !rexEnvironmentActive() {
		t.Error("expected a Rex block to be detected")
	}
	t.Setenv(rexBlockEnv, " ")
	if rexEnvironmentActive() {
		t.Error("blank REX_BLOCK must not count as a Rex block")
	}
}

func TestRexCLIFromEnv(t *testing.T) {
	t.Setenv(rexBinDirEnv, "/Rex Server.app/Contents/MacOS")
	if got := rexCLIFromEnv(); got != testRexCLI {
		t.Errorf("rexCLIFromEnv() = %q, want %q", got, testRexCLI)
	}
	t.Setenv(rexBinDirEnv, "")
	if got := rexCLIFromEnv(); got != "" {
		t.Errorf("rexCLIFromEnv() without REX_BIN_DIR = %q, want empty", got)
	}
}

func TestRexBlockFocused(t *testing.T) {
	tests := []struct {
		name    string
		view    string
		block   string
		want    bool
		wantErr bool
	}{
		{name: "focused block of the active window", view: testRexView, block: "block:b2", want: true},
		{name: "focused block of a background window", view: testRexView, block: "block:b1", want: false},
		{name: "unknown block", view: testRexView, block: "block:b9", want: false},
		{name: "session without windows", view: `{"session_id":"session:s1"}`, block: "block:b2", want: false},
		{name: "malformed view", view: "not json", block: "block:b2", wantErr: true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := rexBlockFocused([]byte(tt.view), tt.block)
			if (err != nil) != tt.wantErr {
				t.Fatalf("rexBlockFocused() error = %v, wantErr %v", err, tt.wantErr)
			}
			if got != tt.want {
				t.Errorf("rexBlockFocused() = %v, want %v", got, tt.want)
			}
		})
	}
}

func TestBuildRexFocusScript(t *testing.T) {
	tests := []struct {
		name, block, cli, server, want string
	}{
		{
			name:  "raises Rex and focuses the block on its server",
			block: "block:b1", cli: testRexCLI, server: testRexServer,
			want: "open -b 'com.superlogical.rex' ; REX_SERVER='" + testRexServer + "' '" + testRexCLI + "' --autostart=false block focus 'block:b1'",
		},
		{
			name:  "default server",
			block: "block:b1", cli: testRexCLI,
			want: "open -b 'com.superlogical.rex' ; '" + testRexCLI + "' --autostart=false block focus 'block:b1'",
		},
		{name: "no block", cli: testRexCLI, want: ""},
		{name: "no cli", block: "block:b1", want: ""},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := buildRexFocusScript(tt.block, tt.cli, tt.server); got != tt.want {
				t.Errorf("buildRexFocusScript() = %q, want %q", got, tt.want)
			}
		})
	}
}

func stubRexCLI(t *testing.T, cli string) {
	t.Helper()
	orig := rexCLIPath
	rexCLIPath = func() string { return cli }
	t.Cleanup(func() { rexCLIPath = orig })
}

func TestBuildFocusScript_RexFocusesBlock(t *testing.T) {
	t.Setenv(rexBlockEnv, "block:b1")
	t.Setenv(rexServerEnv, "")
	t.Setenv("TERM_PROGRAM", "rex")
	stubRexCLI(t, testRexCLI)

	got := buildFocusScriptWithOptions(rexBundleID, "/tmp/project", "", "session-1")
	want := "open -b 'com.superlogical.rex' ; '" + testRexCLI + "' --autostart=false block focus 'block:b1'"
	if got != want {
		t.Errorf("buildFocusScriptWithOptions() = %q, want %q", got, want)
	}
}
