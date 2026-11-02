package notifier

import (
	"strings"
	"testing"
)

func TestHerdrEnvironmentActive(t *testing.T) {
	tests := []struct {
		name   string
		env    string
		paneID string
		want   bool
	}{
		{name: "active in pane", env: "1", paneID: "w1:p1", want: true},
		{name: "env flag without pane id", env: "1", paneID: "", want: false},
		{name: "pane id without env flag", env: "", paneID: "w1:p1", want: false},
		{name: "unset", env: "", paneID: "", want: false},
		{name: "unexpected env value", env: "0", paneID: "w1:p1", want: false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Setenv(herdrEnvVar, tt.env)
			t.Setenv(herdrPaneIDEnv, tt.paneID)
			if got := herdrEnvironmentActive(); got != tt.want {
				t.Errorf("herdrEnvironmentActive() = %v, want %v", got, tt.want)
			}
		})
	}
}

func TestParseHerdrFocusedPane(t *testing.T) {
	focusedJSON := `{"result":{"panes":[` +
		`{"pane_id":"w1:p1","focused":false,"agent_session":{"value":"ses_a"}},` +
		`{"pane_id":"w1:p2","focused":true,"agent_session":{"value":"ses_b"}}]}}`
	noFocusJSON := `{"result":{"panes":[{"pane_id":"w1:p1","focused":false,"agent_session":{"value":"ses_a"}}]}}`

	tests := []struct {
		name        string
		output      string
		wantPaneID  string
		wantSession string
		wantErr     bool
	}{
		{name: "returns the focused pane", output: focusedJSON, wantPaneID: "w1:p2", wantSession: "ses_b"},
		{name: "empty when nothing is focused", output: noFocusJSON},
		{name: "empty for an empty list", output: `{"result":{"panes":[]}}`},
		{name: "malformed", output: `{"result":`, wantErr: true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := parseHerdrFocusedPane([]byte(tt.output))
			if tt.wantErr {
				if err == nil {
					t.Fatalf("parseHerdrFocusedPane(%q) expected error", tt.output)
				}
				return
			}
			if err != nil {
				t.Fatalf("parseHerdrFocusedPane(%q) error: %v", tt.output, err)
			}
			if got.PaneID != tt.wantPaneID || got.AgentSession != tt.wantSession {
				t.Errorf("parseHerdrFocusedPane(%q) = %+v, want pane_id=%q session=%q", tt.output, got, tt.wantPaneID, tt.wantSession)
			}
		})
	}
}

func TestParseHerdrPaneIDForSession(t *testing.T) {
	list := `{"result":{"panes":[` +
		`{"pane_id":"w1:p1","focused":false,"agent_session":{"value":"ses_a"}},` +
		`{"pane_id":"w1:p2","focused":true,"agent_session":{"value":"ses_b"}},` +
		`{"pane_id":"w1:p3","focused":false,"agent_session":{"kind":"path","value":"/s/2026-10-17T15-15-02-638Z_01a14a6e.jsonl"}}]}}`

	tests := []struct {
		name      string
		sessionID string
		want      string
	}{
		{name: "finds the matching pane", sessionID: "ses_a", want: "w1:p1"},
		{name: "finds a focused pane too", sessionID: "ses_b", want: "w1:p2"},
		{name: "finds a pi pane recorded by session path", sessionID: "01a14a6e", want: "w1:p3"},
		{name: "empty for an unknown session", sessionID: "ses_missing"},
		{name: "empty without a session id", sessionID: ""},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := parseHerdrPaneIDForSession([]byte(list), tt.sessionID)
			if err != nil {
				t.Fatalf("parseHerdrPaneIDForSession(%q) error: %v", tt.sessionID, err)
			}
			if got != tt.want {
				t.Errorf("parseHerdrPaneIDForSession(%q) = %q, want %q", tt.sessionID, got, tt.want)
			}
		})
	}

	t.Run("malformed", func(t *testing.T) {
		if _, err := parseHerdrPaneIDForSession([]byte(`{"result":`), "ses_a"); err == nil {
			t.Fatal("expected an error for malformed JSON")
		}
	})
}

