// Package advisory implements candidate hook responses without host integration.
package advisory

import (
	"bytes"
	"encoding/json"
	"io"
	"unicode/utf8"
)

const (
	maxInput          = 1 << 20
	recoverAssignment = "This reminder grants no authority and may be historical. For assigned work, recover the exact current instructions. Verify attachment where required and the actual editor working directory before edits or task writes. Recheck any opted-in claims. If instructions are missing, stale or ambiguous, stop for the coordinator."
	freshAssignment   = "Clearing or forking assigned work requires a fresh coordinator decision. Ignore inherited authority. Stop before edits or task writes until you have a fresh assignment and verify it from the editor."
	copilotNew        = "This reminder grants no authority. For assigned work, confirm whether this session follows a clear. A clear requires a fresh coordinator decision. Recover the exact current instructions and verify the actual editor working directory before edits or task writes. Recheck any opted-in claims."
	diagnostic        = "wrk could not confirm reminder context. Check the retained assignment instructions before assigned work.\n"
)

// Response handles only the configured startup event. The event argument is a
// literal supplied by the hook command, never copied from the input payload.
func Response(host, event, flag string, present bool, input io.Reader) (stdout, stderr string) {
	if !present || !startupEvent(host, event) {
		return "", ""
	}
	if flag != "1" {
		return "", diagnostic
	}
	fields, ok := readObject(input)
	if !ok {
		return "", diagnostic
	}

	if host == "copilot" {
		// The camelCase protocol has no event-name field. Configuration
		// selects the event, and its documented startup fields must agree.
		if _, exists := fields["hook_event_name"]; exists ||
			field(fields, "sessionId") == "" || field(fields, "cwd") == "" ||
			!number(fields["timestamp"]) {
			return "", diagnostic
		}
	} else if field(fields, "hook_event_name") != event {
		return "", diagnostic
	}

	var message string
	switch field(fields, "source") {
	case "startup", "resume":
		message = recoverAssignment
	case "compact":
		if host != "copilot" {
			message = recoverAssignment
		}
	case "clear", "fork":
		if host != "copilot" {
			message = freshAssignment
		}
	case "new":
		if host == "copilot" {
			message = copilotNew
		}
	}
	if message == "" {
		return "", diagnostic
	}

	if host == "copilot" {
		return `{"additionalContext":"` + message + "\"}\n", ""
	}
	return `{"hookSpecificOutput":{"hookEventName":"SessionStart","additionalContext":"` + message + "\"}}\n", ""
}

func startupEvent(host, event string) bool {
	switch host {
	case "codex", "claude":
		return event == "SessionStart"
	case "copilot":
		return event == "sessionStart"
	}
	return false
}

func readObject(input io.Reader) (map[string]json.RawMessage, bool) {
	raw, err := io.ReadAll(io.LimitReader(input, maxInput+1))
	if err != nil || len(raw) > maxInput || !utf8.Valid(raw) {
		return nil, false
	}
	decoder := json.NewDecoder(bytes.NewReader(raw))
	if token, err := decoder.Token(); err != nil || token != json.Delim('{') {
		return nil, false
	}
	fields := make(map[string]json.RawMessage)
	for decoder.More() {
		token, err := decoder.Token()
		name, ok := token.(string)
		if err != nil || !ok {
			return nil, false
		}
		if _, exists := fields[name]; exists {
			return nil, false
		}
		var value json.RawMessage
		if err := decoder.Decode(&value); err != nil {
			return nil, false
		}
		fields[name] = value
	}
	if token, err := decoder.Token(); err != nil || token != json.Delim('}') {
		return nil, false
	}
	_, err = decoder.Token()
	return fields, err == io.EOF
}

func field(fields map[string]json.RawMessage, key string) string {
	var value string
	if err := json.Unmarshal(fields[key], &value); err != nil {
		return ""
	}
	return value
}

func number(raw json.RawMessage) bool {
	// A pointer distinguishes JSON null from a numeric zero timestamp.
	var value *float64
	return json.Unmarshal(raw, &value) == nil && value != nil
}
