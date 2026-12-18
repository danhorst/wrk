package workspace

import (
	"encoding/json"
	"fmt"
	"os"
	"slices"
	"strings"
)

type operationOptions struct{ required, optional []string }

var operations = map[string]operationOptions{
	"ensure":       {[]string{"--repo", "--branch", "--path"}, []string{"--base"}},
	"context":      {nil, []string{"--repo"}},
	"register":     {[]string{"--repo"}, nil},
	"capabilities": {},
}
var statusCodes = map[string]int{"failed": 1, "usage": 2, "invalid_input": 3, "conflict": 4, "busy": 5}

func parseOptions(arguments []string, operation string) map[string]string {
	flag := "--" + operation
	countFlag, countJSON := 0, 0
	for _, arg := range arguments {
		if arg == flag {
			countFlag++
		}
		if arg == "--json" {
			countJSON++
		}
	}
	if operation == "" || countFlag != 1 || countJSON != 1 {
		fail("usage", "Select exactly one headless operation and supply --json.", "")
	}
	options := operations[operation]
	values := map[string]string{}
	for i := 0; i < len(arguments); i++ {
		arg := arguments[i]
		if arg == flag || arg == "--json" {
			continue
		}
		_, seen := values[arg]
		if seen || (!slices.Contains(options.required, arg) && !slices.Contains(options.optional, arg)) {
			fail("usage", "Unknown, duplicate, or inappropriate headless option.", "")
		}
		i++
		if i == len(arguments) || strings.HasPrefix(arguments[i], "--") {
			fail("usage", arg+" requires a value.", "")
		}
		values[arg] = arguments[i]
	}
	for _, required := range options.required {
		if _, ok := values[required]; !ok {
			fail("usage", "A required headless option is missing.", "")
		}
	}
	return values
}

func nullable(s string) any {
	if s == "" {
		return nil
	}
	return s
}
func respond(operation string, result outcome, err error) {
	payload := map[string]any{"schema_version": 1, "operation": nullable(operation), "ok": err == nil, "result": nullable(result.result), "repository": nil, "workspace": nil, "error": nil}
	if err != nil {
		problem := err.(failure)
		payload["error"] = map[string]any{"code": problem.code, "message": problem.message, "path": nullable(problem.path)}
	}
	if c := result.checkout; c != nil {
		payload["repository"] = map[string]any{"id": nullable(result.ids.Repository), "common_git_dir": c.common}
		var branch any
		if c.head != "" {
			branch = nullable(c.branch)
		}
		payload["workspace"] = map[string]any{"id": nullable(result.ids.Workspace), "path": c.root, "kind": c.kind(), "branch": branch, "managed": result.ids.Workspace != ""}
	}
	if result.result == "capabilities" {
		payload["operations"] = []string{"ensure", "context", "register"}
		payload["runtime_setup"] = false
	}
	encoder := json.NewEncoder(os.Stdout)
	encoder.SetEscapeHTML(false)
	_ = encoder.Encode(payload)
}

// Run executes one headless operation and returns its command exit status.
func Run(arguments []string) int {
	selected := map[string]bool{}
	for _, arg := range arguments {
		if name, ok := strings.CutPrefix(arg, "--"); ok {
			if _, known := operations[name]; known {
				selected[name] = true
			}
		}
	}
	operation := ""
	if len(selected) == 1 {
		for name := range selected {
			operation = name
		}
	}
	jsonOutput := slices.Contains(arguments, "--json")
	result, err := attempt(func() outcome {
		opts := parseOptions(arguments, operation)
		switch operation {
		case "ensure":
			return ensure(opts)
		case "context":
			return context(opts)
		case "register":
			return register(opts["--repo"])
		default:
			return outcome{result: "capabilities"}
		}
	})
	if jsonOutput {
		respond(operation, result, err)
	}
	if err != nil {
		fmt.Fprintln(os.Stderr, "wrk:", err)
		return statusCodes[err.(failure).code]
	}
	return 0
}