func TestHerdrFocusedPaneMatches(t *testing.T) {
	tests := []struct {
		name      string
		focused   herdrPaneIdentity
		paneID    string
		sessionID string
		want      bool
	}{
		{
			name:      "session id wins over a stale pane id",
			focused:   herdrPaneIdentity{PaneID: "w1W:p1", AgentSession: "ses_live"},
			paneID:    "w1R:p1",
			sessionID: "ses_live",
			want:      true,
		},
		{
			name:    "pane id fallback when the session is unknown",
			focused: herdrPaneIdentity{PaneID: "w1W:p1"},
			paneID:  "w1W:p1",
			want:    true,
		},
		{
			name:      "no match for a different session",
			focused:   herdrPaneIdentity{PaneID: "w1W:p1", AgentSession: "ses_other"},
			paneID:    "w1R:p1",
			sessionID: "ses_live",
			want:      false,
		},
		{
			name:      "no focused pane",
			paneID:    "w1W:p1",
			sessionID: "ses_live",
			want:      false,
		},
		{
			name:      "no hints at all",
			sessionID: "ses_live",
			want:      false,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := herdrFocusedPaneMatches(tt.focused, tt.paneID, tt.sessionID); got != tt.want {
				t.Errorf("herdrFocusedPaneMatches(%+v, %q, %q) = %v, want %v", tt.focused, tt.paneID, tt.sessionID, got, tt.want)
			}
		})
	}
}

func TestHerdrAgentSessionMatches(t *testing.T) {
	const piPath = "/Users/u/.pi/agent/sessions/--p--/2026-10-17T15-15-02-638Z_01a14a6e.jsonl"
	tests := []struct {
		name, recorded, sessionID string
		want                      bool
	}{
		{"exact id", "ses_a", "ses_a", true},
		{"pi session path", piPath, "01a14a6e", true},
		{"pi path of another session", piPath, "01a14a6f", false},
		{"id suffix without separator", piPath, "14a6e", false},
		{"bare id is not a path suffix", "x_ses_a", "ses_a", false},
		{"empty recorded", "", "ses_a", false},
		{"empty session id", piPath, "", false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := herdrAgentSessionMatches(tt.recorded, tt.sessionID); got != tt.want {
				t.Errorf("herdrAgentSessionMatches(%q, %q) = %v, want %v", tt.recorded, tt.sessionID, got, tt.want)
			}
		})
	}
}

func TestBuildHerdrFocusScript(t *testing.T) {
	tests := []struct {
		name         string
		hostBundleID string
		paneID       string
		herdrBin     string
		socketPath   string
		wantParts    []string
		wantEmpty    bool
	}{
		{
			name:         "raises terminal then focuses pane",
			hostBundleID: "com.mitchellh.ghostty",
			paneID:       "w1D:pT",
			herdrBin:     "/opt/homebrew/opt/herdr/bin/herdr",
			socketPath:   "/Users/me/.config/herdr/herdr.sock",
			wantParts: []string{
				"open -b 'com.mitchellh.ghostty'",
				"HERDR_SOCKET_PATH='/Users/me/.config/herdr/herdr.sock' '/opt/homebrew/opt/herdr/bin/herdr' agent focus 'w1D:pT'",
			},
		},
		{
			name:         "without host terminal still focuses pane",
			hostBundleID: "",
			paneID:       "w1:p1",
			herdrBin:     "herdr",
			socketPath:   "",
			wantParts:    []string{"'herdr' agent focus 'w1:p1'"},
		},
		{
			name:         "missing pane id is empty",
			hostBundleID: "com.mitchellh.ghostty",
			paneID:       "",
			herdrBin:     "herdr",
			wantEmpty:    true,
		},
		{
			name:         "missing binary is empty",
			hostBundleID: "com.mitchellh.ghostty",
			paneID:       "w1:p1",
			herdrBin:     "",
			wantEmpty:    true,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := buildHerdrFocusScript(tt.hostBundleID, tt.paneID, tt.herdrBin, tt.socketPath)
			if tt.wantEmpty {
				if got != "" {
					t.Fatalf("buildHerdrFocusScript() = %q, want empty", got)
				}
				return
			}
			for _, part := range tt.wantParts {
				if !strings.Contains(got, part) {
					t.Errorf("buildHerdrFocusScript() = %q, missing %q", got, part)
				}
			}
		})
	}
}
