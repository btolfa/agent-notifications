package notifier

import "testing"

const testHerdrAppCLI = "/Users/me/.local/bin/herdr-app"

// Shapes captured from herdr-app 0.1.10.
const testHerdrAppLS = `{
  "spaces": [
    {"id": "sp1", "name": "agent-notifications", "active": true, "tabs": [
      {"id": "tb1", "name": "1", "active": true, "terminals": [
        {"terminal": "t3", "pane": "p3", "status": "working", "app": "claude-code", "sub_agents": []},
        {"terminal": "t4", "pane": "p4", "status": "idle", "app": "codex", "sub_agents": []}
      ]},
      {"id": "tb2", "name": "2", "active": false, "terminals": [
        {"terminal": "t5", "pane": null, "status": "idle", "app": "shell", "sub_agents": []}
      ]}
    ]}
  ],
  "recent": []
}`

func testHerdrAppStatus(focusedPane string) []byte {
	pane := "null"
	if focusedPane != "" {
		pane = `"` + focusedPane + `"`
	}
	return []byte(`{"space": "sp1", "tab": "tb1", "focused_pane": ` + pane + `, "layout": "main", "agent": "t3", "errors": []}`)
}

func TestHerdrAppEnvironmentActive(t *testing.T) {
	t.Setenv(herdrAppTerminalIDEnv, "t3")
	if !herdrAppEnvironmentActive() {
		t.Error("expected a herdr-core terminal to be detected")
	}
	t.Setenv(herdrAppTerminalIDEnv, " ")
	if herdrAppEnvironmentActive() {
		t.Error("blank HC_TERMINAL_ID must not count as a herdr-core terminal")
	}
}

func TestHerdrAppTerminalFocused(t *testing.T) {
	tests := []struct {
		name     string
		status   []byte
		layout   string
		terminal string
		want     bool
		wantErr  bool
	}{
		{name: "focused pane shows the terminal", status: testHerdrAppStatus("p3"), layout: testHerdrAppLS, terminal: "t3", want: true},
		{name: "another pane is focused", status: testHerdrAppStatus("p4"), layout: testHerdrAppLS, terminal: "t3", want: false},
		// status.agent names t3 here, but it is only the fallback agent.
		{name: "no pane focused", status: testHerdrAppStatus(""), layout: testHerdrAppLS, terminal: "t3", want: false},
		{name: "terminal not shown in a pane", status: testHerdrAppStatus("p3"), layout: testHerdrAppLS, terminal: "t5", want: false},
		{name: "unknown terminal", status: testHerdrAppStatus("p3"), layout: testHerdrAppLS, terminal: "t9", want: false},
		{name: "malformed status", status: []byte("not json"), layout: testHerdrAppLS, terminal: "t3", wantErr: true},
		{name: "ls answer without spaces", status: testHerdrAppStatus("p3"), layout: `{"error": "no window"}`, terminal: "t3", wantErr: true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := herdrAppTerminalFocused(tt.status, []byte(tt.layout), tt.terminal)
			if (err != nil) != tt.wantErr {
				t.Fatalf("herdrAppTerminalFocused() error = %v, wantErr %v", err, tt.wantErr)
			}
			if got != tt.want {
				t.Errorf("herdrAppTerminalFocused() = %v, want %v", got, tt.want)
			}
		})
	}
}

func TestBuildHerdrAppFocusScript(t *testing.T) {
	tests := []struct {
		name     string
		terminal string
		cli      string
		want     string
	}{
		{
			name:     "raises the app and focuses the agent",
			terminal: "t3",
			cli:      testHerdrAppCLI,
			want:     "open -b 'dev.herdr.app' ; '" + testHerdrAppCLI + "' do agent.focus --terminal 't3'",
		},
		{name: "no terminal", terminal: "", cli: testHerdrAppCLI, want: ""},
		{name: "no cli", terminal: "t3", cli: "", want: ""},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := buildHerdrAppFocusScript(tt.terminal, tt.cli); got != tt.want {
				t.Errorf("buildHerdrAppFocusScript() = %q, want %q", got, tt.want)
			}
		})
	}
}

func stubHerdrAppCLI(t *testing.T, cli string) {
	t.Helper()
	orig := herdrAppCLIPath
	herdrAppCLIPath = func() string { return cli }
	t.Cleanup(func() { herdrAppCLIPath = orig })
}

func TestBuildFocusScript_HerdrAppFocusesTerminal(t *testing.T) {
	t.Setenv(herdrAppTerminalIDEnv, "t3")
	t.Setenv("__CFBundleIdentifier", herdrAppBundleID)
	stubHerdrAppCLI(t, testHerdrAppCLI)

	got := buildFocusScriptWithOptions(herdrAppBundleID, "/tmp/project", "", "session-1")
	want := "open -b 'dev.herdr.app' ; '" + testHerdrAppCLI + "' do agent.focus --terminal 't3'"
	if got != want {
		t.Errorf("buildFocusScriptWithOptions() = %q, want %q", got, want)
	}
}
