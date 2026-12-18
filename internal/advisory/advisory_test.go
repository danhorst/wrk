package advisory

import (
	"encoding/json"
	"fmt"
	"strings"
	"testing"
)

func TestStartupResponses(t *testing.T) {
	for _, host := range []string{"codex", "claude", "copilot"} {
		sources := map[string]string{"startup": recoverAssignment, "resume": recoverAssignment}
		event := "SessionStart"
		if host == "copilot" {
			event = "sessionStart"
			sources["new"] = copilotNew
		} else {
			sources["compact"] = recoverAssignment
			sources["clear"] = freshAssignment
			sources["fork"] = freshAssignment
		}
		for source, want := range sources {
			t.Run(host+"/"+source, func(t *testing.T) {
				payload := fmt.Sprintf(`{"hook_event_name":"SessionStart","source":%q,"cwd":"/CANARY","transcript_path":"/CANARY"}`, source)
				if host == "copilot" {
					payload = fmt.Sprintf(`{"source":%q,"sessionId":"CANARY","cwd":"/CANARY","timestamp":1,"initialPrompt":"CANARY"}`, source)
				}
				out, diag := Response(host, event, "1", true, strings.NewReader(payload))
				if diag != "" || len(out) > 512 || strings.Contains(out, "CANARY") {
					t.Fatalf("unsafe response %q, %q", out, diag)
				}
				var response map[string]json.RawMessage
				if err := json.Unmarshal([]byte(out), &response); err != nil || len(response) != 1 {
					t.Fatalf("invalid response %q", out)
				}
				if host == "copilot" {
					if field(response, "additionalContext") != want {
						t.Fatalf("unexpected Copilot output %q", out)
					}
					return
				}
				var nested map[string]json.RawMessage
				err := json.Unmarshal(response["hookSpecificOutput"], &nested)
				if err != nil || len(nested) != 2 || field(nested, "hookEventName") != event || field(nested, "additionalContext") != want {
					t.Fatalf("unexpected output %q", out)
				}
			})
		}
	}
}

func TestSilentInvocationsDoNotRead(t *testing.T) {
	for _, test := range []struct {
		host, event string
		assigned    bool
	}{
		{"codex", "SessionStart", false},
		{"codex", "Stop", true},
		{"claude", "SubagentStop", true},
		{"copilot", "preCompact", true},
		{"copilot", "agentStop", true},
		{"copilot", "SessionStart", true},
		{"unknown", "SessionStart", true},
	} {
		if out, diag := Response(test.host, test.event, "1", test.assigned, nil); out != "" || diag != "" {
			t.Errorf("%+v emitted %q, %q", test, out, diag)
		}
	}
}

func TestInvalidInvocationsAreRedacted(t *testing.T) {
	for _, payload := range []string{
		`{"hook_event_name":"SessionStart","source":"CANARY"}`,
		`{"hook_event_name":"Stop","source":"startup"}`,
		`{"Hook_Event_Name":"SessionStart","source":"startup"}`,
		`{"hook_event_name":"Stop","hook_event_name":"SessionStart","source":"startup"}`,
		`{"hook_event_name":"SessionStart","source":null,"secret":"CANARY"}`,
		`{"hook_event_name":"SessionStart","source":"startup"} {"secret":"CANARY"}`,
		`{"error":"CANARY"`,
		`[{"hook_event_name":"SessionStart","source":"startup"}]`,
	} {
		out, diag := Response("codex", "SessionStart", "1", true, strings.NewReader(payload))
		if out != "" || diag != diagnostic {
			t.Errorf("unexpected output %q, %q", out, diag)
		}
	}
	for _, payload := range []string{
		`{"source":"startup","sessionId":"CANARY","cwd":"/CANARY","timestamp":null}`,
		`{"source":"startup","sessionId":"CANARY","cwd":"/CANARY","timestamp":1,"hook_event_name":"SessionStart"}`,
		`{"source":"compact","sessionId":"CANARY","cwd":"/CANARY","timestamp":1}`,
	} {
		out, diag := Response("copilot", "sessionStart", "1", true, strings.NewReader(payload))
		if out != "" || diag != diagnostic {
			t.Errorf("unexpected Copilot output %q, %q", out, diag)
		}
	}
	if out, diag := Response("codex", "SessionStart", "CANARY", true, nil); out != "" || diag != diagnostic {
		t.Fatalf("malformed flag produced %q, %q", out, diag)
	}
}

func TestPayloadLimit(t *testing.T) {
	payload := `{"hook_event_name":"SessionStart","source":"startup"}`
	exact := payload + strings.Repeat(" ", maxInput-len(payload))
	if out, diag := Response("codex", "SessionStart", "1", true, strings.NewReader(exact)); out == "" || diag != "" {
		t.Fatalf("limit-sized payload produced %q, %q", out, diag)
	}
	above := strings.NewReader(exact + " CANARY")
	if out, diag := Response("codex", "SessionStart", "1", true, above); out != "" || diag != diagnostic || above.Len() != len("CANARY") {
		t.Fatalf("oversized payload produced %q, %q, %d unread bytes", out, diag, above.Len())
	}
}
